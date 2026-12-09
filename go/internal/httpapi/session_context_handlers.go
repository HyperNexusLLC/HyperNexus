package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/interop"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/memorystore"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/tools"
)

type SessionBootstrapPayload struct {
	Goal                   string           `json:"goal,omitempty"`
	Objective              string           `json:"objective,omitempty"`
	Handoff                string           `json:"handoff,omitempty"`
	SummaryCount           int              `json:"summaryCount"`
	ObservationCount       int              `json:"observationCount"`
	ToolAdvertisementCount int              `json:"toolAdvertisementCount"`
	Memories               []map[string]any `json:"memories,omitempty"`
	Prompt                 string           `json:"prompt"`
}

type SessionContext struct {
	ActiveGoal       string                  `json:"activeGoal,omitempty"`
	LastObjective    string                  `json:"lastObjective,omitempty"`
	Startup          StartupStatus           `json:"startup"`
	Bootstrap        SessionBootstrapPayload `json:"bootstrap"`
	RecommendedTools any                     `json:"recommendedTools"`
	ToolAds          any                     `json:"toolAds"`
	Bridge           map[string]any          `json:"bridge"`
}

func (s *Server) activeVectorStore() *memorystore.VectorStore {
	if s.memoryReactor != nil && s.memoryReactor.VectorStore() != nil {
		return s.memoryReactor.VectorStore()
	}
	return tools.GlobalVectorStore
}

const (
	startupStatusFreshTTLMS = 60000
	startupStatusStaleTTLMS = 300000
	// localBootstrapCacheTTLMS bounds staleness for the LOCAL fallback
	// bootstrap. Correctness comes from the generation counter folded into
	// the key (server.go localBootstrapCacheGen): every POST
	// /api/memory/context/save bumps it, so the next read rebuilds even
	// though the request params (the rest of the key) are unchanged. The TTL
	// only covers out-of-band store edits; 30s matches the startup cache's
	// freshness class.
	localBootstrapCacheTTLMS = 30000
	// upstreamBreakerCooldownMS: how long a failed upstream phase keeps the
	// circuit OPEN (see callUpstreamJSON). While open, fallback-capable reads
	// skip the dial probe entirely and go straight to the local fallback.
	// Tuned 15s -> 5min after measurement (2026-02-08): the multi-candidate
	// dial probe against the dead sidecar ports costs ~2s, so a 15s cooldown
	// levied that tax on the first request of every 15s window — and the
	// dashboard's tRPC mega-batch inherits its slowest member, dragging every
	// panel behind it. 5min makes the tax once per window instead of four;
	// the cooldown expiry is still the half-open probe (one attempt,
	// re-opens on failure), so upstream recovery latency stays bounded at 5min.
	upstreamBreakerCooldownMS = 300000
)

// cachedLocalSessionBootstrap memoizes the local fallback bootstrap per
// (goal, objective) pair. The session-context warm path rebuilds this on
// every upstream-miss, which costs a scratchpad + vault + handoff read
// (~50ms once the live vault grew past ~65k rows — the exact failure in
// session_context_native_test.go's <35ms warm budget). Repeats of the same
// goal/objective now hit this cache instead of re-reading the stores.
func (s *Server) cachedLocalSessionBootstrap(ctx context.Context, activeGoal, lastObjective string) SessionBootstrapPayload {
	if s.cacheService == nil {
		return s.buildLocalSessionBootstrap(ctx, activeGoal, lastObjective)
	}
	key := fmt.Sprintf("session:local-bootstrap:%d:%s\x00%s", s.localBootstrapCacheGen.Load(), strings.TrimSpace(activeGoal), strings.TrimSpace(lastObjective))
	if cached, ok := s.cacheService.Get(key); ok {
		if payload, okCast := cached.(SessionBootstrapPayload); okCast {
			return payload
		}
	}
	payload := s.buildLocalSessionBootstrap(ctx, activeGoal, lastObjective)
	s.cacheService.SetTTL(key, payload, localBootstrapCacheTTLMS)
	return payload
}

func (s *Server) storeStartupStatusCache(st StartupStatus) {
	if s.cacheService == nil {
		return
	}
	s.cacheService.SetTTL("startup:status", st, startupStatusFreshTTLMS)
	s.cacheService.SetTTL("startup:status:stale", st, startupStatusStaleTTLMS)
}

func (s *Server) cachedOrFreshStartupStatus(ctx context.Context) (StartupStatus, error) {
	if strings.TrimSpace(os.Getenv("HYPERNEXUS_TRPC_UPSTREAM")) != "" || s.cacheService == nil {
		return s.buildStartupStatus(ctx)
	}
	if cached, ok := s.cacheService.Get("startup:status"); ok {
		if st, okCast := cached.(StartupStatus); okCast {
			st.Uptime = time.Since(s.startedAt).Milliseconds()
			return st, nil
		}
	}
	if stale, ok := s.cacheService.Get("startup:status:stale"); ok {
		if st, okCast := stale.(StartupStatus); okCast {
			if s.startupRefreshRunning.CompareAndSwap(false, true) {
				go func() {
					defer s.startupRefreshRunning.Store(false)
					bgCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
					defer cancel()
					if fresh, err := s.buildStartupStatus(bgCtx); err == nil {
						s.storeStartupStatusCache(fresh)
					}
				}()
			}
			st.Uptime = time.Since(s.startedAt).Milliseconds()
			return st, nil
		}
	}
	built, err := s.buildStartupStatus(ctx)
	if err != nil {
		return StartupStatus{}, err
	}
	s.storeStartupStatusCache(built)
	return built, nil
}

func compactPromptSnippet(raw string, maxRunes int) string {
	collapsed := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	if maxRunes <= 0 {
		return collapsed
	}
	runes := []rune(collapsed)
	if len(runes) <= maxRunes {
		return collapsed
	}
	return string(runes[:maxRunes]) + "..."
}

func extractHandoffSummary(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
		var obj map[string]any
		if err := json.Unmarshal([]byte(trimmed), &obj); err == nil {
			parts := make([]string, 0, 3)
			for _, key := range []string{"notes", "summary", "handoff", "goal", "nextSteps", "content"} {
				if val := strings.TrimSpace(stringValue(obj[key])); val != "" {
					parts = append(parts, val)
				}
			}
			if len(parts) > 0 {
				return strings.Join(parts, " | ")
			}
			// Handoff JSON artifact with empty notes and only stats metadata -> treat as empty
			if _, hasStats := obj["stats"]; hasStats {
				return ""
			}
		}
	}
	return trimmed
}

func unwrapStoredMemoryContent(rawContent, fallbackKind, fallbackCategory, rawTags string) (title, body, kindLabel string) {
	trimmed := strings.TrimSpace(rawContent)
	body = trimmed
	if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
		var obj map[string]any
		if err := json.Unmarshal([]byte(trimmed), &obj); err == nil {
			title = strings.TrimSpace(stringValue(obj["title"]))
			if c := strings.TrimSpace(stringValue(obj["content"])); c != "" {
				body = c
			} else if s := strings.TrimSpace(stringValue(obj["summary"])); s != "" {
				body = s
			} else if t := strings.TrimSpace(stringValue(obj["text"])); t != "" {
				body = t
			}
			if k := strings.TrimSpace(stringValue(obj["kind"])); k != "" && fallbackKind == "" {
				fallbackKind = k
			}
		}
	}
	kindLabel = strings.TrimSpace(fallbackKind)
	if kindLabel == "" {
		kindLabel = strings.TrimSpace(fallbackCategory)
	}
	if kindLabel == "" {
		kindLabel = "fact"
	}
	_ = rawTags
	return title, body, kindLabel
}

func isSummaryLikeMemory(kind, category, tags, title string) bool {
	joined := strings.ToLower(strings.Join([]string{kind, category, tags, title}, " "))
	return strings.Contains(joined, "summary") ||
		strings.Contains(joined, "handoff") ||
		strings.Contains(joined, "session") ||
		strings.Contains(joined, "checkpoint")
}

func countRecommendedTools(v any) int {
	switch items := v.(type) {
	case []any:
		return len(items)
	case []map[string]any:
		return len(items)
	default:
		if items == nil {
			return 0
		}
		raw, err := json.Marshal(items)
		if err != nil {
			return 0
		}
		var arr []json.RawMessage
		if json.Unmarshal(raw, &arr) == nil {
			return len(arr)
		}
		return 0
	}
}

func (s *Server) buildLocalSessionBootstrap(ctx context.Context, activeGoal, lastObjective string) SessionBootstrapPayload {
	vs := s.activeVectorStore()
	var scratchGoal, scratchObjective, scratchHandoff string
	var l2Count, l2MaxRowID, ftsMaxRowID int64
	if vs != nil && vs.DB() != nil {
		db := vs.DB()
		if rows, qErr := db.QueryContext(ctx, `SELECT key, value FROM core_memory_scratchpad WHERE key IN ('goal', 'objective', 'handoff:latest', 'handoff')`); qErr == nil {
			var rawHandoffLatest, rawHandoff string
			for rows.Next() {
				var k, v string
				if rows.Scan(&k, &v) == nil {
					switch k {
					case "goal":
						scratchGoal = strings.TrimSpace(v)
					case "objective":
						scratchObjective = strings.TrimSpace(v)
					case "handoff:latest":
						rawHandoffLatest = v
					case "handoff":
						rawHandoff = v
					}
				}
			}
			_ = rows.Close()
			if strings.TrimSpace(rawHandoffLatest) != "" {
				scratchHandoff = extractHandoffSummary(rawHandoffLatest)
			} else if strings.TrimSpace(rawHandoff) != "" {
				scratchHandoff = extractHandoffSummary(rawHandoff)
			}
		}
		_ = db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(rowid), 0) FROM l2_vault`).Scan(&l2Count, &l2MaxRowID)
		_ = db.QueryRowContext(ctx, `SELECT COALESCE(MAX(rowid), 0) FROM l2_memory_fts_docsize`).Scan(&ftsMaxRowID)
	}

	var agentMemMod, agentMemSize int64
	if memSt, stErr := os.Stat(s.localAgentMemoryFilePath()); stErr == nil {
		agentMemMod = memSt.ModTime().UnixNano()
		agentMemSize = memSt.Size()
	}

	resolvedGoal := strings.TrimSpace(activeGoal)
	if resolvedGoal == "" && scratchGoal != "" {
		resolvedGoal = scratchGoal
	}
	resolvedObjective := strings.TrimSpace(lastObjective)
	if resolvedObjective == "" && scratchObjective != "" {
		resolvedObjective = scratchObjective
	}

	bootstrapCacheKey := fmt.Sprintf(
		"session:bootstrap:%s|%s|%s|%d:%d:%d|%d:%d",
		resolvedGoal,
		resolvedObjective,
		scratchHandoff,
		l2Count,
		l2MaxRowID,
		ftsMaxRowID,
		agentMemMod,
		agentMemSize,
	)
	if s.cacheService != nil {
		if cached, ok := s.cacheService.Get(bootstrapCacheKey); ok {
			if payload, okCast := cached.(SessionBootstrapPayload); okCast {
				return payload
			}
		}
	}

	searchQuery := strings.TrimSpace(strings.Join([]string{resolvedObjective, resolvedGoal}, " "))

	const maxBootstrapMemories = 6
	memories := make([]map[string]any, 0, maxBootstrapMemories)
	seen := make(map[string]bool, maxBootstrapMemories*2)
	summaryCount := 0
	observationCount := 0

	appendMemory := func(id, rawContent, kind, category, tags, source, explicitTitle string) {
		if len(memories) >= maxBootstrapMemories {
			return
		}
		id = strings.TrimSpace(id)
		if id != "" && seen[id] {
			return
		}
		title, body, kindLabel := unwrapStoredMemoryContent(rawContent, kind, category, tags)
		if explicitTitle != "" && title == "" {
			title = strings.TrimSpace(explicitTitle)
		}
		snippet := compactPromptSnippet(body, 220)
		if snippet == "" {
			return
		}
		if id != "" {
			seen[id] = true
		}
		if isSummaryLikeMemory(kindLabel, category, tags, title) {
			summaryCount++
		} else {
			observationCount++
		}
		entry := map[string]any{
			"id":      id,
			"kind":    kindLabel,
			"content": snippet,
			"source":  source,
		}
		if title != "" {
			entry["title"] = compactPromptSnippet(title, 96)
		}
		if strings.TrimSpace(tags) != "" {
			entry["tags"] = tags
		}
		memories = append(memories, entry)
	}

	if vs != nil && vs.DB() != nil {
		if searchQuery != "" {
			if fts, fErr := memorystore.NewFTSMemorySearch(vs.DB()); fErr == nil {
				if resp, sErr := fts.Search(ctx, searchQuery, false, maxBootstrapMemories, 0); sErr == nil {
					for _, hit := range resp.Results {
						rec := hit.Record
						appendMemory(rec.ID, rec.Content, rec.Kind, rec.Category, rec.Tags, "l2-fts", "")
					}
				}
			}
		}
		if len(memories) < maxBootstrapMemories {
			rows, qErr := vs.DB().QueryContext(ctx, `
				SELECT id, memory_kind, category, tags, content
				FROM l2_vault
				ORDER BY rowid DESC
				LIMIT ?
			`, maxBootstrapMemories*2)
			if qErr == nil {
				for rows.Next() && len(memories) < maxBootstrapMemories {
					var id, kind, category, tags, content string
					if err := rows.Scan(&id, &kind, &category, &tags, &content); err == nil {
						appendMemory(id, content, kind, category, tags, "l2-recent", "")
					}
				}
				_ = rows.Close()
			}
		}
	}

	if len(memories) < 4 && searchQuery != "" {
		if localItems, lErr := s.localMemoryQueryResults(searchQuery, 4); lErr == nil {
			for _, item := range localItems {
				meta, _ := item["metadata"].(map[string]any)
				appendMemory(
					stringValue(item["id"]),
					stringValue(item["content"]),
					stringValue(meta["memoryKind"]),
					stringValue(meta["source"]),
					"",
					"agent-memory",
					stringValue(item["title"]),
				)
			}
		}
	}

	if scratchHandoff != "" && summaryCount == 0 {
		summaryCount++
	}
	if scratchGoal != "" && len(memories) == 0 && observationCount == 0 {
		observationCount++
	}

	promptParts := make([]string, 0, 5+len(memories))
	promptParts = append(promptParts, "Memory bootstrap:")
	if resolvedGoal != "" {
		promptParts = append(promptParts, "Current goal: "+compactPromptSnippet(resolvedGoal, 320))
	}
	if resolvedObjective != "" {
		promptParts = append(promptParts, "Last objective: "+compactPromptSnippet(resolvedObjective, 240))
	}
	if scratchHandoff != "" {
		promptParts = append(promptParts, "Latest handoff: "+compactPromptSnippet(scratchHandoff, 320))
	}
	if len(memories) > 0 {
		promptParts = append(promptParts, "Relevant prior memories:")
		for _, m := range memories {
			label := stringValue(m["kind"])
			title := stringValue(m["title"])
			snippet := stringValue(m["content"])
			if title != "" && !strings.HasPrefix(strings.ToLower(snippet), strings.ToLower(title)) {
				promptParts = append(promptParts, "- ["+label+"] "+title+": "+snippet)
			} else {
				promptParts = append(promptParts, "- ["+label+"] "+snippet)
			}
		}
	} else if scratchGoal == "" && scratchHandoff == "" {
		promptParts = append(promptParts, "No relevant prior memory was found.")
	}

	payload := SessionBootstrapPayload{
		Goal:                   resolvedGoal,
		Objective:              resolvedObjective,
		Handoff:                compactPromptSnippet(scratchHandoff, 320),
		SummaryCount:           summaryCount,
		ObservationCount:       observationCount,
		ToolAdvertisementCount: 0,
		Memories:               memories,
		Prompt:                 strings.Join(promptParts, "\n"),
	}
	if s.cacheService != nil {
		s.cacheService.SetTTL(bootstrapCacheKey, payload, 30000)
	}
	return payload
}

func (s *Server) handleSessionContext(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}

	activeGoal := strings.TrimSpace(r.URL.Query().Get("activeGoal"))
	lastObjective := strings.TrimSpace(r.URL.Query().Get("lastObjective"))

	startup, err := s.cachedOrFreshStartupStatus(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}

	bootstrapPayload := map[string]any{}
	if activeGoal != "" {
		bootstrapPayload["activeGoal"] = activeGoal
	}
	if lastObjective != "" {
		bootstrapPayload["lastObjective"] = lastObjective
	}

	var bootstrap SessionBootstrapPayload
	bootstrapBase, err := s.callUpstreamJSON(r.Context(), "memory.getSessionBootstrap", bootstrapPayload, &bootstrap)
	if err != nil {
		bootstrap = s.cachedLocalSessionBootstrap(r.Context(), activeGoal, lastObjective)
		bootstrapBase = ""
	}

	// Prefer bootstrap response values over URL params for the tool query
	effectiveGoal := activeGoal
	effectiveObjective := lastObjective
	if strings.TrimSpace(bootstrap.Goal) != "" {
		effectiveGoal = strings.TrimSpace(bootstrap.Goal)
	}
	if strings.TrimSpace(bootstrap.Objective) != "" {
		effectiveObjective = strings.TrimSpace(bootstrap.Objective)
	}
	query := strings.TrimSpace(strings.Join([]string{effectiveObjective, effectiveGoal}, " "))
	toolSuggestions, err := s.buildToolSuggestionSnapshot(r, query)
	if err != nil {
		_, summary, fallbackErr := s.localMCPSummary(r.Context())
		if fallbackErr != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": err.Error(), "detail": fallbackErr.Error()})
			return
		}
		searchResults := fallbackSearchMCPTools(summary.InstalledHarnesses, query)
		adsBridgeMeta := map[string]any{
			"fallback":  "go-local-mcp",
			"procedure": "mcp.callTool",
			"toolName":  "list_all_tools",
			"reason":    err.Error(),
		}
		toolSuggestions = ToolSuggestionSnapshot{
			RecommendedTools: searchResults,
			RelatedTools: map[string]any{
				"toolName": "list_all_tools",
				"args": map[string]any{
					"query": query,
					"limit": 8,
				},
				"preview": map[string]any{
					"ok": true,
					"result": map[string]any{
						"content": []map[string]any{{"type": "text", "text": "list_all_tools"}},
					},
				},
			},
			Bridge: map[string]any{
				"recommendedTools": map[string]any{
					"fallback":  "go-local-mcp",
					"procedure": "mcp.searchTools",
					"reason":    err.Error(),
				},
				"relatedTools": adsBridgeMeta,
				"toolAds":      adsBridgeMeta,
			},
		}
	}

	if bootstrapBase == "" && bootstrap.ToolAdvertisementCount == 0 {
		bootstrap.ToolAdvertisementCount = countRecommendedTools(toolSuggestions.RecommendedTools)
	}
	responseGoal := activeGoal
	if responseGoal == "" && bootstrap.Goal != "" {
		responseGoal = bootstrap.Goal
	}
	responseObjective := lastObjective
	if responseObjective == "" && bootstrap.Objective != "" {
		responseObjective = bootstrap.Objective
	}
	bootstrapBridge := map[string]any{
		"upstreamBase": bootstrapBase,
		"procedure":    "memory.getSessionBootstrap",
	}
	if bootstrapBase == "" {
		bootstrapBridge["fallback"] = "go-native-l1-l2"
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": SessionContext{
			ActiveGoal:       responseGoal,
			LastObjective:    responseObjective,
			Startup:          startup,
			Bootstrap:        bootstrap,
			RecommendedTools: toolSuggestions.RecommendedTools,
			ToolAds:          toolSuggestions.RelatedTools,
			Bridge: map[string]any{
				"bootstrap":        bootstrapBridge,
				"recommendedTools": toolSuggestions.Bridge["recommendedTools"],
				"toolAds":          toolSuggestions.Bridge["relatedTools"],
			},
		},
	})
}

func (s *Server) callUpstreamJSON(ctx context.Context, procedure string, payload any, target any) (string, error) {
	// Latency bound (2026-12-07): with several dead sidecar candidates the
	// per-attempt 2s client timeout stacks (POST+GET per base) into 13.5s before
	// the local fallback fires — the "spinner forever" bug on /api/billing/status
	// and friends. Every caller of this helper is a fallback-capable read, so a
	// 4s budget for the whole upstream phase (then honest local fallback) is the
	// right trade: worst-case added latency 4s instead of 13.5s+.
	// Circuit breaker (2026-12-08): without this, every fallback-capable read
	// re-pays the multi-candidate dial probe (50-200ms typical, 4s worst case)
	// even when the upstream is known-dead — the warm-path latency the
	// session-context contract calls "circuit breaker" but never had. A failed
	// phase opens the breaker for upstreamBreakerCooldownMS; while open this
	// returns instantly and callers use their local fallback. Cooldown expiry
	// is the half-open probe: one attempt, re-opens on failure.
	if s.cacheService != nil {
		if _, open := s.cacheService.Get("upstream:breaker:open"); open {
			return "", fmt.Errorf("upstream breaker open (recent upstream failure); use local fallback")
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	result, err := interop.CallTRPCProcedure(ctx, s.cfg.MainLockPath(), procedure, payload)
	if err != nil {
		if s.cacheService != nil {
			s.cacheService.SetTTL("upstream:breaker:open", true, upstreamBreakerCooldownMS)
		}
		return "", err
	}
	if err := json.Unmarshal(result.Data, target); err != nil {
		if s.cacheService != nil {
			s.cacheService.SetTTL("upstream:breaker:open", true, upstreamBreakerCooldownMS)
		}
		return "", err
	}
	return result.BaseURL, nil
}
