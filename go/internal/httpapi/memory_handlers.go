package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/gossip"
)

func (s *Server) handleMemoryList(w http.ResponseWriter, r *http.Request) {
	memories := s.memoryManager.GetMemories()
	if memories == nil {
		memories = []string{}
	}
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	total := len(memories)
	if len(memories) > limit {
		memories = memories[:limit]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"memories": memories,
		"count":    len(memories),
		"total":    total,
	})
}

func (s *Server) handleMemoryAdd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Content  string   `json:"content"`
		Title    string   `json:"title"`
		Category string   `json:"category"`
		Tags     []string `json:"tags"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// Ingest tier (controlplane/secretredact.go): strip unambiguous credential
	// shapes BEFORE the content reaches either write path below (Manager's
	// vector store or the L2 SQLite+FTS5 index). Identity derives over the
	// redacted text downstream, keeping ids and stored content consistent.
	req.Content, _ = controlplane.RedactForIngest(req.Content)
	// Honest add contract (Phase 1 step 4): a 201 is issued only when the
	// write actually committed. The Manager's commit error used to be
	// discarded inside AddMemory, so this endpoint reported success for
	// memories that never landed in any store.
	if err := s.memoryManager.AddMemory(req.Content); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "memory write failed: " + err.Error()})
		return
	}
	l2ID := ""

	// Also index into L2 SQLite + FTS5 so memories saved by harness extensions
	// (e.g. pi hypernexus_memory_store, /tn-store, /tn-plan, /tn-summary, /tn-remember)
	// survive restarts and are immediately searchable via /api/memory/search & FTS5.
	if s.memoryReactor != nil && s.memoryReactor.VectorStore() != nil && strings.TrimSpace(req.Content) != "" {
		content := strings.TrimSpace(req.Content)
		category := strings.TrimSpace(req.Category)
		sessionID := "memory-add"
		tagsList := append([]string(nil), req.Tags...)
		if strings.HasPrefix(content, "{") {
			var wrapped map[string]any
			if json.Unmarshal([]byte(content), &wrapped) == nil {
				if inner, ok := wrapped["content"].(string); ok && strings.TrimSpace(inner) != "" {
					content = strings.TrimSpace(inner)
				}
				if cat, ok := wrapped["category"].(string); ok && category == "" {
					category = strings.TrimSpace(cat)
				}
				if sess, ok := wrapped["session"].(string); ok && strings.TrimSpace(sess) != "" {
					sessionID = strings.TrimSpace(sess)
				}
				if rawTags, ok := wrapped["tags"]; ok {
					tagsList = append(tagsList, stringArray(rawTags)...)
				}
			}
		}
		if title := strings.TrimSpace(req.Title); title != "" {
			tagsList = append(tagsList, "title="+title)
		}
		if category == "" {
			category = "general"
		}
		memType := controlplane.MemoryWorking
		if category != "observation" && category != "session" {
			memType = controlplane.MemoryLongTerm
		}
		l2ID = controlplane.DeriveMemID(content) // content-addressed: repeat adds upsert one row
		record := controlplane.L2VaultRecord{
			ID:        l2ID,
			SessionID: sessionID,
			Type:      memType,
			Kind:      "fact",
			Category:  category,
			Tags:      strings.Join(localUniqueStrings(nil, tagsList...), ","),
			Content:   content,
		}
		vs := s.memoryReactor.VectorStore()
		// ONE commit with a realistic budget (Phase 1 step 4). The old code
		// allowed 1.5s and, on failure, retried once in a background
		// goroutine whose error was discarded — the exact mechanism that
		// made accepted writes vanish silently under lock contention.
		commitCtx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		commitErr := vs.Commit(commitCtx, record)
		cancel()
		if commitErr != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "memory index commit failed: " + commitErr.Error()})
			return
		}
	}

	// If P2P gossip protocol is active, propagate the newly ingested memory to peer nodes
	if s.gossipProtocol != nil {
		// Pure side effect: fire-and-forget with a hard bound — awaiting gossip
		// inline stalled /api/memory/add indefinitely on a broken gossip transport.
		go func(content string) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			nodeID := s.mesh.LocalNodeID()
			version, _ := s.gossipProtocol.GetStore().IncrementClock(ctx)
			entry := gossip.StateEntry{
				ID:        fmt.Sprintf("mem-%d", time.Now().UnixNano()),
				Type:      "memory",
				Version:   version,
				Origin:    nodeID,
				Timestamp: time.Now().UnixMilli(),
				Content:   content,
			}
			_ = s.gossipProtocol.BroadcastUpdate(ctx, []gossip.StateEntry{entry})
		}(req.Content)
	}

	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "l2Id": l2ID})
}

func (s *Server) handleMemoryAddHistory(w http.ResponseWriter, r *http.Request) {
	var req struct {
		History []map[string]any `json:"history"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	stored := 0
	for _, item := range req.History {
		content := fmt.Sprintf("Visited: %v (%v)", item["title"], item["url"])
		if err := s.memoryManager.AddMemory(content); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "history import failed: " + err.Error(), "count": stored})
			return
		}
		stored++
	}

	writeJSON(w, http.StatusOK, map[string]any{"success": true, "count": len(req.History)})
}

func (s *Server) handleMemoryAddRelation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if s.memoryReactor == nil || s.memoryReactor.VectorStore() == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "vector store not initialized"})
		return
	}

	var req struct {
		SourceID     string  `json:"source_id"`
		TargetID     string  `json:"target_id"`
		RelationType string  `json:"relation_type"`
		Weight       float64 `json:"weight"`
		// UI alias shape: the dashboard's GraphRAG form sends the human-readable
		// triple {subject, predicate, object}. AddRelation stores opaque string
		// ids (no entity lookup), so the names map 1:1 onto the id fields - the
		// form was broken purely by field-name mismatch (2026-02-08 e2e).
		Subject   string `json:"subject"`
		Predicate string `json:"predicate"`
		Object    string `json:"object"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid json body"})
		return
	}

	// Accept either wire shape; the id-based fields win when both are present.
	if req.SourceID == "" {
		req.SourceID = req.Subject
	}
	if req.TargetID == "" {
		req.TargetID = req.Object
	}
	if req.RelationType == "" {
		req.RelationType = req.Predicate
	}

	if req.SourceID == "" || req.TargetID == "" || req.RelationType == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "source_id, target_id, and relation_type are required"})
		return
	}

	err := s.memoryReactor.VectorStore().AddRelation(r.Context(), req.SourceID, req.TargetID, req.RelationType, req.Weight)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) handleMemoryDeleteRelation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if s.memoryReactor == nil || s.memoryReactor.VectorStore() == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "vector store not initialized"})
		return
	}

	// Same wire contract as handleMemoryAddRelation: the id-based triple wins,
	// the GraphRAG form's {subject, predicate, object} names are accepted as an
	// alias (AddRelation stores opaque string ids, so names map 1:1).
	var req struct {
		SourceID     string `json:"source_id"`
		TargetID     string `json:"target_id"`
		RelationType string `json:"relation_type"`
		Subject      string `json:"subject"`
		Predicate    string `json:"predicate"`
		Object       string `json:"object"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid json body"})
		return
	}
	if req.SourceID == "" {
		req.SourceID = req.Subject
	}
	if req.TargetID == "" {
		req.TargetID = req.Object
	}
	if req.RelationType == "" {
		req.RelationType = req.Predicate
	}
	if req.SourceID == "" || req.TargetID == "" || req.RelationType == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "source_id, target_id, and relation_type are required"})
		return
	}

	if err := s.memoryReactor.VectorStore().RemoveRelation(r.Context(), req.SourceID, req.TargetID, req.RelationType); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) handleMemoryGetRelations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if s.memoryReactor == nil || s.memoryReactor.VectorStore() == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "vector store not initialized"})
		return
	}

	id := r.URL.Query().Get("id")
	if id == "" && r.Method == http.MethodPost {
		var req struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
			id = req.ID
		}
	}

	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "id parameter is required"})
		return
	}

	relations, err := s.memoryReactor.VectorStore().GetRelations(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"success": true, "relations": relations})
}

func (s *Server) handleMemorySpacedRepetitionDue(w http.ResponseWriter, r *http.Request) {
	if s.memoryReactor == nil || s.memoryReactor.VectorStore() == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "vector store not initialized"})
		return
	}
	limit := 20
	if l := r.URL.Query().Get("limit"); l != "" {
		if p, err := strconv.Atoi(l); err == nil && p > 0 && p <= 100 {
			limit = p
		}
	}
	allDue, err := s.memoryReactor.VectorStore().GetDueMemoriesRecords()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	if limit > 0 && len(allDue) > limit {
		allDue = allDue[:limit]
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "due_records": allDue, "total_due": len(allDue)})
}

func (s *Server) handleMemorySpacedRepetitionReview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if s.memoryReactor == nil || s.memoryReactor.VectorStore() == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "vector store not initialized"})
		return
	}
	var req struct {
		MemoryID string `json:"memory_id"`
		Quality  int    `json:"quality"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid json body"})
		return
	}
	if req.MemoryID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "memory_id is required"})
		return
	}
	err := s.memoryReactor.VectorStore().ReviewMemory(req.MemoryID, req.Quality)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) handleMemorySleepCycle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if s.memoryManager == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "memory manager not initialized"})
		return
	}
	err := s.memoryManager.TriggerSleepCycle(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

// handleMemoryReembed serves POST /api/memory/reembed — the one-shot
// embedding backfill (Phase 1 step 4). ReEmbedAll re-embeds every L2
// vault record whose stored vector is missing or not from the local
// model, including the records orphaned when storeEmbedding discarded
// its insert error (375 at diagnosis time). Operator-invoked only: it
// never runs at boot or on a timer; the deploy runbook calls it once
// after the swap.
func (s *Server) handleMemoryReembed(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if s.memoryReactor == nil || s.memoryReactor.VectorStore() == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "vector store not initialized"})
		return
	}
	updated, skipped, errs := s.memoryReactor.VectorStore().ReEmbedAll(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "updated": updated, "skipped": skipped, "errors": errs})
}

func (s *Server) handleMemoryGetScratchpad(w http.ResponseWriter, r *http.Request) {
	if s.memoryManager == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "memory manager not initialized"})
		return
	}
	res, err := s.memoryManager.GetScratchpad(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "scratchpad": res})
}

func (s *Server) handleMemorySetScratchpad(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if s.memoryManager == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "memory manager not initialized"})
		return
	}
	var req struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid json body"})
		return
	}
	if req.Key == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "key is required"})
		return
	}
	err := s.memoryManager.SetScratchpad(r.Context(), req.Key, req.Value)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	// Scratchpad writes (goal/objective) feed the session bootstrap; invalidate
	// the cached local bootstrap so the next GET /api/sessions/context is coherent.
	s.localBootstrapCacheGen.Add(1)
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

// handleMemoryVersionHistory — GET /api/memory/versions?id=<memoryID>
// Returns the version snapshots for a memory (git-like history).
func (s *Server) handleMemoryVersionHistory(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "id is required"})
		return
	}
	versions := s.memoryManager.VersionHistory(id)
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "id": id, "versions": versions, "count": len(versions)})
}

// handleMemoryVersionGet — GET /api/memory/versions/get?id=<memoryID>&version=<n>
// Returns a specific historical version of a memory.
func (s *Server) handleMemoryVersionGet(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	versionStr := r.URL.Query().Get("version")
	if id == "" || versionStr == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "id and version are required"})
		return
	}
	version, err := strconv.Atoi(versionStr)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "version must be an integer"})
		return
	}
	v, ok := s.memoryManager.GetVersion(id, version)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": "version not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "version": v})
}

// handleMemoryVersionList — GET /api/memory/versions/list
// Returns all memory IDs that have version history.
func (s *Server) handleMemoryVersionList(w http.ResponseWriter, r *http.Request) {
	ids := s.memoryManager.VersionedMemoryIDs()
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "ids": ids, "count": len(ids)})
}

// handleUsageMetering — GET /api/usage/metering
// Returns API call counts and storage usage.
func (s *Server) handleUsageMetering(w http.ResponseWriter, r *http.Request) {
	stats := map[string]any{
		"memoryCount":    0,
		"versionedIds":   0,
		"scratchpadKeys": 0,
		"uptimeSec":      0,
	}
	if s.memoryManager != nil {
		all, _ := s.memoryManager.GetAll()
		stats["memoryCount"] = len(all)
		stats["versionedIds"] = len(s.memoryManager.VersionedMemoryIDs())
		if sp, err := s.memoryManager.GetScratchpad(r.Context()); err == nil {
			stats["scratchpadKeys"] = len(sp)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "usage": stats})
}
