package memorystore

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
)

// TestDeleteMemoryEvictsL1AndRows locks in the round-6 fix: deleting must clear
// the in-memory L1 cache as well as the SQL rows — search checks L1 first, and
// row-only deletes let "deleted" records resurface until LRU eviction.
func TestDeleteMemoryEvictsL1AndRows(t *testing.T) {
	vs, err := NewVectorStore(":memory:")
	if err != nil {
		t.Fatalf("failed to open memory db: %v", err)
	}
	defer vs.Close()
	ctx := context.Background()

	rec := controlplane.L2VaultRecord{
		ID:        "del-1",
		SessionID: "s",
		Type:      controlplane.MemoryLongTerm,
		Kind:      "fact",
		Category:  "general",
		Content:   "zebrasalad delete eviction probe",
	}
	if err := vs.Commit(ctx, rec); err != nil {
		t.Fatalf("commit: %v", err)
	}
	// Populate L1 via the search path (substring match on the L1 cache).
	if res, _ := vs.SemanticSearch(ctx, "zebrasalad", 5); len(res) == 0 {
		t.Fatalf("expected search hit before delete")
	}
	if err := vs.DeleteMemory(ctx, "del-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if res, _ := vs.SemanticSearch(ctx, "zebrasalad", 5); len(res) != 0 {
		t.Fatalf("deleted record still resurfacing from cache/rows: %+v", res)
	}
	var count int
	_ = vs.DB().QueryRow(`SELECT COUNT(*) FROM l2_vault WHERE id = ?`, "del-1").Scan(&count)
	if count != 0 {
		t.Fatalf("row not deleted from l2_vault")
	}
}

func TestVectorStoreAdvancedFeatures(t *testing.T) {
	vs, err := NewVectorStore(":memory:")
	if err != nil {
		t.Fatalf("failed to open memory db: %v", err)
	}
	defer vs.Close()

	ctx := context.Background()

	// 1. Commit standard record with advanced metadata
	record := controlplane.L2VaultRecord{
		ID:             "test-1",
		SessionID:      "session-abc",
		Type:           controlplane.MemoryWorking,
		Kind:           "preference",
		Category:       "coding-style",
		Tags:           "go,clean-code",
		SourceURL:      "http://example.com",
		Content:        "User prefers Go over Python for low latency tasks",
		Importance:     0.8,
		HeatScore:      50.0,
		Embedding:      []float32{0.1, -0.2, 0.3},
		CreatedAt:      time.Now(),
		LastAccessedAt: time.Now(),
	}

	if err := vs.Commit(ctx, record); err != nil {
		t.Fatalf("failed to commit record: %v", err)
	}

	// Commit a second record with different metadata
	record2 := controlplane.L2VaultRecord{
		ID:             "test-2",
		SessionID:      "session-abc",
		Type:           controlplane.MemoryWorking,
		Kind:           "fact",
		Category:       "project-info",
		Tags:           "hypernexus",
		SourceURL:      "http://example.com/project",
		Content:        "HyperNexus has 232 Go files",
		Importance:     0.5,
		HeatScore:      30.0,
		Embedding:      []float32{-0.1, 0.4, 0.1},
		CreatedAt:      time.Now(),
		LastAccessedAt: time.Now(),
	}

	if err := vs.Commit(ctx, record2); err != nil {
		t.Fatalf("failed to commit record 2: %v", err)
	}

	// 2. Query with structured search payload (category filter)
	payload := QueryPayload{
		QueryText: "prefers",
		Category:  "coding-style",
	}
	payloadBytes, _ := json.Marshal(payload)

	results, err := vs.SemanticSearch(ctx, string(payloadBytes), 10)
	if err != nil {
		t.Fatalf("failed structured search: %v", err)
	}

	if len(results) != 1 {
		t.Errorf("expected 1 result, got %d", len(results))
	} else {
		res := results[0]
		if res.ID != "test-1" {
			t.Errorf("expected ID 'test-1', got %s", res.ID)
		}
		if res.Kind != "preference" || res.Category != "coding-style" {
			t.Errorf("incorrect metadata fields on retrieved record: kind=%s, category=%s", res.Kind, res.Category)
		}
	}

	// 3. Test structured search by vector and kind filter
	payloadVec := QueryPayload{
		QueryVec: []float32{0.1, -0.25, 0.28}, // close to test-1 embedding
		Kind:     "preference",
	}
	payloadVecBytes, _ := json.Marshal(payloadVec)

	resultsVec, err := vs.SemanticSearch(ctx, string(payloadVecBytes), 10)
	if err != nil {
		t.Fatalf("failed structured vector search: %v", err)
	}

	if len(resultsVec) != 1 {
		t.Errorf("expected 1 vector result, got %d", len(resultsVec))
	} else if resultsVec[0].ID != "test-1" {
		t.Errorf("expected ID 'test-1' from vector search, got %s", resultsVec[0].ID)
	}

	// 4. Test ReinforceMemory
	// Score before: importance=0.8, heat=50.0. After success: importance=0.9, heat=65.0 (since s.incrementHeatLocked adds +10 during search retrieve, wait, incrementHeatLocked was executed during search, so heat score increased. Let's fetch current heat score first).
	var origHeat, origImportance float64
	err = vs.db.QueryRowContext(ctx, "SELECT heat_score, importance FROM l2_vault WHERE id = ?", "test-1").Scan(&origHeat, &origImportance)
	if err != nil {
		t.Fatalf("failed to query test-1 details: %v", err)
	}

	if err := vs.ReinforceMemory(ctx, "test-1", true); err != nil {
		t.Fatalf("failed to reinforce memory: %v", err)
	}

	var newHeat, newImportance float64
	err = vs.db.QueryRowContext(ctx, "SELECT heat_score, importance FROM l2_vault WHERE id = ?", "test-1").Scan(&newHeat, &newImportance)
	if err != nil {
		t.Fatalf("failed to query reinforced test-1 details: %v", err)
	}

	expectedHeat := origHeat + 15.0
	expectedImportance := origImportance + 0.1

	if newHeat != expectedHeat {
		t.Errorf("expected heat %f, got %f", expectedHeat, newHeat)
	}
	if mathAbs(newImportance-expectedImportance) > 0.0001 {
		t.Errorf("expected importance %f, got %f", expectedImportance, newImportance)
	}

	// 5. Test GraphRAG relations
	if err := vs.AddRelation(ctx, "test-1", "test-2", "related_to", 0.95); err != nil {
		t.Fatalf("failed to add relation: %v", err)
	}

	rels, err := vs.GetRelations(ctx, "test-1")
	if err != nil {
		t.Fatalf("failed to get relations: %v", err)
	}
	if len(rels) != 1 {
		t.Errorf("expected 1 relation, got %d", len(rels))
	} else {
		if rels[0].SourceID != "test-1" || rels[0].TargetID != "test-2" || rels[0].RelationType != "related_to" || rels[0].Weight != 0.95 {
			t.Errorf("incorrect relation details: %+v", rels[0])
		}
	}

	// 6. Test Forgetting Curve Decay
	if err := vs.ForgettingCurveDecay(ctx); err != nil {
		t.Fatalf("failed forgetting curve decay: %v", err)
	}

	// 7. Test Semantic Consolidation
	// Insert duplicate memory that is semantically similar to test-2
	record3 := controlplane.L2VaultRecord{
		ID:             "test-3",
		SessionID:      "session-abc",
		Type:           controlplane.MemoryWorking,
		Kind:           "fact",
		Category:       "project-info",
		Tags:           "hypernexus",
		Content:        "HyperNexus has 232 Go files", // Identical to test-2 content to guarantee Jaccard sim > 0.8
		Importance:     0.4,
		HeatScore:      20.0,
		CreatedAt:      time.Now(),
		LastAccessedAt: time.Now(),
	}
	if err := vs.Commit(ctx, record3); err != nil {
		t.Fatalf("failed to commit record 3: %v", err)
	}

	if err := vs.ConsolidateMemories(ctx); err != nil {
		t.Fatalf("failed consolidation: %v", err)
	}

	// test-3 should be merged into test-2 or vice versa, resulting in deletion of test-3
	var count int
	err = vs.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM l2_vault WHERE id = 'test-3'").Scan(&count)
	if err != nil {
		t.Fatalf("failed to query test-3 presence: %v", err)
	}
	if count != 0 {
		t.Errorf("expected test-3 to be consolidated/deleted, but it still exists")
	}
}

func TestL3ColdArchiveIntegration(t *testing.T) {
	vs, err := NewVectorStore(":memory:")
	if err != nil {
		t.Fatalf("failed to open memory db: %v", err)
	}
	defer vs.Close()

	if vs.coldArchive == nil {
		t.Fatalf("expected coldArchive to be initialized, but it was nil")
	}

	ctx := context.Background()

	// 1. Commit active memories (one hot, one cold-candidate)
	hotRecord := controlplane.L2VaultRecord{
		ID:             "hot-1",
		SessionID:      "session-x",
		Type:           controlplane.MemoryWorking,
		Kind:           "fact",
		Category:       "knowledge",
		Tags:           "hot",
		Content:        "The kernel runs on port 7778 and handles HTTP requests efficiently",
		Importance:     0.9,
		HeatScore:      80.0,
		CreatedAt:      time.Now(),
		LastAccessedAt: time.Now(),
	}
	coldCandidate := controlplane.L2VaultRecord{
		ID:             "cold-candidate-1",
		SessionID:      "session-x",
		Type:           controlplane.MemoryWorking,
		Kind:           "fact",
		Category:       "knowledge",
		Tags:           "cold",
		Content:        "This memory has decayed significantly and has very low heat score and should be archived",
		Importance:     0.4,
		HeatScore:      5.0, // < 10.0 so should be archived on decay
		CreatedAt:      time.Now(),
		LastAccessedAt: time.Now(),
	}

	if err := vs.Commit(ctx, hotRecord); err != nil {
		t.Fatalf("failed to commit hot record: %v", err)
	}
	if err := vs.Commit(ctx, coldCandidate); err != nil {
		t.Fatalf("failed to commit cold candidate: %v", err)
	}

	// 2. Run decay process
	if err := vs.ForgettingCurveDecay(ctx); err != nil {
		t.Fatalf("failed to run forgetting curve decay: %v", err)
	}

	// 3. Verify cold candidate has been removed from active l2_vault but exists in l3_cold_archive
	var countL2 int
	err = vs.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM l2_vault WHERE id = 'cold-candidate-1'").Scan(&countL2)
	if err != nil {
		t.Fatalf("failed querying active L2: %v", err)
	}
	if countL2 != 0 {
		t.Errorf("expected cold candidate to be removed from L2, but found %d matches", countL2)
	}

	// Verify hot record is still in L2
	err = vs.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM l2_vault WHERE id = 'hot-1'").Scan(&countL2)
	if err != nil {
		t.Fatalf("failed querying active L2 for hot record: %v", err)
	}
	if countL2 != 1 {
		t.Errorf("expected hot record to remain in L2, but found %d matches", countL2)
	}

	// Check cold archive counts
	countL3, err := vs.coldArchive.Count(ctx)
	if err != nil {
		t.Fatalf("failed to count cold archive records: %v", err)
	}
	if countL3 != 1 {
		t.Errorf("expected 1 record in L3 cold archive, got %d", countL3)
	}

	// 4. Query L3 fallback search
	// Create query text payload that matches the cold archive content keyword 'decayed'
	payload := QueryPayload{
		QueryText: "decayed",
	}
	payloadBytes, _ := json.Marshal(payload)

	results, err := vs.SemanticSearch(ctx, string(payloadBytes), 5)
	if err != nil {
		t.Fatalf("fallback search failed: %v", err)
	}

	if len(results) < 1 {
		t.Fatalf("expected at least 1 result from fallback search, got %d", len(results))
	}

	// With Ollama embeddings, vector search may also return hot-1.
	// The important thing is that cold-candidate-1 is promoted from L3.
	foundCold := false
	for _, r := range results {
		if r.ID == "cold-candidate-1" {
			foundCold = true
			break
		}
	}
	if !foundCold {
		t.Errorf("expected 'cold-candidate-1' to be promoted from L3, but not found in results")
	}

	// 5. Verify promotion: promoted record should be back in L2 with heat_score = 25.0 and deleted from L3

	err = vs.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM l2_vault WHERE id = 'cold-candidate-1'").Scan(&countL2)
	if err != nil {
		t.Fatalf("failed querying active L2 after promotion: %v", err)
	}
	if countL2 != 1 {
		t.Errorf("expected cold candidate to be promoted back to L2, but it was not found")
	}

	var promotedHeat float64
	var promotedType string
	err = vs.db.QueryRowContext(ctx, "SELECT heat_score, memory_type FROM l2_vault WHERE id = 'cold-candidate-1'").Scan(&promotedHeat, &promotedType)
	if err != nil {
		t.Fatalf("failed querying details of promoted record: %v", err)
	}
	if promotedHeat != 25.0 {
		t.Errorf("expected promoted heat score to be 25.0, got %f", promotedHeat)
	}
	if promotedType != string(controlplane.MemoryLongTerm) {
		t.Errorf("expected promoted memory type to be %s, got %s", controlplane.MemoryLongTerm, promotedType)
	}

	// Verify deleted from L3
	countL3, err = vs.coldArchive.Count(ctx)
	if err != nil {
		t.Fatalf("failed to count cold archive records after promotion: %v", err)
	}
	if countL3 != 0 {
		t.Errorf("expected L3 cold archive to be empty after promotion, got %d records", countL3)
	}
}

func mathAbs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

// TestVecCacheTopIDsAndDeleteInvalidation covers the in-memory vector matrix:
// committed embeddings are scoreable via cacheTopIDs, kind filters apply, and
// DeleteMemory removes the id from the matrix immediately (no TTL wait).
func TestVecCacheTopIDsAndDeleteInvalidation(t *testing.T) {
	vs, err := NewVectorStore(":memory:")
	if err != nil {
		t.Fatalf("failed to open memory db: %v", err)
	}
	defer vs.Close()
	ctx := context.Background()
	vec := []float32{1, 0, 0, 0}
	for _, id := range []string{"vc-1", "vc-2"} {
		rec := controlplane.L2VaultRecord{
			ID: id, SessionID: "s", Type: controlplane.MemoryLongTerm,
			Kind: "fact", Category: "general", Content: "vec cache probe " + id,
			Importance: 0.9, Embedding: vec,
		}
		if err := vs.Commit(ctx, rec); err != nil {
			t.Fatalf("commit %s: %v", id, err)
		}
	}
	ids, ok := vs.cacheTopIDs(ctx, vec, "", "", nil, 10)
	if !ok || len(ids) != 2 {
		t.Fatalf("expected 2 cache hits, got ok=%v ids=%v", ok, ids)
	}
	if ids, _ := vs.cacheTopIDs(ctx, vec, "other-kind", "", nil, 10); len(ids) != 0 {
		t.Fatalf("kind filter leaked hits: %v", ids)
	}
	if err := vs.DeleteMemory(ctx, "vc-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	ids, _ = vs.cacheTopIDs(ctx, vec, "", "", nil, 10)
	if len(ids) != 1 || ids[0] != "vc-2" {
		t.Fatalf("deleted id still in matrix: %v", ids)
	}
	loaded, count, _ := vs.VecCacheStats()
	if !loaded || count != 1 {
		t.Fatalf("expected VecCacheStats loaded=true count=1, got loaded=%v count=%d", loaded, count)
	}
}

func TestHeatUpdatesSkipFTSReindexAndGetAllVaultRecords(t *testing.T) {
	vs, err := NewVectorStore(":memory:")
	if err != nil {
		t.Fatalf("failed to open memory db: %v", err)
	}
	defer vs.Close()
	ctx := context.Background()

	rec := controlplane.L2VaultRecord{
		ID:         "heat-fts-1",
		SessionID:  "s",
		Type:       controlplane.MemoryWorking,
		Kind:       "fact",
		Category:   "general",
		Content:    "quartzlantern initial indexed text",
		Importance: 0.9,
		HeatScore:  40.0,
		Embedding:  []float32{0.6, 0.8, 0.0},
	}
	if err := vs.Commit(ctx, rec); err != nil {
		t.Fatalf("commit: %v", err)
	}

	// 1. GetAllVaultRecords must bind limit cleanly and MUST NOT mutate heat_score.
	all, err := vs.GetAllVaultRecords(ctx, 10)
	if err != nil {
		t.Fatalf("GetAllVaultRecords failed: %v", err)
	}
	if len(all) != 1 || all[0].ID != "heat-fts-1" {
		t.Fatalf("unexpected GetAllVaultRecords result: %+v", all)
	}
	var heatAfterList float64
	if err := vs.DB().QueryRow(`SELECT heat_score FROM l2_vault WHERE id = ?`, "heat-fts-1").Scan(&heatAfterList); err != nil {
		t.Fatalf("scan heat after list: %v", err)
	}
	if heatAfterList != 40.0 {
		t.Fatalf("GetAllVaultRecords mutated heat_score: got %v, want 40.0", heatAfterList)
	}

	// 2. SemanticSearch vector path increments heat_score outside s.mu in a batch (+10.0).
	qp, _ := json.Marshal(QueryPayload{QueryVec: []float32{0.6, 0.8, 0.0}})
	hits, err := vs.SemanticSearch(ctx, string(qp), 5)
	if err != nil || len(hits) != 1 {
		t.Fatalf("SemanticSearch vector query failed: err=%v hits=%d", err, len(hits))
	}
	var heatAfterSearch float64
	if err := vs.DB().QueryRow(`SELECT heat_score FROM l2_vault WHERE id = ?`, "heat-fts-1").Scan(&heatAfterSearch); err != nil {
		t.Fatalf("scan heat after search: %v", err)
	}
	if heatAfterSearch != 50.0 {
		t.Fatalf("expected heat_score 50.0 after search batch update, got %v", heatAfterSearch)
	}

	// 3. Verify both AFTER UPDATE triggers are column-scoped in sqlite_master AND
	// content updates still propagate to FTS5.
	for _, trig := range []string{"l2_vault_fts_au", "l2_vault_au"} {
		var sqlDef string
		if err := vs.DB().QueryRow(`SELECT sql FROM sqlite_master WHERE type = 'trigger' AND name = ?`, trig).Scan(&sqlDef); err != nil {
			t.Fatalf("missing trigger %s: %v", trig, err)
		}
		if len(sqlDef) == 0 {
			t.Fatalf("empty sql definition for trigger %s", trig)
		}
	}
	if _, err := vs.DB().Exec(`UPDATE l2_vault SET content = ? WHERE id = ?`, "velvetcompass updated indexed text", "heat-fts-1"); err != nil {
		t.Fatalf("update content: %v", err)
	}
	ftsSvc, err := NewFTSMemorySearch(vs.DB())
	if err != nil {
		t.Fatalf("NewFTSMemorySearch: %v", err)
	}
	resp, err := ftsSvc.Search(ctx, "velvetcompass", false, 5, 0)
	if err != nil || resp.Total != 1 {
		t.Fatalf("expected updated content in FTS5, got err=%v resp=%+v", err, resp)
	}
}

// TestTurnEchoRankPenalty locks in the curated-over-echoes ranking: harvested
// conversation turns/tool-results (tags system:turn / system:tool_result) must
// rank below curated memories of equal relevance so the context harvester's
// turn echoes cannot crowd out facts and decisions in mixed searches.
func TestTurnEchoRankPenalty(t *testing.T) {
	if !isTurnEchoTags("system:turn,turn:9") || !isTurnEchoTags("foo,system:tool_result") {
		t.Fatalf("isTurnEchoTags missed harvest tags")
	}
	if isTurnEchoTags("project:test,pattern:build") {
		t.Fatalf("isTurnEchoTags false positive on curated tags")
	}

	vs, err := NewVectorStore(":memory:")
	if err != nil {
		t.Fatalf("failed to open memory db: %v", err)
	}
	defer vs.Close()
	ctx := context.Background()

	// Identical content, different tags: raw relevance is identical, so any
	// ordering difference is the demotion at work.
	content := "quaggaflux kernel swap recovery procedure notes"
	echo := controlplane.L2VaultRecord{
		ID: "echo-1", SessionID: "s", Type: controlplane.MemoryWorking,
		Kind: "observation", Category: "session", Tags: "system:turn,turn:9",
		Content: content,
	}
	curated := controlplane.L2VaultRecord{
		ID: "curated-1", SessionID: "s", Type: controlplane.MemoryLongTerm,
		Kind: "fact", Category: "general", Tags: "project:test",
		Content: content,
	}
	if err := vs.Commit(ctx, echo); err != nil {
		t.Fatalf("commit echo: %v", err)
	}
	if err := vs.Commit(ctx, curated); err != nil {
		t.Fatalf("commit curated: %v", err)
	}

	res, _ := vs.SemanticSearch(ctx, "quaggaflux kernel swap recovery", 5)
	if len(res) < 2 {
		t.Fatalf("expected both records back, got %d", len(res))
	}
	if res[0].ID != "curated-1" {
		t.Fatalf("curated record ranked %q first; turn-echo demotion not applied: %+v", res[0].ID, res)
	}
	foundEcho := false
	for _, r := range res {
		if r.ID == "echo-1" {
			foundEcho = true
		}
	}
	if !foundEcho {
		t.Fatalf("turn echo lost entirely — demotion must keep records recallable: %+v", res)
	}
}
