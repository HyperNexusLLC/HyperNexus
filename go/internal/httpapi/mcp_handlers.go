package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/cache"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/mcp"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/tools"
	roottools "gitlab.com/HyperNexusLLC/HyperNexus/tools"
)

func (s *Server) handleMCPStatus(w http.ResponseWriter, r *http.Request) {
	// Cache MCP status for 30s to reduce upstream calls; cache misses
	// during the upstream-down cooldown skip the dead TS-core probe.
	if val, ok := s.cacheService.Get("mcp:status"); ok {
		writeJSON(w, http.StatusOK, val)
		return
	}
	// Singleflight the build: at a cache expiry under harness polling,
	// dozens of concurrent misses each ran the heavy local summary and
	// the failures/tail latency landed in this route's error count.
	s.mcpStatusBuildMu.Lock()
	defer s.mcpStatusBuildMu.Unlock()
	if val, ok := s.cacheService.Get("mcp:status"); ok {
		writeJSON(w, http.StatusOK, val)
		return
	}
	val, err := s.buildMCPStatus(r.Context())
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": err.Error()})
		return
	}
	s.cacheService.SetTTL("mcp:status", val, 30000)
	writeJSON(w, http.StatusOK, val)
}

func (s *Server) buildMCPStatus(ctx context.Context) (map[string]any, error) {
	if time.Now().UnixNano() >= s.mcpStatusUpstreamDownUntil.Load() {
		var result any
		upstreamBase, err := s.callUpstreamJSON(ctx, "mcp.getStatus", nil, &result)
		if err == nil {
			s.mcpStatusUpstreamDownUntil.Store(0)
			return map[string]any{
				"success": true,
				"data":    result,
				"bridge": map[string]any{
					"upstreamBase": upstreamBase,
					"procedure":    "mcp.getStatus",
				},
			}, nil
		}
		s.mcpStatusUpstreamDownUntil.Store(time.Now().Add(60 * time.Second).UnixNano())
	}
	_, summary, localErr := s.localMCPSummary(ctx)
	if localErr != nil {
		return nil, localErr
	}
	// Count live Aggregator connections (alwaysOn stdio servers)
	aggCount := 0
	if s.mcpAggregator != nil {
		aggCount = s.mcpAggregator.ConnectedCount()
	}
	// Use live tool count matching /api/mcp/tools (built-in registry + native tools + inventory)
	toolCount := 0
	seen := make(map[string]bool)
	registry := getSharedRootRegistry()
	if registry != nil {
		for _, t := range registry.Tools {
			if !seen[t.Name] {
				seen[t.Name] = true
				toolCount++
			}
		}
	}
	if s.toolsRegistry != nil {
		for _, name := range s.toolsRegistry.List() {
			if !seen[name] {
				seen[name] = true
				toolCount++
			}
		}
	}
	if view, invErr := s.localMCPInventoryView(); invErr == nil && view != nil && view.Inventory != nil {
		for _, t := range view.Inventory.Tools {
			if t.Name != "" && !seen[t.Name] {
				seen[t.Name] = true
				toolCount++
			}
		}
	}
	return map[string]any{
		"success": true,
		"data": map[string]any{
			"initialized":              true,
			"connected":                summary.SourceBackedHarnessCount > 0 || aggCount > 0 || toolCount > 0,
			"toolCount":                toolCount,
			"serverCount":              summary.InstalledHarnessCount,
			"connectedCount":           summary.SourceBackedHarnessCount + aggCount,
			"sourceBackedHarnessCount": summary.SourceBackedHarnessCount,
			"aggregatorConnectedCount": aggCount,
			"source":                   "inventory-aware-local-summary",
			"lazySessionMode":          false,
			"singleActiveServerMode":   false,
		},
		"bridge": map[string]any{
			"fallback":  "go-local-mcp",
			"procedure": "mcp.getStatus",
			"reason":    "upstream unavailable; using local MCP harness summary",
		},
	}, nil
}

// autoStartAlwaysOnMCPServers connects only servers marked alwaysOn:true in mcp_servers.json.
// Runs in a goroutine so it never blocks server startup. Each server gets a 15s connect timeout.
func (s *Server) autoStartAlwaysOnMCPServers(mainConfigDir string) {
	type mcpServerEntry struct {
		Command  string            `json:"command"`
		Args     []string          `json:"args"`
		Env      map[string]string `json:"env"`
		Disabled bool              `json:"disabled"`
		AlwaysOn bool              `json:"alwaysOn"`
	}
	// Check multiple config paths: MainConfigDir, workspace root config, and workspace go/config
	candidates := []string{
		filepath.Join(mainConfigDir, "mcp_servers.json"),
		filepath.Join(s.cfg.WorkspaceRoot, "config", "mcp_servers.json"),
		filepath.Join(s.cfg.WorkspaceRoot, "go", "config", "mcp_servers.json"),
	}
	var cfgPath string
	var raw []byte
	for _, p := range candidates {
		if data, err := os.ReadFile(p); err == nil {
			cfgPath = p
			raw = data
			break
		}
	}
	if raw == nil {
		fmt.Printf("[MCP AutoStart] No mcp_servers.json found in any of: %v\n", candidates)
		return
	}
	var servers map[string]mcpServerEntry
	if err := json.Unmarshal(raw, &servers); err != nil {
		fmt.Printf("[MCP AutoStart] Failed to parse %s: %v\n", cfgPath, err)
		return
	}
	connected := 0
	for name, srv := range servers {
		if srv.Disabled || !srv.AlwaysOn || srv.Command == "" {
			continue
		}
		if err := s.mcpAggregator.AddServer(name, srv.Command, srv.Args, srv.Env); err != nil {
			fmt.Printf("[MCP AutoStart] Failed to connect %s: %v\n", name, err)
		} else {
			fmt.Printf("[MCP AutoStart] Connected %s (%s)\n", name, srv.Command)
			connected++
		}
	}
	fmt.Printf("[MCP AutoStart] %d alwaysOn servers connected from %s\n", connected, cfgPath)
}

// handleMCPConnectAll connects all enabled MCP servers (not just alwaysOn).
// POST /api/mcp/servers/connect-all — returns per-server connection results.
func (s *Server) handleMCPConnectAll(w http.ResponseWriter, r *http.Request) {
	type mcpServerEntry struct {
		Command  string            `json:"command"`
		Args     []string          `json:"args"`
		Env      map[string]string `json:"env"`
		Disabled bool              `json:"disabled"`
	}
	candidates := []string{
		filepath.Join(s.cfg.MainConfigDir, "mcp_servers.json"),
		filepath.Join(s.cfg.WorkspaceRoot, "config", "mcp_servers.json"),
		filepath.Join(s.cfg.WorkspaceRoot, "go", "config", "mcp_servers.json"),
	}
	var raw []byte
	for _, p := range candidates {
		if data, err := os.ReadFile(p); err == nil {
			raw = data
			break
		}
	}
	if raw == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": "mcp_servers.json not found"})
		return
	}
	var servers map[string]mcpServerEntry
	if err := json.Unmarshal(raw, &servers); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	results := []map[string]any{}
	connected := 0
	for name, srv := range servers {
		if srv.Disabled || srv.Command == "" {
			results = append(results, map[string]any{"name": name, "status": "skipped", "reason": "disabled or no command"})
			continue
		}
		if err := s.mcpAggregator.AddServer(name, srv.Command, srv.Args, srv.Env); err != nil {
			results = append(results, map[string]any{"name": name, "status": "failed", "error": err.Error()})
		} else {
			results = append(results, map[string]any{"name": name, "status": "connected"})
			connected++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success":   true,
		"connected": connected,
		"total":     len(servers),
		"results":   results,
	})
}

func (s *Server) handleMCPTools(w http.ResponseWriter, r *http.Request) {
	var result any
	upstreamBase, err := s.callUpstreamJSON(r.Context(), "mcp.listTools", nil, &result)
	if err == nil {
		var toolsList []map[string]any
		if bytes, errMar := json.Marshal(result); errMar == nil {
			_ = json.Unmarshal(bytes, &toolsList)
		}
		toolsList = s.mergeAccessoryTools(toolsList)
		if len(toolsList) > 0 {
			toolsList = s.injectAlwaysOnStatus(toolsList)
			result = toolsList
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"data":    result,
			"bridge": map[string]any{
				"upstreamBase": upstreamBase,
				"procedure":    "mcp.listTools",
			},
		})
		return
	}

	view, invErr := s.localMCPInventoryView()
	if invErr == nil && view != nil && len(view.Inventory.Tools) > 0 {
		bridge := map[string]any{
			"fallback":  "go-local-mcp",
			"procedure": "mcp.listTools",
			"reason":    "upstream unavailable; using local MCP inventory cache",
		}
		for key, value := range inventoryBridgeMeta(view) {
			bridge[key] = value
		}
		mergedTools := s.mergeAccessoryTools(fallbackMCPInventoryTools(view))
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"data":    s.injectAlwaysOnStatus(mergedTools),
			"bridge":  bridge,
		})
		return
	}

	_, summary, localErr := s.localMCPSummary(r.Context())
	if localErr != nil {
		if invErr != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": localErr.Error()})
			return
		}
		bridge := map[string]any{
			"fallback":  "go-local-mcp",
			"procedure": "mcp.listTools",
			"reason":    "upstream unavailable; local MCP inventory cache is empty",
		}
		for key, value := range inventoryBridgeMeta(view) {
			bridge[key] = value
		}
		mergedTools := s.mergeAccessoryTools([]map[string]any{})
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"data":    s.injectAlwaysOnStatus(mergedTools),
			"bridge":  bridge,
		})
		return
	}

	mergedTools := s.mergeAccessoryTools(fallbackMCPTools(summary.InstalledHarnesses))
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    s.injectAlwaysOnStatus(mergedTools),
		"bridge": map[string]any{
			"fallback":  "go-local-mcp",
			"procedure": "mcp.listTools",
			"reason":    "upstream unavailable; using local MCP tool inventory",
		},
	})
}

func (s *Server) handleMCPSearchTools(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	payload := map[string]any{"query": query}
	if profile := strings.TrimSpace(r.URL.Query().Get("profile")); profile != "" {
		payload["profile"] = profile
	}
	// Merge-on-read: always gather local results and merge with upstream (if available).
	// Upstream can return success-with-empty; local fallback must still contribute.
	var upstreamResults []map[string]any
	upstreamBase, upstreamErr := s.callUpstreamJSON(r.Context(), "mcp.searchTools", payload, &upstreamResults)
	if upstreamErr == nil {
		upstreamResults = toSlice(upstreamResults)
	}

	// Always collect local inventory + accessory tool results
	var localResults []map[string]any
	view, invErr := s.localMCPInventoryView()
	if invErr == nil && view != nil && len(view.Inventory.Tools) > 0 {
		localResults = fallbackSearchMCPInventoryTools(query, view, 20)
	}
	// Also search built-in accessory tools (bash, read, write, search, etc.)
	accessoryResults := s.searchAccessoryTools(query, 20)
	localResults = append(localResults, accessoryResults...)

	// Merge upstream + local, dedupe by name/id
	merged := mergeToolResults(upstreamResults, localResults, 20)

	bridge := map[string]any{
		"procedure": "mcp.searchTools",
	}
	if upstreamErr == nil && len(upstreamResults) > 0 {
		bridge["upstreamBase"] = upstreamBase
		bridge["upstreamCount"] = len(upstreamResults)
	}
	if len(upstreamResults) == 0 {
		bridge["fallback"] = "go-local-mcp"
		if invErr == nil && view != nil && len(view.Inventory.Tools) > 0 {
			bridge["reason"] = "upstream unavailable; using local MCP inventory cache"
		} else {
			bridge["reason"] = "upstream unavailable; searching built-in accessory tools"
		}
	}
	if invErr == nil && view != nil {
		for key, value := range inventoryBridgeMeta(view) {
			bridge[key] = value
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    merged,
		"bridge":  bridge,
	})
}

// mergeToolResults combines upstream and local tool results, dedupes by name (or id), caps at limit.
func mergeToolResults(upstream, local []map[string]any, limit int) []map[string]any {
	seen := map[string]struct{}{}
	merged := make([]map[string]any, 0, len(upstream)+len(local))
	for _, item := range append(append([]map[string]any{}, upstream...), local...) {
		name := stringValue(item["name"])
		if name == "" {
			name = stringValue(item["id"])
		}
		if name != "" {
			if _, dup := seen[name]; dup {
				continue
			}
			seen[name] = struct{}{}
		}
		merged = append(merged, item)
	}
	// Rank the merged set by score so a high-scoring local hit is not
	// buried below upstream/catalog order (stable: score ties keep the
	// upstream-first order).
	scoreOf := func(item map[string]any) float64 {
		switch v := item["score"].(type) {
		case float64:
			return v
		case int:
			return float64(v)
		case int64:
			return float64(v)
		}
		return 0
	}
	sort.SliceStable(merged, func(i, j int) bool { return scoreOf(merged[i]) > scoreOf(merged[j]) })
	if limit > 0 && len(merged) > limit {
		merged = merged[:limit]
	}
	return merged
}

func (s *Server) handleMCPRuntimeServers(w http.ResponseWriter, r *http.Request) {
	var result any
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	upstreamBase, err := s.callUpstreamJSON(ctx, "mcp.listServers", nil, &result)
	if err == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"data":    result,
			"bridge": map[string]any{
				"upstreamBase": upstreamBase,
				"procedure":    "mcp.listServers",
			},
		})
		return
	}

	view, invErr := s.localMCPInventoryView()
	_, summary, localErr := s.localMCPSummary(r.Context())
	if localErr != nil {
		if invErr != nil || view == nil || (view.PersistedOverlayServerCount == 0 && view.RuntimeOverlayServerCount == 0) {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": localErr.Error()})
			return
		}
		bridge := map[string]any{
			"fallback":  "go-local-mcp",
			"procedure": "mcp.listServers",
			"reason":    "upstream unavailable; using local MCP runtime overlay cache",
		}
		for key, value := range inventoryBridgeMeta(view) {
			bridge[key] = value
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"data":    fallbackRuntimeServerListWithPrimaryProvenance(nil, view),
			"bridge":  bridge,
		})
		return
	}
	baseServers := fallbackRuntimeServerListWithPrimaryProvenance(summary.InstalledHarnesses, view)
	bridge := map[string]any{
		"fallback":  "go-local-mcp",
		"procedure": "mcp.listServers",
		"reason":    "upstream unavailable; using local MCP runtime server summary",
	}
	for key, value := range inventoryBridgeMeta(view) {
		bridge[key] = value
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    baseServers,
		"bridge":  bridge,
	})
}

func (s *Server) handleMCPPredictTools(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}

	var payload struct {
		ChatHistory string `json:"chatHistory"`
		ActiveGoal  string `json:"activeGoal"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
		return
	}

	// Try native Go prediction first
	predicted, err := s.mcpPredictor.PredictAndPreload(r.Context(), payload.ChatHistory, payload.ActiveGoal)
	if err == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"data": map[string]any{
				"predictedTools": predicted,
				"reasoning":      "Predicted via Go native predictor",
			},
			"bridge": map[string]any{
				"source": "go-native-prediction",
			},
		})
		return
	}

	// Fallback to upstream
	var result any
	upstreamBase, err := s.callUpstreamJSON(r.Context(), "mcp.predictTools", payload, &result)
	if err == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"data":    result,
			"bridge": map[string]any{
				"upstreamBase": upstreamBase,
				"procedure":    "mcp.predictTools",
			},
		})
		return
	}

	// Local keyword fallback: search catalog.db so prediction always returns
	// something useful even when LLM and upstream are both unavailable.
	localResults, localErr := s.localDBToolSearch(payload.ChatHistory+" "+payload.ActiveGoal, 8)
	if localErr == nil && len(localResults) > 0 {
		names := make([]string, 0, len(localResults))
		for _, lr := range localResults {
			names = append(names, stringValue(lr["name"]))
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"data": map[string]any{
				"predictedTools": names,
				"reasoning":      "Keyword fallback from catalog.db",
			},
			"bridge": map[string]any{
				"source": "go-local-keyword-fallback",
			},
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"predictedTools": []string{},
			"reasoning":      "No matching tools found in catalog",
		},
		"bridge": map[string]any{
			"source": "go-local-empty-fallback",
		},
	})
}

func (s *Server) handleMCPSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}

	homeDir, _ := os.UserHomeDir()
	cwd, _ := os.Getwd()
	appData := os.Getenv("APPDATA")

	targets := mcp.ResolveClientTargets(homeDir, appData, cwd)

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"targets": targets,
		},
	})
}

// handleMCPServersList returns a combined view of runtime + configured servers.
func (s *Server) handleMCPServersList(w http.ResponseWriter, r *http.Request) {
	// Cache MCP server list for 10s to reduce upstream calls
	val, err := cache.Cached(s.cacheService, "mcp:servers", func() (interface{}, error) {
		return s.buildMCPServersList(r.Context())
	}, 30000)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, val)
}

func (s *Server) buildMCPServersList(ctx context.Context) (map[string]any, error) {
	var result any
	upstreamCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	upstreamBase, err := s.callUpstreamJSON(upstreamCtx, "mcp.listServers", nil, &result)
	if err == nil {
		return map[string]any{
			"success": true,
			"data":    result,
			"bridge": map[string]any{
				"upstreamBase": upstreamBase,
				"procedure":    "mcp.listServers",
			},
		}, nil
	}

	view, _ := s.localMCPInventoryView()
	_, cliSummary, _ := s.localMCPSummary(ctx)

	type serverEntry struct {
		Name      string `json:"name"`
		Status    string `json:"status"`
		ToolCount int    `json:"toolCount"`
		Kind      string `json:"kind,omitempty"`
	}

	var servers []serverEntry
	seen := make(map[string]bool)

	if view != nil {
		for name, srv := range view.PersistedOverlayRecords {
			if seen[name] {
				continue
			}
			seen[name] = true
			status := "configured"
			if srv.RuntimeConnected {
				status = "connected"
			}
			servers = append(servers, serverEntry{
				Name:      srv.Name,
				Status:    status,
				ToolCount: srv.ToolCount,
			})
		}
		for name, srv := range view.LiveOverlayRecords {
			if seen[name] {
				continue
			}
			seen[name] = true
			status := "configured"
			if srv.RuntimeConnected {
				status = "connected"
			}
			servers = append(servers, serverEntry{
				Name:      srv.Name,
				Status:    status,
				ToolCount: srv.ToolCount,
			})
		}
	}

	for _, h := range cliSummary.InstalledHarnesses {
		if seen[h.ID] {
			continue
		}
		seen[h.ID] = true
		servers = append(servers, serverEntry{
			Name:   h.ID,
			Status: "installed",
			Kind:   "harness",
		})
	}

	return map[string]any{
		"success": true,
		"data":    servers,
		"bridge": map[string]any{
			"fallback":  "go-local-mcp",
			"procedure": "mcp.listServers",
			"reason":    "upstream unavailable; using local MCP inventory",
		},
	}, nil
}

// handleMCPPredictConversational is the primary kernel endpoint called by the
// TypeScript ConversationalToolInjector before falling back to cloud LLMs.
//
// Request:  POST /api/mcp/tools/predict-conversational
//
//	{ "prompt": "...", "systemPrompt": "..." }
//
// Response: { "success": true, "data": { "tools": ["tool_name_1", ...] } }
func (s *Server) handleMCPPredictConversational(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}

	var payload struct {
		Prompt       string `json:"prompt"`
		SystemPrompt string `json:"systemPrompt"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
		return
	}

	if strings.TrimSpace(payload.Prompt) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "prompt is required"})
		return
	}

	tools, err := s.conversationalPredictor.PredictFromPrompt(r.Context(), payload.SystemPrompt, payload.Prompt)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"success": false,
			"error":   err.Error(),
			"bridge":  map[string]any{"source": "go-native-ollama", "reason": "prediction failed"},
		})
		return
	}

	if tools == nil {
		tools = []string{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"tools": tools,
		},
		"bridge": map[string]any{
			"source": "go-native-ollama",
		},
	})
}

// handleMCPConversationAppend receives an explicit conversation turn pushed by
// the TypeScript tRPC bridge or dashboard. This allows the Go-native predictor
// to build its own window independently for preemptive advertisement.
//
// Request:  POST /api/mcp/conversation/append
//
//	{ "role": "user"|"assistant"|"tool", "text": "..." }
//
// Response: { "success": true }
func (s *Server) handleMCPConversationAppend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}

	var payload struct {
		Role string `json:"role"`
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
		return
	}

	role := strings.ToLower(strings.TrimSpace(payload.Role))
	if role != "user" && role != "assistant" && role != "tool" {
		role = "user"
	}
	text := strings.TrimSpace(payload.Text)
	if text == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "text is required"})
		return
	}

	s.conversationalPredictor.AppendTurn(role, text)
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

// handleMCPConversationWindow returns a debug snapshot of the current
// conversational predictor sliding window.
//
// Request:  GET /api/mcp/conversation/window
//
// Response: { "success": true, "data": { "turns": [...], "tokenCount": N } }
func (s *Server) handleMCPConversationWindow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}

	turns := s.conversationalPredictor.WindowSnapshot()
	tokenCount := s.conversationalPredictor.WindowTokenCount()

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"turns":      turns,
			"tokenCount": tokenCount,
		},
	})
}

// handleToolSuggestions returns preemptive tool suggestions based on
// conversation topics fed via the message endpoint. Backed by the
// PreemptiveAdvertiser which ranks catalog tools against extracted topics.
func (s *Server) handleToolSuggestions(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{
				"success": false,
				"error":   fmt.Sprintf("tool suggestions panic: %v", rec),
			})
		}
	}()
	if s.preemptiveAdvertiser == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "preemptive advertiser not initialized"})
		return
	}
	feed := func(role, content string) {
		content = strings.TrimSpace(content)
		if content == "" {
			return
		}
		if role != "user" && role != "assistant" {
			role = "user"
		}
		s.preemptiveAdvertiser.OnMessage(mcp.ConversationMessage{
			Role:      role,
			Content:   content,
			Timestamp: time.Now(),
		})
	}

	if r.Method == http.MethodPost {
		// Feed conversation content to the advertiser. Accept every documented
		// body shape: flat {"role","content"}, plugin shorthand {"query"},
		// batch {"messages":[...]}, and bare {"content"}.
		var raw map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
			return
		}
		if msgsRaw, ok := raw["messages"]; ok {
			var msgs []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			}
			if err := json.Unmarshal(msgsRaw, &msgs); err == nil {
				for _, m := range msgs {
					feed(m.Role, m.Content)
				}
			}
		}
		var flat struct {
			Role    string `json:"role"`
			Content string `json:"content"`
			Query   string `json:"query"`
		}
		if b, err := json.Marshal(raw); err == nil {
			_ = json.Unmarshal(b, &flat)
		}
		feed(flat.Role, flat.Content)
		if q := strings.TrimSpace(flat.Query); q != "" {
			feed("user", q)
		}
		writeJSON(w, http.StatusOK, map[string]any{"success": true})
		return
	}

	// GET — return current suggestions. The advertiser ranks the builtin set
	// against conversation topics; the query param seeds a catalog.db /
	// hypernexus.db keyword search so suggestions draw from the full library.
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	if query != "" {
		feed("user", query)
	}
	ads := s.preemptiveAdvertiser.GetAdvertisements(r.Context())
	if ads == nil {
		ads = []mcp.ToolAdvertisement{}
	}

	seen := map[string]bool{}
	for _, ad := range ads {
		seen[ad.ToolName] = true
	}
	source := "preemptive-advertiser"
	if query != "" {
		// localDBToolSearch does whole-phrase substring matching, so natural
		// language queries miss. Search per significant token and merge.
		stop := map[string]bool{"and": true, "the": true, "for": true, "with": true,
			"that": true, "this": true, "from": true, "into": true, "your": true,
			"you": true, "are": true, "was": true, "were": true, "can": true,
			"our": true, "all": true, "any": true, "not": true, "use": true,
			"using": true, "used": true, "need": true, "want": true, "how": true,
			"what": true, "when": true, "where": true, "which": true, "who": true,
			"will": true, "would": true, "should": true, "could": true, "about": true,
			"have": true, "has": true, "had": true, "been": true}
		var tokens []string
		for _, t := range strings.Fields(strings.ToLower(query)) {
			t = strings.Trim(t, ".,!?;:()[]{}\"'")
			if len(t) > 2 && !stop[t] {
				tokens = append(tokens, t)
			}
		}
		if len(tokens) == 0 {
			tokens = []string{query}
		}
		added := 0
		for _, tok := range tokens {
			if len(ads) >= 8 {
				break
			}
			hits, err := s.localDBToolSearch(tok, 5)
			if err != nil {
				continue
			}
			for _, h := range hits {
				name := stringValue(h["name"])
				if name == "" || seen[name] {
					continue
				}
				seen[name] = true
				desc := stringValue(h["description"])
				if len(desc) > 120 {
					desc = desc[:117] + "..."
				}
				ads = append(ads, mcp.ToolAdvertisement{
					ToolName:    name,
					Reason:      "catalog keyword match: " + tok,
					Score:       1,
					Category:    stringValue(h["kind"]),
					Description: desc,
				})
				added++
				if len(ads) >= 8 {
					break
				}
			}
		}
		if added > 0 {
			source = "preemptive-advertiser+catalog"
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    ads,
		"bridge": map[string]any{
			"source": source,
		},
	})
}

type AlwaysOnConfig struct {
	Tools map[string]bool `json:"tools"`
}

type NativeConfig struct {
	Tools map[string]bool `json:"tools"`
}

type boolMapFileCacheEntry struct {
	size  int64
	mtime int64
	tools map[string]bool
}

var (
	toolConfigFileCacheMu sync.RWMutex
	toolConfigFileCache   = map[string]boolMapFileCacheEntry{}

	sharedRootRegistryOnce sync.Once
	sharedRootRegistryVal  *roottools.Registry
)

func getSharedRootRegistry() *roottools.Registry {
	sharedRootRegistryOnce.Do(func() {
		sharedRootRegistryVal = roottools.NewRegistry()
	})
	return sharedRootRegistryVal
}

func cloneBoolMap(src map[string]bool) map[string]bool {
	out := make(map[string]bool, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func loadCachedBoolMapConfig(path string) map[string]bool {
	st, err := os.Stat(path)
	if err != nil {
		return map[string]bool{}
	}
	mtime := st.ModTime().UnixNano()
	size := st.Size()

	toolConfigFileCacheMu.RLock()
	if hit, ok := toolConfigFileCache[path]; ok && hit.size == size && hit.mtime == mtime {
		cloned := cloneBoolMap(hit.tools)
		toolConfigFileCacheMu.RUnlock()
		return cloned
	}
	toolConfigFileCacheMu.RUnlock()

	data, err := os.ReadFile(path)
	if err != nil {
		return map[string]bool{}
	}
	var config struct {
		Tools map[string]bool `json:"tools"`
	}
	if err := json.Unmarshal(data, &config); err != nil || config.Tools == nil {
		return map[string]bool{}
	}

	toolConfigFileCacheMu.Lock()
	toolConfigFileCache[path] = boolMapFileCacheEntry{
		size:  size,
		mtime: mtime,
		tools: cloneBoolMap(config.Tools),
	}
	toolConfigFileCacheMu.Unlock()
	return config.Tools
}

func (s *Server) loadAlwaysOnTools() map[string]bool {
	return loadCachedBoolMapConfig(filepath.Join(s.cfg.WorkspaceRoot, "data", "always-on-tools.json"))
}

func (s *Server) saveAlwaysOnTools(tools map[string]bool) error {
	path := filepath.Join(s.cfg.WorkspaceRoot, "data", "always-on-tools.json")
	config := AlwaysOnConfig{Tools: tools}
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return err
	}
	toolConfigFileCacheMu.Lock()
	delete(toolConfigFileCache, path)
	toolConfigFileCacheMu.Unlock()
	return nil
}

func (s *Server) loadNativeConfig() map[string]bool {
	return loadCachedBoolMapConfig(filepath.Join(s.cfg.WorkspaceRoot, "data", "native-tools.json"))
}

func (s *Server) saveNativeConfig(tools map[string]bool) error {
	path := filepath.Join(s.cfg.WorkspaceRoot, "data", "native-tools.json")
	config := NativeConfig{Tools: tools}
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return err
	}
	toolConfigFileCacheMu.Lock()
	delete(toolConfigFileCache, path)
	toolConfigFileCacheMu.Unlock()
	return nil
}

func (s *Server) injectAlwaysOnStatus(tools []map[string]any) []map[string]any {
	alwaysOnMap := s.loadAlwaysOnTools()
	nativeMap := s.loadNativeConfig()

	// List of high-value tools and tools native to other harnesses that must always be always-on by default
	parityTools := map[string]bool{
		// ── High-Value Chat Automation / Process / Control Plane Tools ──
		"list_processes":            true,
		"kill_process":              true,
		"set_chat_input":            true,
		"submit_chat_input":         true,
		"click_chat_button":         true,
		"advance_chat":              true,
		"mcp_list_servers":          true,
		"mcp_list_tools":            true,
		"mcp_call_tool":             true,
		"mcp_status":                true,
		"mcp_server_test":           true,
		"system_status":             true,
		"billing_status":            true,
		"list_accessory_tools":      true,
		"repograph_search":          true,
		"repograph_find_references": true,
		"repograph_definitions":     true,
		"repograph_stats":           true,
		"memory_fts_search":         true,
		"session_bus":               true,
		"harness_doctor":            true,
		"session_context":           true,
		"tool_context":              true,
		"memory_maintenance":        true,
		"observability_summary":     true,
		"imported_sessions":         true,

		// ── Tools Native to Other Harnesses (Pi, Aider, Confluence, etc.) ──
		"read":                     true,
		"write":                    true,
		"edit":                     true,
		"bash":                     true,
		"grep":                     true,
		"find":                     true,
		"ls":                       true,
		"apply_search_replace":     true,
		"code_interpreter":         true,
		"cloud_troubleshoot":       true,
		"generate_devops_pipeline": true,
		"jira_create_issue":        true,
		"confluence_search":        true,
		"add_bookmark":             true,
		"launch_webview":           true,
		"get_system_stats":         true,
		"download_llamafile":       true,
	}

	for _, tool := range tools {
		name, _ := tool["name"].(string)
		isAlwaysOn := parityTools[name] || alwaysOnMap[name]
		tool["alwaysOn"] = isAlwaysOn
		tool["alwaysShow"] = isAlwaysOn

		// Determine if native status is active
		isGoNative := s.toolsRegistry != nil && s.toolsRegistry.HasTool(name)
		isNativeDisabled := nativeMap[name] == false
		tool["native"] = isGoNative && !isNativeDisabled
	}
	return tools
}

// searchAccessoryTools searches built-in accessory tools (bash, read, write, search, etc.)
// by matching query tokens against tool name and description.
func (s *Server) searchAccessoryTools(query string, limit int) []map[string]any {
	if limit <= 0 {
		return nil
	}
	qTokens := mcp.Tokenize(query)
	if len(qTokens) == 0 {
		return nil
	}
	allTools := s.mergeAccessoryTools(nil)
	results := make([]map[string]any, 0, limit)
	for _, t := range allTools {
		name, _ := t["name"].(string)
		desc, _ := t["description"].(string)
		nameTokens := mcp.Tokenize(name)
		descTokens := mcp.Tokenize(desc)
		score := 0.0
		matchReason := ""
		// Once per query token per field (mirrors mcp.CalculateBM25Score):
		// duplicate occurrences in long descriptions must not outrank an
		// exact name match.
		for _, q := range qTokens {
			for _, nt := range nameTokens {
				if strings.Contains(nt, q) {
					score += 10.0
					matchReason = "Matched tool name"
					break
				}
			}
			for _, nt := range nameTokens {
				if nt == q {
					score += 10.0
					break
				}
			}
			for _, dt := range descTokens {
				if strings.Contains(dt, q) {
					score += 3.0
					if matchReason == "" {
						matchReason = "Matched description"
					}
					break
				}
			}
		}
		if score > 0 {
			t["score"] = score
			t["matchReason"] = matchReason
			results = append(results, t)
		}
	}
	// Rank by score (stable, so catalog order breaks ties) — collecting in
	// catalog order and stopping at the limit previously returned the
	// first N matches, not the best N.
	sort.SliceStable(results, func(i, j int) bool {
		si, _ := results[i]["score"].(float64)
		sj, _ := results[j]["score"].(float64)
		return si > sj
	})
	if len(results) > limit {
		results = results[:limit]
	}
	return results
}

func (s *Server) mergeAccessoryTools(toolsList []map[string]any) []map[string]any {
	seen := make(map[string]bool)
	var uniqueTools []map[string]any
	for _, t := range toolsList {
		if name, ok := t["name"].(string); ok {
			if seen[name] {
				continue
			}
			seen[name] = true
			// The Go-native catalog is authoritative for schema/description of
			// tools it knows: inventory-cache entries can be stale and would
			// otherwise shadow correct argument schemas (first-wins dedupe).
			if meta, hasMeta := tools.NativeToolMeta(name); hasMeta {
				if meta.Schema != nil {
					t["inputSchema"] = map[string]any(meta.Schema)
				}
				if desc, _ := t["description"].(string); strings.TrimSpace(desc) == "" && meta.Description != "" {
					t["description"] = meta.Description
				}
			}
			uniqueTools = append(uniqueTools, t)
		} else {
			uniqueTools = append(uniqueTools, t)
		}
	}
	toolsList = uniqueTools

	// 1. Merge accessory tools from the shared root registry
	registry := getSharedRootRegistry()
	if registry != nil {
		for _, t := range registry.Tools {
			if seen[t.Name] {
				continue
			}
			seen[t.Name] = true
			var inputSchema map[string]any
			if len(t.Parameters) > 0 {
				_ = json.Unmarshal(t.Parameters, &inputSchema)
			}
			if inputSchema == nil {
				inputSchema = map[string]any{
					"type":       "object",
					"properties": map[string]any{},
				}
			}
			toolMap := map[string]any{
				"name":        t.Name,
				"description": t.Description,
				"inputSchema": inputSchema,
				"alwaysOn":    false,
				"alwaysShow":  false,
				"source":      "built-in",
			}
			toolsList = append(toolsList, toolMap)
		}
	}

	// 2. Merge Go-native internal tools (schemas from tools.NativeToolMeta)
	if s.toolsRegistry != nil {
		for _, name := range s.toolsRegistry.List() {
			if seen[name] {
				continue
			}
			seen[name] = true

			desc := "Go-native built-in tool"
			inputSchema := map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			}
			if meta, hasMeta := tools.NativeToolMeta(name); hasMeta {
				if meta.Description != "" {
					desc = meta.Description
				}
				if meta.Schema != nil {
					inputSchema = map[string]any(meta.Schema)
				}
			}

			toolMap := map[string]any{
				"name":        name,
				"description": desc,
				"inputSchema": inputSchema,
				"alwaysOn":    false,
				"alwaysShow":  false,
				"source":      "native",
			}
			toolsList = append(toolsList, toolMap)
		}
	}

	// Final pass: the Go-native catalog is authoritative for schemas of the
	// tools it defines, regardless of which merge step contributed the entry
	// (stale inventory caches and root-registry defaults may carry empty ones).
	for _, t := range toolsList {
		name, ok := t["name"].(string)
		if !ok {
			continue
		}
		if meta, hasMeta := tools.NativeToolMeta(name); hasMeta && meta.Schema != nil {
			t["inputSchema"] = map[string]any(meta.Schema)
			if desc, _ := t["description"].(string); strings.TrimSpace(desc) == "" && meta.Description != "" {
				t["description"] = meta.Description
			}
		}
	}

	return toolsList
}
