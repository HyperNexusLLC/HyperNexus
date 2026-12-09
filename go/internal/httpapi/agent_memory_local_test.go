package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
)

// The agent-memory store (.hypernexus/agent_memory/memories.json) is rewritten
// on every mutation and read concurrently. These tests lock in the two
// durability guarantees added in v1.0.17:
//   1. writes are atomic (temp file + rename; readers never see torn JSON)
//   2. the loader self-heals legacy/torn corruption instead of 503ing

func writeAgentMemoryFile(t *testing.T, workspaceRoot, raw string) string {
	t.Helper()
	dir := filepath.Join(workspaceRoot, ".hypernexus", "agent_memory")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	path := filepath.Join(dir, "memories.json")
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	return path
}

func TestSalvageAgentMemorySnapshotMergesTornDocuments(t *testing.T) {
	a := `{"version":1,"memories":[{"id":"m1","content":"first","type":"working","namespace":"project"}],"savedAt":"2026-10-20T00:00:00Z"}`
	b := `{"version":1,"memories":[{"id":"m2","content":"second","type":"working","namespace":"project"},{"id":"m1","content":"duplicate","type":"working","namespace":"project"}],"savedAt":"2026-10-20T00:00:01Z"}`
	torn := a + "\n" + b

	snap, err := salvageAgentMemorySnapshot([]byte(torn))
	if err != nil {
		t.Fatalf("salvage failed: %v", err)
	}
	if len(snap.Memories) != 2 {
		t.Fatalf("expected 2 merged memories, got %d", len(snap.Memories))
	}
	if snap.Memories[0].ID != "m1" || snap.Memories[0].Content != "first" {
		t.Fatalf("expected first occurrence of m1 to win, got %+v", snap.Memories[0])
	}
	ids := map[string]bool{}
	for _, m := range snap.Memories {
		if ids[m.ID] {
			t.Fatalf("duplicate id %q survived dedupe", m.ID)
		}
		ids[m.ID] = true
	}
}

func TestSalvageAgentMemorySnapshotRejectsGarbage(t *testing.T) {
	if _, err := salvageAgentMemorySnapshot([]byte("not json at all")); err == nil {
		t.Fatal("expected salvage to fail on pure garbage")
	}
}

func TestAgentMemoryLoaderSelfHealsCorruptFile(t *testing.T) {
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "http://127.0.0.1:1/trpc")

	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.MainConfigDir = t.TempDir()
	good := `{"version":1,"memories":[{"id":"m1","content":"alpha","type":"working","namespace":"project","metadata":{},"createdAt":"2026-10-20T00:00:00Z","accessedAt":"2026-10-20T00:00:00Z","accessCount":0},{"id":"m2","content":"beta","type":"working","namespace":"project","metadata":{},"createdAt":"2026-10-20T00:00:00Z","accessedAt":"2026-10-20T00:00:00Z","accessCount":0}]}`
	// A legacy torn write: two top-level documents spliced together.
	writeAgentMemoryFile(t, cfg.WorkspaceRoot, good+"\n"+good)

	server := New(cfg, stubDetector{})
	defer server.Close()

	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/agent-memory/stats", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("corrupt store must self-heal to 200, got %d with body %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"total":2`) {
		t.Fatalf("expected deduped total of 2 salvaged memories, got %s", recorder.Body.String())
	}
}

func TestAgentMemoryWriteIsAtomicAndLeavesNoTempFile(t *testing.T) {
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "http://127.0.0.1:1/trpc")

	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.MainConfigDir = t.TempDir()
	seedPersistedAgentMemories(t, cfg.WorkspaceRoot)
	server := New(cfg, stubDetector{})
	defer server.Close()

	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		// Distinct content per write: the F1 coalesce contract (identity =
		// type+namespace+content) must merge REPEATS of the same content but
		// never collapse genuinely distinct records — this doubles as the
		// over-collapse guard while keeping this test's real subject (atomic
		// write, no stray .tmp) intact.
		body := fmt.Sprintf(`{"content":"atomic write probe %d","tags":["test"]}`, i)
		req := httptest.NewRequest(http.MethodPost, "/api/memory/facts/add", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		server.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("facts/add expected 200, got %d with body %s", rec.Code, rec.Body.String())
		}
	}

	dir := filepath.Join(cfg.WorkspaceRoot, ".hypernexus", "agent_memory")
	if _, err := os.Stat(filepath.Join(dir, "memories.json.tmp")); !os.IsNotExist(err) {
		t.Fatalf("temp write must be renamed away, .tmp still present (err=%v)", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "memories.json"))
	if err != nil {
		t.Fatalf("read store: %v", err)
	}
	var snap localAgentMemorySnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatalf("store must remain valid JSON after concurrent-style writes: %v", err)
	}
	found := 0
	for _, m := range snap.Memories {
		if strings.Contains(m.Content, "atomic write probe") {
			found++
		}
	}
	if found != 3 {
		t.Fatalf("expected 3 probe records, got %d", found)
	}
}

func TestAgentMemoryDeleteSurvivesCorruptThenRecovers(t *testing.T) {
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "http://127.0.0.1:1/trpc")

	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.MainConfigDir = t.TempDir()
	seedPersistedAgentMemories(t, cfg.WorkspaceRoot)
	path := writeAgentMemoryFile(t, cfg.WorkspaceRoot, `{"version":1,"memories":[{"id":"gone","content":"delete me","type":"working","namespace":"project","metadata":{},"createdAt":"2026-10-20T00:00:00Z","accessedAt":"2026-10-20T00:00:00Z","accessCount":0}]}`)

	server := New(cfg, stubDetector{})
	defer server.Close()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent-memory/delete", strings.NewReader(`{"id":"gone"}`))
	req.Header.Set("Content-Type", "application/json")
	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete expected 200, got %d with body %s", rec.Code, rec.Body.String())
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read store: %v", err)
	}
	if strings.Contains(string(raw), `"gone"`) {
		t.Fatal("deleted record still present in store")
	}
	var snap localAgentMemorySnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatalf("store invalid after delete: %v", err)
	}
}

func TestCompactAgentMemoriesPreservesAllUniqueRecordsAndCollapsesDuplicates(t *testing.T) {
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "http://127.0.0.1:1/trpc")
	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.MainConfigDir = t.TempDir()

	seeded := localAgentMemorySnapshot{
		Memories: []localAgentMemoryRecord{
			{ID: "noise-1", Content: "Muse Code hook event: event.", Type: "working", Namespace: "project", Metadata: map[string]any{"source": "muse-code-plugin"}, CreatedAt: "2026-11-10T01:00:00Z", AccessedAt: "2026-11-10T01:00:00Z"},
			{ID: "noise-2", Content: "Muse Code hook event: event.", Type: "working", Namespace: "project", Metadata: map[string]any{"source": "muse-code-plugin"}, CreatedAt: "2026-11-10T01:01:00Z", AccessedAt: "2026-11-10T01:01:00Z"},
			{ID: "noise-3", Content: "Tool about to run via submit_reminder_decision.", Type: "working", Namespace: "project", Metadata: map[string]any{"source": "muse-code-plugin"}, CreatedAt: "2026-11-10T01:02:00Z", AccessedAt: "2026-11-10T01:02:00Z"},
			{ID: "noise-4", Content: "Tool finished via submit_reminder_decision.", Type: "working", Namespace: "project", Metadata: map[string]any{"source": "muse-code-plugin"}, CreatedAt: "2026-11-10T01:03:00Z", AccessedAt: "2026-11-10T01:03:00Z"},
			{ID: "noise-5", Content: "type=message.part.delta", Type: "working", Namespace: "global", Metadata: map[string]any{"source": "mimo"}, CreatedAt: "2026-11-10T01:04:00Z", AccessedAt: "2026-11-10T01:04:00Z"},
			{ID: "dup-old", Content: "File modified via edit_file: HANDOFF.md", Type: "working", Namespace: "project", AccessCount: 2, Metadata: map[string]any{"tags": []any{"hook:post-tool-use"}}, CreatedAt: "2026-11-11T02:00:00Z", AccessedAt: "2026-11-11T02:00:00Z"},
			{ID: "dup-mid", Content: "File modified via edit_file: HANDOFF.md", Type: "working", Namespace: "project", AccessCount: 3, Metadata: map[string]any{"tags": []any{"file:HANDOFF.md"}}, CreatedAt: "2026-11-12T02:00:00Z", AccessedAt: "2026-11-12T02:00:00Z"},
			{ID: "dup-new", Content: "File modified via edit_file: HANDOFF.md", Type: "working", Namespace: "project", AccessCount: 5, Metadata: map[string]any{"tags": []any{"client:muse-code"}}, CreatedAt: "2026-11-13T02:00:00Z", AccessedAt: "2026-11-13T02:00:00Z"},
			{ID: "uniq-fact", Content: "Kernel uses SQLite FTS5 BM25 for sub-15ms recall", Type: "working", Namespace: "project", Metadata: map[string]any{"tags": []any{"architecture", "fts5"}}, CreatedAt: "2026-11-14T01:00:00Z", AccessedAt: "2026-11-14T01:00:00Z"},
			{ID: "uniq-prompt", Content: "please continue to refine hypernexus", Type: "long_term", Namespace: "project", Metadata: map[string]any{"tags": []any{"user-prompt"}}, CreatedAt: "2026-11-14T02:00:00Z", AccessedAt: "2026-11-14T02:00:00Z"},
			{ID: "uniq-summary", Content: "v1.0.79 session completed cleanly", Type: "long_term", Namespace: "project", Metadata: map[string]any{"tags": []any{"session-summary"}}, CreatedAt: "2026-11-14T03:00:00Z", AccessedAt: "2026-11-14T03:00:00Z"},
			{ID: "uniq-session", Content: "active goal: ship v1.0.80", Type: "session", Namespace: "agent", Metadata: map[string]any{}, CreatedAt: "2026-11-14T04:00:00Z", AccessedAt: "2026-11-14T04:00:00Z"},
		},
	}
	rawSeed, err := json.Marshal(seeded)
	if err != nil {
		t.Fatalf("marshal seed: %v", err)
	}
	path := writeAgentMemoryFile(t, cfg.WorkspaceRoot, string(rawSeed))

	server := New(cfg, stubDetector{})
	defer server.Close()

	maintRec := httptest.NewRecorder()
	maintReq := httptest.NewRequest(http.MethodPost, "/api/memory/maintenance", nil)
	server.Handler().ServeHTTP(maintRec, maintReq)
	if maintRec.Code != http.StatusOK {
		t.Fatalf("POST /api/memory/maintenance expected 200, got %d: %s", maintRec.Code, maintRec.Body.String())
	}

	var maintEnv struct {
		Success bool `json:"success"`
		Data    struct {
			Triggered  bool           `json:"triggered"`
			Compaction map[string]any `json:"compaction"`
		} `json:"data"`
	}
	if err := json.Unmarshal(maintRec.Body.Bytes(), &maintEnv); err != nil {
		t.Fatalf("unmarshal maintenance response: %v", err)
	}
	if !maintEnv.Success || !maintEnv.Data.Triggered {
		t.Fatalf("expected success+triggered maintenance response: %s", maintRec.Body.String())
	}
	if got := int(localNumericValue(maintEnv.Data.Compaction["noisePruned"])); got != 5 {
		t.Fatalf("expected noisePruned=5, got %d (%+v)", got, maintEnv.Data.Compaction)
	}
	if got := int(localNumericValue(maintEnv.Data.Compaction["duplicatesCollapsed"])); got != 2 {
		t.Fatalf("expected duplicatesCollapsed=2, got %d (%+v)", got, maintEnv.Data.Compaction)
	}
	if got := int(localNumericValue(maintEnv.Data.Compaction["afterCount"])); got != 5 {
		t.Fatalf("expected afterCount=5 unique records retained, got %d (%+v)", got, maintEnv.Data.Compaction)
	}

	afterRaw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read compacted store: %v", err)
	}
	var afterSnap localAgentMemorySnapshot
	if err := json.Unmarshal(afterRaw, &afterSnap); err != nil {
		t.Fatalf("unmarshal compacted store: %v", err)
	}
	if len(afterSnap.Memories) != 5 {
		t.Fatalf("expected 5 records on disk, got %d", len(afterSnap.Memories))
	}

	var handoffRec *localAgentMemoryRecord
	seenContents := map[string]bool{}
	for i := range afterSnap.Memories {
		m := &afterSnap.Memories[i]
		seenContents[m.Content] = true
		if m.Content == "File modified via edit_file: HANDOFF.md" {
			handoffRec = m
		}
	}
	for _, mustKeep := range []string{
		"File modified via edit_file: HANDOFF.md",
		"Kernel uses SQLite FTS5 BM25 for sub-15ms recall",
		"please continue to refine hypernexus",
		"v1.0.79 session completed cleanly",
		"active goal: ship v1.0.80",
	} {
		if !seenContents[mustKeep] {
			t.Fatalf("missing unique record after compaction: %q", mustKeep)
		}
	}
	if handoffRec == nil {
		t.Fatal("expected collapsed HANDOFF.md record")
	}
	if handoffRec.ID != "dup-new" {
		t.Fatalf("expected newest ID dup-new retained, got %q", handoffRec.ID)
	}
	if handoffRec.AccessCount != 10 {
		t.Fatalf("expected summed AccessCount=10, got %d", handoffRec.AccessCount)
	}
	if gotOcc := int(localNumericValue(handoffRec.Metadata["occurrences"])); gotOcc != 3 {
		t.Fatalf("expected occurrences=3, got %d (%+v)", gotOcc, handoffRec.Metadata)
	}
	if gotFirst := stringValue(handoffRec.Metadata["firstSeenAt"]); gotFirst != "2026-11-11T02:00:00Z" {
		t.Fatalf("expected firstSeenAt=2026-11-11T02:00:00Z, got %q", gotFirst)
	}
}

func TestHookObservationDedupInPlaceAndNoiseShortCircuit(t *testing.T) {
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "http://127.0.0.1:1/trpc")
	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.MainConfigDir = t.TempDir()

	server := New(cfg, stubDetector{})
	defer server.Close()
	h := server.Handler()

	// 1. Pure pre-tool noise returns 200 OK without creating memories.json on disk.
	noiseRec := httptest.NewRecorder()
	noiseReq := httptest.NewRequest(http.MethodPost, "/api/memory/observations/record", strings.NewReader(`{"type":"progress","title":"muse-code:pre-tool-use","content":"Tool about to run via submit_reminder_decision.","toolName":"muse-code.pre-tool-use"}`))
	noiseReq.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(noiseRec, noiseReq)
	if noiseRec.Code != http.StatusOK || !strings.Contains(noiseRec.Body.String(), `"ephemeralNoiseSkipped":true`) {
		t.Fatalf("expected 200 ephemeral skip for pure noise, got %d: %s", noiseRec.Code, noiseRec.Body.String())
	}
	storePath := filepath.Join(cfg.WorkspaceRoot, ".hypernexus", "agent_memory", "memories.json")
	if _, err := os.Stat(storePath); !os.IsNotExist(err) {
		t.Fatalf("expected no disk write for pure telemetry noise, stat err=%v", err)
	}

	// 2. Repeated hook observation coalesces in-place with occurrences=2 instead of appending duplicates.
	for i := 0; i < 2; i++ {
		obsRec := httptest.NewRecorder()
		obsReq := httptest.NewRequest(http.MethodPost, "/api/memory/observations/record", strings.NewReader(`{"type":"progress","title":"muse-code:session-stop","content":"Muse Code session ended.","toolName":"muse-code.session-stop","metadata":{"source":"muse-code-plugin"}}`))
		obsReq.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(obsRec, obsReq)
		if obsRec.Code != http.StatusOK {
			t.Fatalf("observation write %d failed (%d): %s", i, obsRec.Code, obsRec.Body.String())
		}
	}

	raw, err := os.ReadFile(storePath)
	if err != nil {
		t.Fatalf("read store after coalesced observations: %v", err)
	}
	var snap localAgentMemorySnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatalf("unmarshal store: %v", err)
	}
	if len(snap.Memories) != 1 {
		t.Fatalf("expected 1 coalesced observation record, got %d", len(snap.Memories))
	}
	if occ := int(localNumericValue(snap.Memories[0].Metadata["occurrences"])); occ != 2 {
		t.Fatalf("expected occurrences=2 on coalesced observation, got %d (%+v)", occ, snap.Memories[0].Metadata)
	}
}

// TestLocalRecordObservationMemorySessionAttribution pins the trace-arm
// attribution fix (2026-12-08): observation records must carry the effective
// session on BOTH probe surfaces (metadata.sessionId — the field the trace
// arm's sessionOf reads — and structuredObservation.sessionId), the payload
// value wins over a metadata passthrough, and an empty payload sessionId must
// never clobber the passthrough.
func TestLocalRecordObservationMemorySessionAttribution(t *testing.T) {
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "http://127.0.0.1:1/trpc")
	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.MainConfigDir = t.TempDir()

	server := New(cfg, stubDetector{})
	defer server.Close()
	h := server.Handler()

	post := func(body string, sessionHeader ...string) {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/memory/observations/record", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if len(sessionHeader) > 0 {
			req.Header.Set("X-HyperNexus-Session", sessionHeader[0])
		}
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("observation write failed (%d): %s", rec.Code, rec.Body.String())
		}
	}

	post(`{"type":"discovery","title":"attribution probe","content":"Session-attributed observation.","toolName":"qa.probe","sessionId":"qa-session-42"}`)
	post(`{"type":"discovery","title":"metadata passthrough","content":"Metadata-carried session.","toolName":"qa.probe","metadata":{"sessionId":"meta-session-7"}}`)
	post(`{"type":"discovery","title":"empty sid no clobber","content":"Empty payload session.","toolName":"qa.probe","sessionId":"","metadata":{"sessionId":"kept-session-9"}}`)
	post(`{"type":"discovery","title":"header fallback","content":"Header-carried session.","toolName":"qa.probe"}`, "header-session-3")

	raw, err := os.ReadFile(filepath.Join(cfg.WorkspaceRoot, ".hypernexus", "agent_memory", "memories.json"))
	if err != nil {
		t.Fatalf("read store: %v", err)
	}
	var snap localAgentMemorySnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatalf("unmarshal store: %v", err)
	}
	if len(snap.Memories) != 4 {
		t.Fatalf("expected 4 observation records, got %d", len(snap.Memories))
	}
	want := map[string]string{
		"attribution probe":    "qa-session-42",
		"metadata passthrough": "meta-session-7",
		"empty sid no clobber": "kept-session-9",
		"header fallback":      "header-session-3",
	}
	for _, m := range snap.Memories {
		so, ok := m.Metadata["structuredObservation"].(map[string]any)
		if !ok {
			t.Fatalf("record missing structuredObservation: %+v", m.Metadata)
		}
		title, _ := so["title"].(string)
		exp, ok := want[title]
		if !ok {
			t.Fatalf("unexpected record title %q", title)
		}
		if got, _ := m.Metadata["sessionId"].(string); got != exp {
			t.Fatalf("record %q: metadata.sessionId=%q, want %q", title, got, exp)
		}
		if got, _ := so["sessionId"].(string); got != exp {
			t.Fatalf("record %q: structuredObservation.sessionId=%q, want %q", title, got, exp)
		}
	}
}
