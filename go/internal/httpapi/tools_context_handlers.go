package httpapi

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/memorystore"
)

type ToolContextPayload struct {
	ToolName         string           `json:"toolName"`
	Query            string           `json:"query"`
	MatchedPaths     []string         `json:"matchedPaths,omitempty"`
	Memories         []map[string]any `json:"memories,omitempty"`
	ObservationCount int              `json:"observationCount"`
	SummaryCount     int              `json:"summaryCount"`
	Prompt           string           `json:"prompt"`
}

type ToolsContext struct {
	ToolName         string             `json:"toolName"`
	ActiveGoal       string             `json:"activeGoal,omitempty"`
	LastObjective    string             `json:"lastObjective,omitempty"`
	Startup          StartupStatus      `json:"startup"`
	ToolContext      ToolContextPayload `json:"toolContext"`
	RecommendedTools any                `json:"recommendedTools"`
	RelatedTools     any                `json:"relatedTools"`
	Bridge           map[string]any     `json:"bridge"`
}

func (s *Server) normalizeRepoRelativePath(rawPath string) string {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return ""
	}
	if strings.TrimSpace(s.cfg.WorkspaceRoot) != "" && filepath.IsAbs(trimmed) {
		if rel, err := filepath.Rel(s.cfg.WorkspaceRoot, trimmed); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(trimmed)
}

func (s *Server) matchRepoGraphPathsForTool(toolName string, maxPaths int) []string {
	if s.repoGraph == nil || strings.TrimSpace(toolName) == "" || maxPaths <= 0 {
		return []string{}
	}
	candidates := []string{strings.TrimSpace(toolName)}
	collapsed := strings.NewReplacer("_", "", "-", "", ".", "", ":", "").Replace(strings.TrimSpace(toolName))
	if collapsed != "" && !strings.EqualFold(collapsed, candidates[0]) {
		candidates = append(candidates, collapsed)
	}
	// If namespaced (e.g. mcp__hypernexus__repograph_search), also probe leaf token
	if idx := strings.LastIndex(toolName, "__"); idx >= 0 && idx+2 < len(toolName) {
		leaf := strings.TrimSpace(toolName[idx+2:])
		if leaf != "" {
			candidates = append(candidates, leaf)
			leafCollapsed := strings.NewReplacer("_", "", "-", "").Replace(leaf)
			if leafCollapsed != "" && !strings.EqualFold(leafCollapsed, leaf) {
				candidates = append(candidates, leafCollapsed)
			}
		}
	}

	paths := make([]string, 0, maxPaths)
	seen := make(map[string]bool, maxPaths*2)
	for _, cand := range candidates {
		if len(paths) >= maxPaths {
			break
		}
		nodes := s.repoGraph.SearchSymbols(cand, maxPaths*2)
		for _, n := range nodes {
			if n == nil {
				continue
			}
			rel := s.normalizeRepoRelativePath(n.Path)
			if rel == "" || seen[rel] {
				continue
			}
			seen[rel] = true
			paths = append(paths, rel)
			if len(paths) >= maxPaths {
				break
			}
		}
	}
	return paths
}

func (s *Server) buildLocalToolContext(ctx context.Context, toolName, activeGoal, lastObjective string) ToolContextPayload {
	vs := s.activeVectorStore()
	resolvedGoal := strings.TrimSpace(activeGoal)
	if resolvedGoal == "" && vs != nil {
		if g, err := vs.GetScratchpadValue(ctx, "goal"); err == nil {
			resolvedGoal = strings.TrimSpace(g)
		}
	}

	query := strings.TrimSpace(strings.Join([]string{toolName, lastObjective, resolvedGoal}, " "))
	if query == "" {
		query = toolName
	}

	matchedPaths := s.matchRepoGraphPathsForTool(toolName, 6)

	const maxToolMemories = 5
	memories := make([]map[string]any, 0, maxToolMemories)
	seen := make(map[string]bool, maxToolMemories*2)
	summaryCount := 0
	observationCount := 0

	appendMem := func(id, rawContent, kind, category, tags, source, explicitTitle string) {
		if len(memories) >= maxToolMemories {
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
		snippet := compactPromptSnippet(body, 200)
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
		memories = append(memories, entry)
	}

	if vs != nil && vs.DB() != nil {
		if fts, fErr := memorystore.NewFTSMemorySearch(vs.DB()); fErr == nil {
			// Probe exact toolName first so high-precision tool lessons rank ahead of broad goal terms.
			for _, ftsQuery := range []string{toolName, query} {
				if strings.TrimSpace(ftsQuery) == "" || len(memories) >= maxToolMemories {
					continue
				}
				if resp, sErr := fts.Search(ctx, ftsQuery, false, maxToolMemories, 0); sErr == nil {
					for _, hit := range resp.Results {
						rec := hit.Record
						appendMem(rec.ID, rec.Content, rec.Kind, rec.Category, rec.Tags, "l2-fts", "")
					}
				}
			}
		}
	}

	if len(memories) < 3 {
		if localItems, lErr := s.localMemoryQueryResults(toolName, 3); lErr == nil {
			for _, item := range localItems {
				meta, _ := item["metadata"].(map[string]any)
				appendMem(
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

	promptParts := make([]string, 0, 4+len(memories))
	promptParts = append(promptParts, "JIT tool context for "+toolName+":")
	if len(matchedPaths) > 0 {
		promptParts = append(promptParts, "Matched paths: "+strings.Join(matchedPaths, ", "))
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
	} else {
		promptParts = append(promptParts, "No relevant prior memory was found.")
	}

	return ToolContextPayload{
		ToolName:         toolName,
		Query:            query,
		MatchedPaths:     matchedPaths,
		Memories:         memories,
		ObservationCount: observationCount,
		SummaryCount:     summaryCount,
		Prompt:           strings.Join(promptParts, "\n"),
	}
}

func (s *Server) handleToolsContext(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}

	toolName := strings.TrimSpace(r.URL.Query().Get("toolName"))
	if toolName == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "missing toolName query parameter"})
		return
	}

	activeGoal := strings.TrimSpace(r.URL.Query().Get("activeGoal"))
	lastObjective := strings.TrimSpace(r.URL.Query().Get("lastObjective"))

	startup, err := s.cachedOrFreshStartupStatus(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}

	toolContextPayload := map[string]any{"toolName": toolName}
	if activeGoal != "" {
		toolContextPayload["activeGoal"] = activeGoal
	}
	if lastObjective != "" {
		toolContextPayload["lastObjective"] = lastObjective
	}

	var toolContext ToolContextPayload
	toolContextBase, err := s.callUpstreamJSON(r.Context(), "memory.getToolContext", toolContextPayload, &toolContext)
	if err != nil {
		toolContext = s.buildLocalToolContext(r.Context(), toolName, activeGoal, lastObjective)
		toolContextBase = ""
	}

	toolAdsQuery := strings.TrimSpace(toolContext.Query)
	if toolAdsQuery == "" {
		toolAdsQuery = strings.TrimSpace(strings.Join([]string{toolName, lastObjective, activeGoal}, " "))
	}

	toolSuggestions, err := s.buildToolSuggestionSnapshot(r, toolAdsQuery)
	if err != nil {
		_, summary, fallbackErr := s.localMCPSummary(r.Context())
		if fallbackErr != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": err.Error(), "detail": fallbackErr.Error()})
			return
		}
		searchResults := fallbackSearchMCPTools(summary.InstalledHarnesses, toolAdsQuery)
		related := map[string]any{
			"toolName": "list_all_tools",
			"args": map[string]any{
				"query": toolAdsQuery,
				"limit": 8,
			},
			"preview": map[string]any{
				"ok": true,
				"result": map[string]any{
					"content": []map[string]any{
						{
							"type": "text",
							"text": "list_all_tools",
						},
					},
				},
			},
		}
		toolSuggestions = ToolSuggestionSnapshot{
			RecommendedTools: searchResults,
			RelatedTools:     related,
			Bridge: map[string]any{
				"recommendedTools": map[string]any{
					"fallback":  "go-local-mcp",
					"procedure": "mcp.searchTools",
					"reason":    err.Error(),
				},
				"relatedTools": map[string]any{
					"fallback":  "go-local-mcp",
					"procedure": "mcp.callTool",
					"toolName":  "list_all_tools",
					"reason":    err.Error(),
				},
			},
		}
	}

	toolContextBridge := map[string]any{
		"upstreamBase": toolContextBase,
		"procedure":    "memory.getToolContext",
	}
	if toolContextBase == "" {
		toolContextBridge["fallback"] = "go-native-l1-l2-repograph"
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": ToolsContext{
			ToolName:         toolName,
			ActiveGoal:       activeGoal,
			LastObjective:    lastObjective,
			Startup:          startup,
			ToolContext:      toolContext,
			RecommendedTools: toolSuggestions.RecommendedTools,
			RelatedTools:     toolSuggestions.RelatedTools,
			Bridge: map[string]any{
				"toolContext":      toolContextBridge,
				"recommendedTools": toolSuggestions.Bridge["recommendedTools"],
				"relatedTools":     toolSuggestions.Bridge["relatedTools"],
			},
		},
	})
}
