package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/buildinfo"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/memorystore"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/tools"
)

type memoryBufferWriter struct {
	header http.Header
	body   bytes.Buffer
	status int
}

func (w *memoryBufferWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *memoryBufferWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.body.Write(b)
}

func compatFirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func (w *memoryBufferWriter) WriteHeader(code int) {
	w.status = code
}

func (s *Server) localUpdateAgentMemory(id string, content *string, title *string, tags []string, hasTags bool) (localAgentMemoryRecord, bool, error) {
	targetID := strings.TrimPrefix(strings.TrimSpace(id), "local-")
	if targetID == "" {
		return localAgentMemoryRecord{}, false, fmt.Errorf("missing memory id")
	}

	agentMemoryMu.Lock()
	defer agentMemoryMu.Unlock()
	records, err := s.localAgentMemories()
	if err != nil {
		return localAgentMemoryRecord{}, false, err
	}

	found := false
	var updatedRec localAgentMemoryRecord
	nowISO := time.Now().UTC().Format(time.RFC3339Nano)
	for i := range records {
		if records[i].ID != targetID {
			continue
		}
		found = true
		if content != nil && strings.TrimSpace(*content) != "" {
			records[i].Content = strings.TrimSpace(*content)
		}
		if records[i].Metadata == nil {
			records[i].Metadata = map[string]any{}
		}
		if title != nil && strings.TrimSpace(*title) != "" {
			records[i].Metadata["title"] = strings.TrimSpace(*title)
		}
		if hasTags {
			records[i].Metadata["tags"] = localUniqueStrings(nil, tags...)
		}
		records[i].AccessedAt = nowISO
		updatedRec = records[i]
		break
	}
	if !found {
		return localAgentMemoryRecord{}, false, nil
	}
	if err := s.localWriteAgentMemories(records); err != nil {
		return localAgentMemoryRecord{}, false, err
	}
	return updatedRec, true, nil
}

func (s *Server) localDeleteAgentMemoryByTag(tag string) (int, error) {
	needle := strings.TrimSpace(tag)
	if needle == "" {
		return 0, nil
	}

	agentMemoryMu.Lock()
	defer agentMemoryMu.Unlock()
	records, err := s.localAgentMemories()
	if err != nil {
		return 0, err
	}

	kept := make([]localAgentMemoryRecord, 0, len(records))
	deleted := 0
	for _, rec := range records {
		matched := false
		if rec.Metadata != nil {
			for _, t := range stringArray(rec.Metadata["tags"]) {
				if strings.EqualFold(strings.TrimSpace(t), needle) {
					matched = true
					break
				}
			}
		}
		if matched {
			deleted++
			continue
		}
		kept = append(kept, rec)
	}
	if deleted > 0 {
		if err := s.localWriteAgentMemories(kept); err != nil {
			return 0, err
		}
	}
	return deleted, nil
}

// handleRoutesCatalog serves GET /api/routes for extensions (pi, maki, mimo, hax).
func (s *Server) handleRoutesCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}

	rec := &memoryBufferWriter{}
	s.handleAPIIndex(rec, r)
	var envelope struct {
		Data APIIndex `json:"data"`
	}
	_ = json.Unmarshal(rec.body.Bytes(), &envelope)
	routes := envelope.Data.Routes

	nativeExtras := []RouteInfo{
		{Path: "/api/routes", Category: "meta", Description: "List all registered TN Kernel HTTP routes with optional ?category= and ?q= filters."},
		{Path: "/api/observability/latency", Category: "ops", Description: "Rolling 128-sample per-route p50/p95/p99 HTTP latency histogram."},
		{Path: "/api/observability/summary", Category: "ops", Description: "Compact health, memory, RepoGraph, cache hit-rate, and latency snapshot."},
		{Path: "/api/harness/doctor", Category: "control", Description: "Audit all 39 harness addons and the 33-harness x 2-model Meta parity matrix."},
		{Path: "/api/memory/fts-search", Category: "memory", Description: "Fast ~5ms SQLite FTS5 BM25 search with punctuation-safe normalization and OR fallback."},
		{Path: "/api/memory/stats", Category: "memory", Description: "Unified L2 SQLite, FTS5, scratchpad, local agent-memory, cache, and latency telemetry."},
		{Path: "/api/memory/delete", Category: "memory", Description: "Delete a memory by id or tag across L2 SQLite, FTS5, scratchpad, and local agent-memory."},
		{Path: "/api/memory/update", Category: "memory", Description: "Update an existing memory's content, tags, category, or title across L2 SQLite and local agent-memory."},
		{Path: "/api/memory/extract-relations", Category: "memory", Description: "Extract knowledge-graph entities and relations from text."},
		{Path: "/api/memory/handoff", Category: "memory", Description: "Create (POST) or pick up (GET) a cross-session agent-memory handoff artifact."},
		{Path: "/api/repograph/stats", Category: "code", Description: "Fast RepoGraph summary (built state, file/symbol/edge counts)."},
		{Path: "/api/repograph/search", Category: "code", Description: "Deterministic exact/prefix/substring symbol search over RepoGraph."},
		{Path: "/api/repograph/definitions", Category: "code", Description: "Resolve exact symbol definitions in RepoGraph."},
		{Path: "/api/repograph/references", Category: "code", Description: "Find call-site references to a symbol across indexed workspace files."},
		{Path: "/api/repograph/dependents", Category: "code", Description: "Find files importing or depending on a target file."},
		{Path: "/api/code/symbols", Category: "code", Description: "Alias for /api/repograph/search."},
		{Path: "/api/code/repomap", Category: "code", Description: "Generate a ranked repository map for the workspace or a subdirectory."},
		{Path: "/api/sessions/bus/register", Category: "sessions", Description: "Register a session on the native indexed kernel session bus."},
		{Path: "/api/sessions/bus/sessions", Category: "sessions", Description: "List active registered sessions on the native kernel session bus."},
		{Path: "/api/sessions/bus/send", Category: "sessions", Description: "Send a directed or broadcast message over the native kernel session bus."},
		{Path: "/api/sessions/bus/inbox", Category: "sessions", Description: "Poll pending messages for a session on the native kernel session bus."},
		{Path: "/api/sessions/bus/reply", Category: "sessions", Description: "Acknowledge and reply to a session-bus message."},
		{Path: "/api/sessions/bus/thread", Category: "sessions", Description: "Read unified inbound and outbound session-bus message history."},
	}

	seen := make(map[string]bool, len(routes)+len(nativeExtras))
	merged := make([]RouteInfo, 0, len(routes)+len(nativeExtras))
	for _, rt := range routes {
		if seen[rt.Path] {
			continue
		}
		seen[rt.Path] = true
		merged = append(merged, rt)
	}
	for _, rt := range nativeExtras {
		if seen[rt.Path] {
			continue
		}
		seen[rt.Path] = true
		merged = append(merged, rt)
	}

	catFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("category")))
	qFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	filtered := make([]RouteInfo, 0, len(merged))
	for _, rt := range merged {
		if catFilter != "" && strings.ToLower(rt.Category) != catFilter {
			continue
		}
		if qFilter != "" && !strings.Contains(strings.ToLower(rt.Path), qFilter) && !strings.Contains(strings.ToLower(rt.Description), qFilter) {
			continue
		}
		filtered = append(filtered, rt)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"success": true,
		"count":   len(filtered),
		"data":    filtered,
		"routes":  filtered,
	})
}

func (s *Server) collectL2Counts(ctx context.Context) (vaultCount, ftsCount, scratchCount int) {
	if s.memoryReactor == nil || s.memoryReactor.VectorStore() == nil {
		return 0, 0, 0
	}
	db := s.memoryReactor.VectorStore().DB()
	if db == nil {
		return 0, 0, 0
	}
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM l2_vault`).Scan(&vaultCount)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM l2_memory_fts`).Scan(&ftsCount)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM core_memory_scratchpad`).Scan(&scratchCount)
	return vaultCount, ftsCount, scratchCount
}

// handleMemoryStatsCompat serves GET /api/memory/stats.
func (s *Server) handleMemoryStatsCompat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	compact, err := s.localAgentMemoryStatsCompact()
	if err != nil {
		compact = map[string]any{}
	}
	vaultCount, ftsCount, scratchCount := s.collectL2Counts(r.Context())
	compact["l2Vault"] = vaultCount
	compact["ftsIndexed"] = ftsCount
	compact["scratchpadKeys"] = scratchCount
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"success": true,
		"data":    compact,
	})
}

// handleMemoryDeleteCompat serves DELETE / POST /api/memory/delete.
func (s *Server) handleMemoryDeleteCompat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	if r.Body != nil {
		var body struct {
			ID  string `json:"id"`
			Tag string `json:"tag"`
		}
		if json.NewDecoder(r.Body).Decode(&body) == nil {
			if id == "" {
				id = strings.TrimSpace(body.ID)
			}
			if tag == "" {
				tag = strings.TrimSpace(body.Tag)
			}
		}
	}
	if id == "" && tag == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "success": false, "error": "id or tag is required"})
		return
	}

	deletedCount := 0
	if id != "" {
		cleanID := strings.TrimPrefix(id, "local-")
		if s.memoryReactor != nil && s.memoryReactor.VectorStore() != nil {
			vs := s.memoryReactor.VectorStore()
			if strings.HasPrefix(id, "scratchpad-") {
				spKey := strings.TrimPrefix(id, "scratchpad-")
				if vs.DeleteScratchpadKey(r.Context(), spKey) == nil {
					deletedCount++
				}
			}
			if vs.DeleteMemory(r.Context(), id) == nil {
				deletedCount++
			}
			if cleanID != id {
				_ = vs.DeleteMemory(r.Context(), cleanID)
			}
			_ = vs.DeleteMemory(r.Context(), "fact-"+cleanID)
		}
		if okDel, _ := s.localDeleteAgentMemory(cleanID); okDel {
			deletedCount++
		}
	}

	if tag != "" {
		if s.memoryReactor != nil && s.memoryReactor.VectorStore() != nil {
			vs := s.memoryReactor.VectorStore()
			db := vs.DB()
			if db != nil {
				rows, qErr := db.QueryContext(r.Context(), `SELECT id FROM l2_vault WHERE tags LIKE ?`, "%"+tag+"%")
				if qErr == nil {
					var ids []string
					for rows.Next() {
						var mid string
						if rows.Scan(&mid) == nil && mid != "" {
							ids = append(ids, mid)
						}
					}
					_ = rows.Close()
					for _, mid := range ids {
						if vs.DeleteMemory(r.Context(), mid) == nil {
							deletedCount++
						}
					}
				}
			}
		}
		if n, _ := s.localDeleteAgentMemoryByTag(tag); n > 0 {
			deletedCount += n
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"success":      true,
		"deletedId":    id,
		"deletedTag":   tag,
		"deletedCount": deletedCount,
	})
}

// handleMemoryUpdateCompat serves POST / PUT /api/memory/update.
func (s *Server) handleMemoryUpdateCompat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	var payload map[string]any
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "success": false, "error": "invalid JSON body"})
		return
	}
	id, _ := payload["id"].(string)
	id = strings.TrimSpace(id)
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "success": false, "error": "id is required"})
		return
	}

	var contentPtr *string
	if v, ok := payload["content"].(string); ok {
		contentPtr = &v
	}
	var titlePtr *string
	if v, ok := payload["title"].(string); ok {
		titlePtr = &v
	}
	catStr, _ := payload["category"].(string)
	catStr = strings.TrimSpace(catStr)
	rawTags, hasTags := payload["tags"]
	tagsSlice := stringArray(rawTags)

	updatedAny := false

	// 1. Update local agent_memory/memories.json if ID exists there.
	localRec, localUpdated, _ := s.localUpdateAgentMemory(id, contentPtr, titlePtr, tagsSlice, hasTags)
	if localUpdated {
		updatedAny = true
	}

	// 2. Update SQLite l2_vault + FTS5 if ID exists there (or mirror localUpdated into l2_vault so FTS reflects the edit).
	if s.memoryReactor != nil && s.memoryReactor.VectorStore() != nil {
		vs := s.memoryReactor.VectorStore()
		db := vs.DB()
		if db != nil {
			cleanID := strings.TrimPrefix(id, "local-")
			candidates := []string{id}
			if cleanID != id {
				candidates = append(candidates, cleanID)
			}
			for _, cid := range candidates {
				var rec controlplane.L2VaultRecord
				var memType, createdStr string
				rowErr := db.QueryRowContext(r.Context(), `
					SELECT id, session_id, memory_type, memory_kind, category, tags, source_url, content, importance, heat_score, created_at
					FROM l2_vault WHERE id = ?
				`, cid).Scan(&rec.ID, &rec.SessionID, &memType, &rec.Kind, &rec.Category, &rec.Tags, &rec.SourceURL, &rec.Content, &rec.Importance, &rec.HeatScore, &createdStr)
				if rowErr == sql.ErrNoRows {
					continue
				}
				if rowErr == nil {
					rec.Type = controlplane.MemoryType(memType)
					if t, pErr := time.Parse("2006-01-02 15:04:05", createdStr); pErr == nil {
						rec.CreatedAt = t
					} else if t2, pErr2 := time.Parse(time.RFC3339, createdStr); pErr2 == nil {
						rec.CreatedAt = t2
					}
					if contentPtr != nil && strings.TrimSpace(*contentPtr) != "" {
						newC := strings.TrimSpace(*contentPtr)
						// Preserve JSON wrapper structure if existing record stored wrapped JSON
						var wrapped map[string]any
						if strings.HasPrefix(strings.TrimSpace(rec.Content), "{") && json.Unmarshal([]byte(rec.Content), &wrapped) == nil {
							if _, hasInner := wrapped["content"]; hasInner {
								wrapped["content"] = newC
								if hasTags {
									wrapped["tags"] = tagsSlice
								}
								if catStr != "" {
									wrapped["category"] = catStr
								}
								if b, mErr := json.Marshal(wrapped); mErr == nil {
									newC = string(b)
								}
							}
						}
						rec.Content = newC
					}
					if catStr != "" {
						rec.Category = catStr
					}
					if hasTags {
						rec.Tags = strings.Join(localUniqueStrings(nil, tagsSlice...), ",")
					}
					if titlePtr != nil && strings.TrimSpace(*titlePtr) != "" {
						existingTags := stringArray(strings.Split(rec.Tags, ","))
						filteredTags := make([]string, 0, len(existingTags)+1)
						for _, et := range existingTags {
							if !strings.HasPrefix(et, "title=") && strings.TrimSpace(et) != "" {
								filteredTags = append(filteredTags, et)
							}
						}
						filteredTags = append(filteredTags, "title="+strings.TrimSpace(*titlePtr))
						rec.Tags = strings.Join(localUniqueStrings(nil, filteredTags...), ",")
					}
					rec.LastAccessedAt = time.Now().UTC()
					if vs.Commit(r.Context(), rec) == nil {
						updatedAny = true
					}
					break
				}
			}

			// If updated in memories.json but not yet in l2_vault under that ID, index it under fact-<id> so FTS5 finds the updated text immediately.
			if localUpdated && !updatedAny {
				updatedAny = true
			}
			if localUpdated && strings.TrimSpace(localRec.Content) != "" {
				mirrorRec := controlplane.L2VaultRecord{
					ID:             "fact-" + strings.TrimPrefix(id, "local-"),
					SessionID:      "local-update",
					Type:           controlplane.MemoryLongTerm,
					Kind:           "fact",
					Category:       compatFirstNonEmpty(catStr, localRec.Namespace, "project"),
					Tags:           strings.Join(stringArray(localRec.Metadata["tags"]), ","),
					Content:        localRec.Content,
					Importance:     0.5,
					HeatScore:      50.0,
					LastAccessedAt: time.Now().UTC(),
					CreatedAt:      time.Now().UTC(),
				}
				_ = vs.Commit(r.Context(), mirrorRec)
			}
		}
	}

	if !updatedAny {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "success": false, "error": "memory id not found", "id": id})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"success": true,
		"id":      id,
		"updated": true,
	})
}

// handleMemoryExtractRelationsCompat serves POST /api/memory/extract-relations.
func (s *Server) handleMemoryExtractRelationsCompat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	var req map[string]any
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "success": false, "error": "invalid JSON body"})
		return
	}
	if _, hasText := req["text"]; !hasText {
		if c, ok := req["content"].(string); ok {
			req["text"] = c
		}
	}
	resp, err := tools.HandleExtractRelations(r.Context(), req)
	if err != nil || resp.IsError {
		errMsg := "extract relations failed"
		if err != nil {
			errMsg = err.Error()
		} else if len(resp.Content) > 0 {
			errMsg = resp.Content[0].Text
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "success": false, "error": errMsg})
		return
	}
	var parsed any
	if len(resp.Content) > 0 {
		if json.Unmarshal([]byte(resp.Content[0].Text), &parsed) != nil {
			parsed = resp.Content[0].Text
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"success": true,
		"data":    parsed,
	})
}

// handleMemoryHandoffCompat serves GET (read latest handoff) and POST (create & persist handoff) on /api/memory/handoff.
func (s *Server) handleMemoryHandoffCompat(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if s.memoryReactor != nil && s.memoryReactor.VectorStore() != nil {
			if cached, err := s.memoryReactor.VectorStore().GetScratchpadValue(r.Context(), "handoff:latest"); err == nil && strings.TrimSpace(cached) != "" {
				var parsed any
				if json.Unmarshal([]byte(cached), &parsed) != nil {
					parsed = cached
				}
				writeJSON(w, http.StatusOK, map[string]any{"ok": true, "success": true, "data": parsed})
				return
			}
		}
		artifact, err := s.localAgentMemoryHandoffArtifact(map[string]any{})
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "success": true, "data": map[string]any{"notes": ""}})
			return
		}
		var parsed any
		if json.Unmarshal([]byte(artifact), &parsed) != nil {
			parsed = artifact
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "success": true, "data": parsed})
		return
	}

	rec := &memoryBufferWriter{}
	s.handleAgentMemoryHandoff(rec, r)
	if rec.status == 0 {
		rec.status = http.StatusOK
	}
	if rec.status < 300 && s.memoryReactor != nil && s.memoryReactor.VectorStore() != nil {
		var env struct {
			Data any `json:"data"`
		}
		if json.Unmarshal(rec.body.Bytes(), &env) == nil && env.Data != nil {
			switch v := env.Data.(type) {
			case string:
				if strings.TrimSpace(v) != "" {
					_ = s.memoryReactor.VectorStore().SetScratchpadValue(r.Context(), "handoff:latest", v)
				}
			default:
				if b, mErr := json.Marshal(v); mErr == nil {
					_ = s.memoryReactor.VectorStore().SetScratchpadValue(r.Context(), "handoff:latest", string(b))
				}
			}
		}
	}
	for k, vals := range rec.Header() {
		for _, val := range vals {
			w.Header().Add(k, val)
		}
	}
	w.WriteHeader(rec.status)
	_, _ = w.Write(rec.body.Bytes())
}

// handleCodeSymbolsCompat aliases GET /api/code/symbols -> /api/repograph/search.
func (s *Server) handleCodeSymbolsCompat(w http.ResponseWriter, r *http.Request) {
	s.handleRepoGraphSearch(w, r)
}

// handleCodeRepomapCompat serves GET / POST /api/code/repomap.
func (s *Server) handleCodeRepomapCompat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	dir := strings.TrimSpace(r.URL.Query().Get("dir"))
	if dir == "" {
		dir = strings.TrimSpace(r.URL.Query().Get("path"))
	}
	if r.Method == http.MethodPost && r.Body != nil {
		var body struct {
			Dir  string `json:"dir"`
			Path string `json:"path"`
		}
		if json.NewDecoder(r.Body).Decode(&body) == nil {
			if dir == "" {
				dir = compatFirstNonEmpty(body.Dir, body.Path)
			}
		}
	}
	if dir == "" {
		dir = s.cfg.WorkspaceRoot
	} else if !filepath.IsAbs(dir) && s.cfg.WorkspaceRoot != "" {
		dir = filepath.Join(s.cfg.WorkspaceRoot, dir)
	}
	resp, err := tools.HandleRepomap(r.Context(), map[string]any{"dir": dir})
	if err != nil || resp.IsError {
		msg := "repomap failed"
		if err != nil {
			msg = err.Error()
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "success": false, "error": msg})
		return
	}
	text := ""
	if len(resp.Content) > 0 {
		text = resp.Content[0].Text
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"success": true,
		"dir":     dir,
		"data":    text,
	})
}

// handleObservabilitySummary serves GET /api/observability/summary (<2ms unified health + telemetry).
func (s *Server) handleObservabilitySummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	vaultCount, ftsCount, scratchCount := s.collectL2Counts(r.Context())
	embEntries, embMax, embHits, embMisses := memorystore.EmbedCacheStats()
	caches := map[string]any{
		"memoriesJson": AgentMemoryCacheStats(),
		"embedCache": map[string]any{
			"entries":    embEntries,
			"maxEntries": embMax,
			"hits":       embHits,
			"misses":     embMisses,
		},
	}
	if s.memoryReactor != nil && s.memoryReactor.VectorStore() != nil {
		caches["vecCache"] = s.memoryReactor.VectorStore().VecCacheTelemetry()
	}
	var rgSummary any
	if s.repoGraph != nil {
		rgSummary = s.repoGraph.GetSummary()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"service":   "hypernexus-go",
		"version":   buildinfo.Version,
		"baseUrl":   s.cfg.BaseURL(),
		"uptimeSec": int64(time.Since(s.startedAt).Seconds()),
		"memory": map[string]any{
			"l2Vault":        vaultCount,
			"ftsIndexed":     ftsCount,
			"scratchpadKeys": scratchCount,
		},
		"repograph": rgSummary,
		"caches":    caches,
		"latency":   s.latencySummary(5),
	})
}
