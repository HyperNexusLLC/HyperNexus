package httpapi

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/memorystore"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/tools"
)

//go:embed dashboard.html
var dashboardHTML string

func (s *Server) handleGetMemory(w http.ResponseWriter, r *http.Request) {
	s.handleMemoryList(w, r)
}

func (s *Server) handleExecuteCode(w http.ResponseWriter, r *http.Request) {
	s.handleCodeExec(w, r)
}

func (s *Server) handleMemorySearch(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	if query == "" {
		query = strings.TrimSpace(r.URL.Query().Get("q"))
	}
	if query == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"success": false,
			"error":   "missing query parameter",
		})
		return
	}
	limit := 5
	if limitParam := strings.TrimSpace(r.URL.Query().Get("limit")); limitParam != "" {
		if parsed, err := strconv.Atoi(limitParam); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	payload := map[string]any{"query": query, "limit": limit}
	sctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	// All three backends run in parallel with hard timeout races: none of
	// the callees may stall the handler (bridge/VSS/file clients have all
	// been observed to ignore ctx under box load).
	type upstreamResult struct {
		base string
		data any
		err  error
	}
	upCh := make(chan upstreamResult, 1)
	go func() {
		var result any
		base, err := s.callUpstreamJSON(sctx, "memory.query", payload, &result)
		upCh <- upstreamResult{base: base, data: result, err: err}
	}()
	type localResult struct {
		items    []map[string]any
		degraded error
		err      error
	}
	localCh := make(chan localResult, 1)
	go func() {
		items, degraded, err := s.localMemoryQueryResultsDetailed(query, limit)
		localCh <- localResult{items: items, degraded: degraded, err: err}
	}()
	// Also search the VectorStore (FTS5 synchronous index + semantic vectors) so
	// newly committed add_memory / facts/add records are immediately resolvable
	// before async ONNX embedding finishes.
	type vectorResult struct {
		items []map[string]any
		err   error
	}
	vectorCh := make(chan vectorResult, 1)
	go func() {
		var out []map[string]any
		var firstErr error
		seen := map[string]bool{}
		if tools.GlobalVectorStore != nil {
			if fts, fErr := memorystore.NewFTSMemorySearch(tools.GlobalVectorStore.DB()); fErr != nil {
				firstErr = fErr
			} else if ftsResp, sErr := fts.Search(sctx, query, false, limit, 0); sErr != nil {
				firstErr = sErr
			} else {
				for _, hit := range ftsResp.Results {
					rec := hit.Record
					seen[rec.ID] = true
					out = append(out, map[string]any{
						"id":       rec.ID,
						"content":  rec.Content,
						"category": rec.Category,
						"kind":     rec.Kind,
						"tags":     rec.Tags,
						"source":   "l2-fts",
					})
				}
			}
			if len(out) < limit {
				if records, vErr := tools.GlobalVectorStore.SemanticSearch(sctx, query, limit); vErr != nil {
					if firstErr == nil {
						firstErr = vErr
					}
				} else {
					for _, rec := range records {
						if seen[rec.ID] {
							continue
						}
						seen[rec.ID] = true
						out = append(out, map[string]any{
							"id":       rec.ID,
							"content":  rec.Content,
							"category": rec.Category,
							"kind":     rec.Kind,
							"tags":     rec.Tags,
							"source":   "vectorstore",
						})
					}
				}
			}
		}
		vectorCh <- vectorResult{items: out, err: firstErr}
	}()

	var result any
	var upstreamBase string
	var upstreamErr error
	select {
	case u := <-upCh:
		result, upstreamBase, upstreamErr = u.data, u.base, u.err
	case <-time.After(12 * time.Second):
		upstreamErr = context.DeadlineExceeded
	}

	// Always try local results too — addFact may have persisted locally even when
	// upstream query is available (asymmetric bridge fallback).
	var localResults []map[string]any
	var localErr error
	var localDegraded error
	select {
	case l := <-localCh:
		localResults, localDegraded, localErr = l.items, l.degraded, l.err
	case <-time.After(8 * time.Second):
		localErr = context.DeadlineExceeded
	}
	if localErr != nil {
		localResults = nil
	}

	var vectorResults []map[string]any
	var vectorErr error
	var vectorTimeout bool
	select {
	case v := <-vectorCh:
		vectorResults, vectorErr = v.items, v.err
	case <-time.After(10 * time.Second):
		vectorTimeout = true
	}

	// Honesty rule (2026-12-18): an empty result set may only be reported
	// as success when at least one leg completed cleanly AND the local
	// persisted store leg did not fail. A failed/degraded local store, or
	// every leg erroring/timing out/unconfigured, makes "no memories"
	// a claim this handler cannot make - answer 502 success:false instead
	// of the old fake-empty 200. A nil GlobalVectorStore is unconfigured,
	// not an error, but it is also not a cleanly completed leg.
	upstreamClean := upstreamErr == nil
	localClean := localErr == nil && localDegraded == nil
	vectorClean := tools.GlobalVectorStore != nil && vectorErr == nil && !vectorTimeout
	emptySearchFailure := func(count int) (string, bool) {
		if count > 0 {
			return "", false
		}
		if localErr != nil || localDegraded != nil {
			legErr := localErr
			if legErr == nil {
				legErr = localDegraded
			}
			return fmt.Sprintf("memory search cannot assert an empty result: local persisted memory store leg failed: %v", legErr), true
		}
		if !upstreamClean && !localClean && !vectorClean {
			return "memory search cannot assert an empty result: no memory backend completed cleanly (upstream, local, and vector legs unavailable, failed, or timed out)", true
		}
		return "", false
	}

	if upstreamErr == nil {
		merged := result
		if len(localResults) > 0 {
			upstreamItems := toSlice(result)
			merged = mergeMemoryResults(upstreamItems, localResults, limit)
		}
		if len(vectorResults) > 0 {
			mergedItems := toSlice(merged)
			merged = mergeMemoryResults(mergedItems, vectorResults, limit)
		}
		if failMsg, fail := emptySearchFailure(len(toSlice(merged))); fail {
			writeJSON(w, http.StatusBadGateway, map[string]any{
				"success": false,
				"error":   failMsg,
			})
			return
		}
		if merged == nil {
			merged = []map[string]any{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"data":    merged,
			"sources": searchSources(upstreamBase != "", len(localResults) > 0, len(vectorResults) > 0),
			"bridge": map[string]any{
				"upstreamBase": upstreamBase,
				"procedure":    "memory.query",
			},
		})
		return
	}

	// Merge, not concatenate (2026-12-08): the raw append of local+vector
	// surfaced every duplicated writer copy twice - route the fallback
	// through the same dedup-merge the upstream path uses so behavior is
	// identical whether or not the upstream bridge is reachable.
	mergedLocal := mergeMemoryResults(localResults, vectorResults, limit)

	if failMsg, fail := emptySearchFailure(len(mergedLocal)); fail {
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"success": false,
			"error":   failMsg,
		})
		return
	}

	if localErr != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"success": false,
			"error":   localErr.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    mergedLocal,
		"sources": searchSources(false, len(localResults) > 0, len(vectorResults) > 0),
		"bridge": map[string]any{
			"fallback":  "go-local-memory",
			"procedure": "memory.query",
			"reason":    "upstream unavailable; using local persisted memory search",
		},
	})
}

// searchSources reports which memory backends contributed to a response.
func searchSources(upstream, local, vector bool) []string {
	var src []string
	if upstream {
		src = append(src, "upstream")
	}
	if local {
		src = append(src, "local-json")
	}
	if vector {
		src = append(src, "vectorstore")
	}
	if len(src) == 0 {
		src = []string{"none"}
	}
	return src
}

// toSlice normalizes an upstream query result into a []map[string]any slice.
func toSlice(result any) []map[string]any {
	switch value := result.(type) {
	case []map[string]any:
		return value
	case []any:
		items := make([]map[string]any, 0, len(value))
		for _, entry := range value {
			if item, ok := entry.(map[string]any); ok {
				items = append(items, item)
			}
		}
		return items
	case map[string]any:
		if nested, ok := value["results"].([]any); ok {
			items := make([]map[string]any, 0, len(nested))
			for _, entry := range nested {
				if item, ok := entry.(map[string]any); ok {
					items = append(items, item)
				}
			}
			return items
		}
		return []map[string]any{value}
	default:
		return nil
	}
}

// mergeMemoryResults combines upstream and local results, dedupes by id, and caps at limit.
func mergeMemoryResults(upstream, local []map[string]any, limit int) []map[string]any {
	seen := map[string]struct{}{}
	// Content-level dedup (2026-12-08): two WRITERS persist the same content
	// under DIFFERENT ids - the explicit add path mints mem-add-* and the turn
	// harvester mints mem-* - so id-only dedup surfaced every fact twice (or
	// four times where both sources contributed both copies). Key on
	// normalized content; when copies collide keep the RICHER record (the
	// tagged explicit one outranks the untagged harvester copy).
	seenContent := map[string]int{}
	merged := make([]map[string]any, 0, len(upstream)+len(local))
	for _, item := range append(append([]map[string]any{}, upstream...), local...) {
		id := stringValue(item["id"])
		if id == "" {
			id = stringValue(item["uuid"])
		}
		if id != "" {
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
		}
		key := tools.MemoryContentKey(stringValue(item["content"]))
		if key != "" {
			if idx, dup := seenContent[key]; dup {
				if countTags(item["tags"]) > countTags(merged[idx]["tags"]) {
					merged[idx] = item
				}
				continue
			}
			seenContent[key] = len(merged)
		}
		merged = append(merged, item)
	}
	if limit > 0 && len(merged) > limit {
		merged = merged[:limit]
	}
	return merged
}

// countTags counts tags across the heterogeneous shapes memory records
// carry (the 2026-12-08 writer-fix lesson: kernel records store CSV strings,
// legacy envelopes carry arrays, and both may be absent/empty).
func countTags(v any) int {
	switch t := v.(type) {
	case []any:
		return len(t)
	case []string:
		return len(t)
	case string:
		if strings.TrimSpace(t) == "" {
			return 0
		}
		return len(strings.Split(t, ","))
	default:
		return 0
	}
}

func (s *Server) handleMemoryContexts(w http.ResponseWriter, r *http.Request) {
	var result any
	upstreamBase, err := s.callUpstreamJSON(r.Context(), "memory.listContexts", nil, &result)
	if err == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"data":    result,
			"bridge": map[string]any{
				"upstreamBase": upstreamBase,
				"procedure":    "memory.listContexts",
			},
		})
		return
	}

	contexts, localErr := s.localMemoryContexts()
	if localErr != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"success": false,
			"error":   localErr.Error(),
		})
		return
	}

	// Format contexts for compatibility
	formatted := make([]map[string]any, 0, len(contexts))
	for index, ctx := range contexts {
		metadata, _ := ctx["metadata"].(map[string]any)
		responseMetadata := cloneMap(metadata)
		responseMetadata["title"] = stringValue(ctx["title"])
		responseMetadata["source"] = stringValue(ctx["source"])
		responseMetadata["createdAt"] = ctx["createdAt"]
		responseMetadata["chunks"] = ctx["chunks"]
		formatted = append(formatted, map[string]any{
			"id":       localMemoryContextID(ctx, index+1),
			"content":  stringValue(ctx["content"]),
			"metadata": responseMetadata,
			"score":    1,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    formatted,
		"bridge": map[string]any{
			"fallback":  "go-local-memory",
			"procedure": "memory.listContexts",
			"reason":    "upstream unavailable; using local persisted contexts",
		},
	})
}

func (s *Server) handleMemorySectionedStatus(w http.ResponseWriter, r *http.Request) {
	status, err := memorystore.ReadStatus(s.cfg.WorkspaceRoot)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"success": false,
			"error":   err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    status,
	})
}

func (s *Server) handleMemoryFTSearch(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		query = strings.TrimSpace(r.URL.Query().Get("query"))
	}
	if query == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "missing query"})
		return
	}
	limit := 20
	if l := r.URL.Query().Get("limit"); l != "" {
		if p, err := strconv.Atoi(l); err == nil && p > 0 && p <= 100 {
			limit = p
		}
	}
	offset := 0
	if o := r.URL.Query().Get("offset"); o != "" {
		if p, err := strconv.Atoi(o); err == nil && p >= 0 {
			offset = p
		}
	}
	includeCold := r.URL.Query().Get("cold") == "true"

	if tools.GlobalVectorStore == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "vector store not initialized"})
		return
	}

	fts, err := memorystore.NewFTSMemorySearch(tools.GlobalVectorStore.DB())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}

	results, err := fts.Search(r.Context(), query, includeCold, limit, offset)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    results.Results,
		"total":   results.Total,
		"offset":  results.Offset,
		"limit":   results.Limit,
	})
}

// runLocalMemoryMaintenance executes lossless memories.json compaction plus
// L2/L3 SQLite vector-store consolidation, decay, and cold-archive burial.
func (s *Server) runLocalMemoryMaintenance(ctx context.Context) map[string]any {
	var results []string

	compaction, compactErr := s.localCompactAgentMemories(true)
	if compactErr != nil {
		results = append(results, "agent-memory-compaction: "+compactErr.Error())
	} else {
		results = append(results, fmt.Sprintf(
			"agent-memory-compaction: complete (retained=%v noisePruned=%v duplicatesCollapsed=%v)",
			compaction["afterCount"], compaction["noisePruned"], compaction["duplicatesCollapsed"],
		))
	}

	var vs *memorystore.VectorStore
	if s.memoryReactor != nil && s.memoryReactor.VectorStore() != nil {
		vs = s.memoryReactor.VectorStore()
	} else if tools.GlobalVectorStore != nil {
		vs = tools.GlobalVectorStore
	}

	var vaultCount, coldCount int
	if vs != nil {
		if err := vs.ForgettingCurveDecay(ctx); err != nil {
			results = append(results, "forgetting-curve-decay: "+err.Error())
		} else {
			results = append(results, "forgetting-curve-decay: complete")
		}

		if err := vs.ConsolidateMemories(ctx); err != nil {
			results = append(results, "consolidation: "+err.Error())
		} else {
			results = append(results, "consolidation: complete")
		}

		if err := vs.ApplyDecay(ctx); err != nil {
			results = append(results, "apply-decay: "+err.Error())
		} else {
			results = append(results, "apply-decay: complete")
		}

		limbo, lErr := memorystore.NewLimboVault(vs.DB())
		if lErr == nil {
			if err := memorystore.BuryOrphanedMemories(ctx, vs.DB(), limbo); err != nil {
				results = append(results, "orphan-burial: "+err.Error())
			} else {
				results = append(results, "orphan-burial: complete")
			}
			if err := memorystore.DreamCycle(ctx, vs.DB()); err != nil {
				results = append(results, "dream-cycle: "+err.Error())
			} else {
				results = append(results, "dream-cycle: complete")
			}
		}

		_ = vs.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM l2_vault").Scan(&vaultCount)
	}

	coldCount, _ = s.cachedColdArchiveCount(ctx)

	out := map[string]any{
		"triggered": true,
		"steps":     results,
		"vault":     vaultCount,
		"cold":      coldCount,
	}
	if compaction != nil {
		out["compaction"] = compaction
	}
	return out
}

func (s *Server) handleMemoryMaintenanceLocal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "use POST"})
		return
	}
	summary := s.runLocalMemoryMaintenance(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"success":    true,
		"data":       summary["steps"],
		"vault":      summary["vault"],
		"cold":       summary["cold"],
		"compaction": summary["compaction"],
	})
}

func (s *Server) handleProjectSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "use POST"})
		return
	}
	if tools.GlobalVectorStore == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "vector store not initialized"})
		return
	}
	files, memories, err := memorystore.SyncAllProjectMemDBs(r.Context(), s.cfg.WorkspaceRoot, tools.GlobalVectorStore)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success":  true,
		"files":    files,
		"imported": memories,
	})
}

// deriveMemID is the stable identity for a memory when the client does not
// supply one. Canonical implementation: controlplane.DeriveMemID (memorystore
// writes through the same rule, so same content => same id EVERYWHERE and
// repeat stores are TRUE no-ops — the 2026-12-08 write-side idempotence fix).
// The mem- prefix is load-bearing (extract_relations recognizes it).
func deriveMemID(content string) string {
	return controlplane.DeriveMemID(content)
}

// handleProjectAppend writes ONE memory into a project's .memdb (git-tracked).
// This is the WRITE-direction counterpart to project/sync (which IMPORTS
// existing .memdb files into the vault): the pi extension's memory_store tool
// promises "project .memdb (name)" and this endpoint is what actually fulfils
// it. Fail-closed on unknown/hazardous project names (path traversal), and
// idempotent by record id (the .memdb insert is INSERT OR IGNORE).
func (s *Server) handleProjectAppend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "use POST"})
		return
	}
	var req struct {
		Project string `json:"project"`
		Record  struct {
			ID         string  `json:"id"`
			SessionID  string  `json:"session_id"`
			Kind       string  `json:"memory_kind"`
			Category   string  `json:"category"`
			Tags       string  `json:"tags"`
			Content    string  `json:"content"`
			Importance float64 `json:"importance"`
		} `json:"record"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": err.Error()})
		return
	}
	// Fail-closed path safety: the project name must be a single path segment.
	// A name like ".." or "a/b" could otherwise redirect the write outside
	// the workspace.
	if req.Project == "" || req.Project != filepath.Base(req.Project) || strings.ContainsAny(req.Project, "/\\") || req.Project == "." || req.Project == ".." {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "unsafe or missing project name"})
		return
	}
	if strings.TrimSpace(req.Record.Content) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "record.content is required"})
		return
	}
	// Ingest tier (controlplane/secretredact.go): strip credential shapes
	// BEFORE deriveMemID below — the id must derive over redacted content or
	// the same memory mints different ids across write paths and machines.
	req.Record.Content, _ = controlplane.RedactForIngest(req.Record.Content)
	rec := controlplane.L2VaultRecord{
		ID:         req.Record.ID,
		SessionID:  req.Record.SessionID,
		Kind:       req.Record.Kind,
		Category:   req.Record.Category,
		Tags:       req.Record.Tags,
		Content:    req.Record.Content,
		Importance: req.Record.Importance,
	}
	if rec.ID == "" {
		// Deterministic, not time-minted (see deriveMemID): repeated stores
		// of one memory collapse to one row. A reclassified re-store (same
		// text, different category) is a deliberate no-op here - the vault
		// copy carries fresh metadata and search keeps the richer record.
		rec.ID = deriveMemID(rec.Content)
	}
	if rec.Kind == "" {
		rec.Kind = "fact"
	}
	// Resolve the project directory: the client sends the project DIRECTORY
	// NAME (basename), so when it matches the workspace root's own basename
	// the .memdb belongs at the workspace root itself — not a nested
	// <root>/<same-name>/ subdir (which is what the first build produced).
	projectDir := filepath.Join(s.cfg.WorkspaceRoot, req.Project)
	if filepath.Base(s.cfg.WorkspaceRoot) == req.Project {
		projectDir = s.cfg.WorkspaceRoot
	}
	pdb, err := memorystore.OpenProjectDB(filepath.Join(projectDir, ".memdb"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	defer pdb.Close()
	if err := pdb.Store(r.Context(), rec); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "path": pdb.Path(), "id": rec.ID})
}

func (s *Server) handleProjectSplit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "use POST"})
		return
	}
	if tools.GlobalVectorStore == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "vector store not initialized"})
		return
	}
	files, memories, err := memorystore.RetroactivelySplitMemoriesById(r.Context(), tools.GlobalVectorStore, s.cfg.WorkspaceRoot)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success":  true,
		"files":    files,
		"memories": memories,
		"note":     "Retroactively split memories by project tag. New .memdb files created in project directories.",
	})
}

func (s *Server) withColdArchive(fn func(*memorystore.L3ColdArchive) error) error {
	if vs := s.activeVectorStore(); vs != nil && vs.ColdArchive() != nil {
		return fn(vs.ColdArchive())
	}
	dbPath := filepath.Join(s.cfg.ConfigDir, "l3_cold_archive.db")
	cold, err := memorystore.NewColdArchive(dbPath)
	if err != nil {
		return err
	}
	defer cold.Close()
	return fn(cold)
}

func (s *Server) handleColdArchiveSearch(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "missing q query parameter"})
		return
	}
	limit := 20
	if l := r.URL.Query().Get("limit"); l != "" {
		if p, err := strconv.Atoi(l); err == nil && p > 0 && p <= 100 {
			limit = p
		}
	}
	var results []controlplane.L2VaultRecord
	err := s.withColdArchive(func(cold *memorystore.L3ColdArchive) error {
		var sErr error
		results, sErr = cold.SearchCold(r.Context(), query, limit)
		return sErr
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": results, "total": len(results)})
}

func (s *Server) cachedColdArchiveCount(ctx context.Context) (int, error) {
	if vs := s.activeVectorStore(); vs != nil && vs.ColdArchive() != nil {
		return vs.ColdArchive().Count(ctx)
	}
	if s.cfg.ConfigDir == "" {
		return 0, nil
	}
	dbPath := filepath.Join(s.cfg.ConfigDir, "l3_cold_archive.db")
	st, statErr := os.Stat(dbPath)
	if statErr != nil {
		if os.IsNotExist(statErr) {
			return 0, nil
		}
		return 0, statErr
	}
	var walMod, walSize int64
	if walSt, wErr := os.Stat(dbPath + "-wal"); wErr == nil {
		walMod = walSt.ModTime().UnixNano()
		walSize = walSt.Size()
	}
	cacheKey := fmt.Sprintf("cold:count:%s:%d:%d:%d:%d", dbPath, st.ModTime().UnixNano(), st.Size(), walMod, walSize)
	if s.cacheService != nil {
		if cached, ok := s.cacheService.Get(cacheKey); ok {
			if n, okCast := cached.(int); okCast {
				return n, nil
			}
		}
	}
	cold, err := memorystore.NewColdArchive(dbPath)
	if err != nil {
		return 0, err
	}
	defer cold.Close()
	count, err := cold.Count(ctx)
	if err != nil {
		return 0, err
	}
	if s.cacheService != nil {
		s.cacheService.SetTTL(cacheKey, count, 60000)
	}
	return count, nil
}

func (s *Server) handleColdArchiveCount(w http.ResponseWriter, r *http.Request) {
	count, err := s.cachedColdArchiveCount(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "count": count})
}

func (s *Server) handleColdArchivePromote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON"})
		return
	}
	if req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "missing id"})
		return
	}
	var record *controlplane.L2VaultRecord
	err := s.withColdArchive(func(cold *memorystore.L3ColdArchive) error {
		var pErr error
		record, pErr = cold.Promote(r.Context(), req.ID)
		return pErr
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	if vs := s.activeVectorStore(); record != nil && vs != nil {
		_ = vs.Commit(r.Context(), *record)
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": record})
}

func (s *Server) handleCommercialLicense(w http.ResponseWriter, r *http.Request) {
	if s.commercialWrapper == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"data":    map[string]any{"valid": false, "licensedTo": "", "features": []string{}},
		})
		return
	}
	info := s.commercialWrapper.Info()
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": info})
}

func (s *Server) handleCommercialAudit(w http.ResponseWriter, r *http.Request) {
	limit := 20
	if l := r.URL.Query().Get("limit"); l != "" {
		if p, err := strconv.Atoi(l); err == nil && p > 0 && p <= 100 {
			limit = p
		}
	}
	if s.auditor == nil {
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": []map[string]any{}})
		return
	}
	logs := s.auditor.Recent(limit)
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": logs})
}

func (s *Server) handleCommercialRoles(w http.ResponseWriter, r *http.Request) {
	if s.commercialWrapper == nil {
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": []map[string]any{}})
		return
	}
	roles := s.commercialWrapper.GetRoles()
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": roles})
}

func (s *Server) handleCommercialUpdateSSO(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.commercialWrapper == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "commercial service unavailable"})
		return
	}
	var sso map[string]string
	if err := json.NewDecoder(r.Body).Decode(&sso); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": err.Error()})
		return
	}
	if err := s.commercialWrapper.UpdateSSO(sso); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) handleCommercialUpdateRoles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.commercialWrapper == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "commercial service unavailable"})
		return
	}
	var roles []map[string]any
	if err := json.NewDecoder(r.Body).Decode(&roles); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": err.Error()})
		return
	}
	if err := s.commercialWrapper.UpdateRoles(roles); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) handleMemoryArchiveSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{
			"success": false,
			"error":   "method not allowed",
		})
		return
	}

	var req struct {
		SessionID string   `json:"sessionId"`
		History   []string `json:"history"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"success": false,
			"error":   "invalid JSON payload: " + err.Error(),
		})
		return
	}

	if req.SessionID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"success": false,
			"error":   "missing sessionId",
		})
		return
	}

	if s.memoryArchiver == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"success": false,
			"error":   "memory archiver not initialized",
		})
		return
	}

	err := s.memoryArchiver.TakeSnapshot(r.Context(), req.SessionID, req.History)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"success": false,
			"error":   "failed to take session snapshot: " + err.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
	})
}

func (s *Server) handleLimboBury(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if tools.GlobalVectorStore == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "vector store not initialized"})
		return
	}
	limbo, err := memorystore.NewLimboVault(tools.GlobalVectorStore.DB())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	var req struct {
		ID     string `json:"id"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON"})
		return
	}
	rec := controlplane.L2VaultRecord{ID: req.ID}
	reason := memorystore.LimboReason(req.Reason)
	switch reason {
	case memorystore.LimboLost, memorystore.LimboForgotten, memorystore.LimboDiscarded, memorystore.LimboDecayed, memorystore.LimboReplaced:
	default:
		reason = memorystore.LimboDiscarded
	}
	if err := limbo.Bury(r.Context(), rec, reason); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) handleLimboSearch(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := 20
	if l := r.URL.Query().Get("limit"); l != "" {
		if p, err := strconv.Atoi(l); err == nil && p > 0 && p <= 100 {
			limit = p
		}
	}
	if tools.GlobalVectorStore == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "vector store not initialized"})
		return
	}
	limbo, err := memorystore.NewLimboVault(tools.GlobalVectorStore.DB())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	if query != "" {
		results, err := limbo.SearchLimbo(r.Context(), query, limit)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": results})
		return
	}
	stats, err := limbo.Stats(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "stats": stats})
}

func (s *Server) handleLimboResurrect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if tools.GlobalVectorStore == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "vector store not initialized"})
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON"})
		return
	}
	limbo, err := memorystore.NewLimboVault(tools.GlobalVectorStore.DB())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	rec, err := limbo.Resurrect(r.Context(), req.ID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": err.Error()})
		return
	}
	if err := tools.GlobalVectorStore.Commit(r.Context(), *rec); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": rec})
}

func (s *Server) handleMemoryReEmbed(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}

	if tools.GlobalVectorStore == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "vector store not initialized"})
		return
	}

	updated, skipped, errs := tools.GlobalVectorStore.ReEmbedAll(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"updated": updated,
			"skipped": skipped,
			"errors":  errs,
		},
	})
}

func (s *Server) handleMemoryMigrateScratchpad(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}

	if tools.GlobalVectorStore == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "vector store not initialized"})
		return
	}

	migrated, err := tools.GlobalVectorStore.MigrateScratchpadToL2(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"migrated": migrated,
		},
	})
}

// dashboardTokenFromRequest accepts ?token=, X-Dashboard-Token, Authorization: Bearer,
// or the hn_dash_token cookie — first non-empty wins.
func dashboardTokenFromRequest(r *http.Request) string {
	if got := strings.TrimSpace(r.URL.Query().Get("token")); got != "" {
		return got
	}
	if got := strings.TrimSpace(r.Header.Get("X-Dashboard-Token")); got != "" {
		return got
	}
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); auth != "" {
		const prefix = "Bearer "
		if len(auth) > len(prefix) && strings.EqualFold(auth[:len(prefix)], prefix) {
			return strings.TrimSpace(auth[len(prefix):])
		}
	}
	if c, err := r.Cookie("hn_dash_token"); err == nil {
		return strings.TrimSpace(c.Value)
	}
	return ""
}

// requireWriteAuth enforces the dashboard token on mutating memory APIs when set.
// GET/read endpoints stay open so semantic search still works for local agents.
func (s *Server) requireWriteAuth(w http.ResponseWriter, r *http.Request) bool {
	token := strings.TrimSpace(os.Getenv("HYPERNEXUS_DASHBOARD_TOKEN"))
	if token == "" {
		return true
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return true
	}
	if dashboardTokenFromRequest(r) != token {
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"success": false,
			"error":   "dashboard token required for write operations",
		})
		return false
	}
	return true
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	// Optional shared-token auth: set HYPERNEXUS_DASHBOARD_TOKEN to require it.
	token := strings.TrimSpace(os.Getenv("HYPERNEXUS_DASHBOARD_TOKEN"))
	if token != "" {
		if dashboardTokenFromRequest(r) != token {
			w.Header().Set("WWW-Authenticate", `Bearer realm="hypernexus-dashboard"`)
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"success": false,
				"error":   "dashboard token required (HYPERNEXUS_DASHBOARD_TOKEN)",
			})
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(dashboardHTML))
}
