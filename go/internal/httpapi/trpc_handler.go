package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type responseRecorder struct {
	header http.Header
	body   *bytes.Buffer
	status int
}

func newResponseRecorder() *responseRecorder {
	return &responseRecorder{
		header: make(http.Header),
		body:   new(bytes.Buffer),
		status: http.StatusOK,
	}
}

func (r *responseRecorder) Header() http.Header {
	return r.header
}

func (r *responseRecorder) Write(b []byte) (int, error) {
	return r.body.Write(b)
}

func (r *responseRecorder) WriteHeader(statusCode int) {
	r.status = statusCode
}

type cacheEntry struct {
	data      any
	createdAt time.Time
	ttl       time.Duration
}

var (
	trpcCache           = make(map[string]cacheEntry)
	trpcCacheMu         sync.RWMutex
	cacheableProcedures = map[string]time.Duration{
		"startupStatus":               10 * time.Second,
		"mcp.traffic":                 3 * time.Second,
		"session.list":                3 * time.Second,
		"billing.getCostHistory":      10 * time.Second,
		"billing.getModelPricing":     10 * time.Second,
		"billing.getTaskRoutingRules": 10 * time.Second,
		"mcp.getWorkingSet":           10 * time.Second,
		"mcp.getJsoncEditor":          10 * time.Second,
		"mcp.searchTools":             5 * time.Second,
	}
)

func getCompatRoute(procedurePath string, input map[string]any) string {
	switch procedurePath {
	case "startupStatus":
		return "/api/startup/status"
	case "mcp.getStatus":
		return "/api/mcp/status"
	case "mcp.listServers":
		return "/api/mcp/servers"
	case "mcp.getToolSelectionTelemetry":
		return "/api/mcp/tool-selection-telemetry"
	case "mcp.clearToolSelectionTelemetry":
		return "/api/mcp/tool-selection-telemetry/clear"
	case "mcp.runServerTest":
		return "/api/mcp/server-test"
	case "session.list":
		return "/api/native/session/list"
	case "session.importedMaintenanceStats":
		return "/api/sessions/imported/maintenance-stats"
	case "billing.getStatus":
		return "/api/billing/status"
	case "billing.getProviderQuotas":
		return "/api/billing/provider-quotas"
	case "billing.getCostHistory":
		days := 30
		if input != nil {
			if dVal, ok := input["days"]; ok {
				if dNum, ok := dVal.(float64); ok {
					days = int(dNum)
				}
			}
		}
		return fmt.Sprintf("/api/billing/cost-history?days=%d", days)
	case "billing.getModelPricing":
		return "/api/billing/model-pricing"
	case "billing.getFallbackChain":
		taskType := ""
		if input != nil {
			if tVal, ok := input["taskType"]; ok {
				if tStr, ok := tVal.(string); ok {
					taskType = tStr
				}
			}
		}
		if taskType != "" {
			return fmt.Sprintf("/api/billing/fallback-chain?taskType=%s", url.QueryEscape(taskType))
		}
		return "/api/billing/fallback-chain"
	case "billing.getTaskRoutingRules":
		return "/api/billing/task-routing-rules"
	case "billing.getDepletedModels":
		return "/api/billing/depleted-models"
	case "billing.getFallbackHistory":
		limit := 20
		if input != nil {
			if lVal, ok := input["limit"]; ok {
				if lNum, ok := lVal.(float64); ok {
					limit = int(lNum)
				}
			}
		}
		return fmt.Sprintf("/api/billing/fallback-history?limit=%d", limit)
	case "director.status":
		return "/api/director/status"
	case "directorConfig.get":
		return "/api/director-config"
	case "llm.generate":
		return "/api/llm/generate"
	case "memory.getRecentObservations":
		limit := 6
		namespace := ""
		mType := ""
		if input != nil {
			if lVal, ok := input["limit"]; ok {
				if lNum, ok := lVal.(float64); ok {
					limit = int(lNum)
				}
			}
			if nsVal, ok := input["namespace"]; ok {
				if nsStr, ok := nsVal.(string); ok {
					namespace = nsStr
				}
			}
			if tVal, ok := input["type"]; ok {
				if tStr, ok := tVal.(string); ok {
					mType = tStr
				}
			}
		}
		q := url.Values{}
		q.Set("limit", strconv.Itoa(limit))
		if namespace != "" {
			q.Set("namespace", namespace)
		}
		if mType != "" {
			q.Set("type", mType)
		}
		return "/api/memory/observations/recent?" + q.Encode()
	case "memory.getRecentUserPrompts":
		limit := 5
		role := ""
		if input != nil {
			if lVal, ok := input["limit"]; ok {
				if lNum, ok := lVal.(float64); ok {
					limit = int(lNum)
				}
			}
			if rVal, ok := input["role"]; ok {
				if rStr, ok := rVal.(string); ok {
					role = rStr
				}
			}
		}
		q := url.Values{}
		q.Set("limit", strconv.Itoa(limit))
		if role != "" {
			q.Set("role", role)
		}
		return "/api/memory/user-prompts/recent?" + q.Encode()
	case "memory.getRecentSessionSummaries":
		limit := 4
		if input != nil {
			if lVal, ok := input["limit"]; ok {
				if lNum, ok := lVal.(float64); ok {
					limit = int(lNum)
				}
			}
		}
		return fmt.Sprintf("/api/memory/session-summaries/recent?limit=%d", limit)
	case "billing.stripe.plans":
		return "/api/billing/stripe/plans"
	case "billing.stripe.checkout":
		return "/api/billing/stripe/checkout"
	case "billing.stripe.portal":
		return "/api/billing/stripe/portal"
	case "billing.stripe.subscription":
		return "/api/billing/stripe/subscription"
	case "health":
		return "/api/health"
	case "git.getLog":
		limit := 10
		if input != nil {
			if lVal, ok := input["limit"]; ok {
				if lNum, ok := lVal.(float64); ok {
					limit = int(lNum)
				}
			}
		}
		return fmt.Sprintf("/api/git/log?limit=%d", limit)
	case "git.getStatus":
		return "/api/git/status"
	case "git.getModules":
		return "/api/git/modules"
	case "git.revert":
		return "/api/git/revert"
	case "graph.getSymbolsGraph", "graph.getSymbols":
		return "/api/graph/symbols"
	case "graph.get":
		return "/api/graph"
	case "knowledge.ingest":
		return "/api/knowledge/ingest"
	case "knowledge.getResources":
		return "/api/knowledge/resources"
	case "knowledge.graph":
		return "/api/knowledge/graph"
	case "knowledge.stats":
		return "/api/knowledge/stats"
	case "lsp.getSymbols":
		filePath := ""
		if input != nil {
			if fpVal, ok := input["filePath"]; ok {
				if fpStr, ok := fpVal.(string); ok {
					filePath = fpStr
				}
			}
		}
		return "/api/lsp/symbols?filePath=" + url.QueryEscape(filePath)
	case "lsp.findSymbol":
		filePath := ""
		symbolName := ""
		if input != nil {
			if fpVal, ok := input["filePath"]; ok {
				if fpStr, ok := fpVal.(string); ok {
					filePath = fpStr
				}
			}
			if snVal, ok := input["symbolName"]; ok {
				if snStr, ok := snVal.(string); ok {
					symbolName = snStr
				}
			}
		}
		return fmt.Sprintf("/api/lsp/find-symbol?filePath=%s&symbolName=%s", url.QueryEscape(filePath), url.QueryEscape(symbolName))
	case "lsp.findReferences":
		filePath := ""
		line := 0
		char := 0
		if input != nil {
			if fpVal, ok := input["filePath"]; ok {
				if fpStr, ok := fpVal.(string); ok {
					filePath = fpStr
				}
			}
			if lVal, ok := input["line"]; ok {
				if lNum, ok := lVal.(float64); ok {
					line = int(lNum)
				}
			}
			if cVal, ok := input["character"]; ok {
				if cNum, ok := cVal.(float64); ok {
					char = int(cNum)
				}
			}
		}
		return fmt.Sprintf("/api/lsp/find-references?filePath=%s&line=%d&character=%d", url.QueryEscape(filePath), line, char)
	case "lsp.searchSymbols":
		query := ""
		if input != nil {
			if qVal, ok := input["query"]; ok {
				if qStr, ok := qVal.(string); ok {
					query = qStr
				}
			}
		}
		return "/api/lsp/search?query=" + url.QueryEscape(query)
	case "lsp.indexProject":
		return "/api/lsp/index"
	case "memory.query", "memory.searchAgentMemory":
		query := ""
		limit := 10
		if input != nil {
			if qVal, ok := input["query"]; ok {
				if qStr, ok := qVal.(string); ok {
					query = qStr
				}
			}
			if lVal, ok := input["limit"]; ok {
				if lNum, ok := lVal.(float64); ok {
					limit = int(lNum)
				}
			}
		}
		// Empty query is the dashboard memory panel's BROWSE call (it sends
		// query:"" with a type filter to list recents). /api/memory/search
		// deliberately rejects empty queries (the memory-search UI pins that
		// validation), so route browse-mode calls to the list endpoint instead
		// of producing a guaranteed 400 in the tRPC mega-batch.
		if strings.TrimSpace(query) == "" {
			return fmt.Sprintf("/api/memory/list?limit=%d", limit)
		}
		return fmt.Sprintf("/api/memory/search?query=%s&limit=%d", url.QueryEscape(query), limit)
	case "tools.detectInstallSurfaces":
		// Was missing entirely (fell through to the "not supported natively"
		// default and errored in every dashboard mega-batch). The REST handler
		// has existed since the surfaces feature landed.
		return "/api/tools/detect-install-surfaces"
	case "memory.searchObservations":
		query := ""
		limit := 10
		namespace := ""
		mType := ""
		if input != nil {
			if qVal, ok := input["query"]; ok {
				if qStr, ok := qVal.(string); ok {
					query = qStr
				}
			}
			if lVal, ok := input["limit"]; ok {
				if lNum, ok := lVal.(float64); ok {
					limit = int(lNum)
				}
			}
			if nsVal, ok := input["namespace"]; ok {
				if nsStr, ok := nsVal.(string); ok {
					namespace = nsStr
				}
			}
			if tVal, ok := input["type"]; ok {
				if tStr, ok := tVal.(string); ok {
					mType = tStr
				}
			}
		}
		q := url.Values{}
		q.Set("query", query)
		q.Set("limit", strconv.Itoa(limit))
		if namespace != "" {
			q.Set("namespace", namespace)
		}
		if mType != "" {
			q.Set("type", mType)
		}
		return "/api/memory/observations/search?" + q.Encode()
	case "memory.searchUserPrompts":
		query := ""
		limit := 10
		role := ""
		if input != nil {
			if qVal, ok := input["query"]; ok {
				if qStr, ok := qVal.(string); ok {
					query = qStr
				}
			}
			if lVal, ok := input["limit"]; ok {
				if lNum, ok := lVal.(float64); ok {
					limit = int(lNum)
				}
			}
			if rVal, ok := input["role"]; ok {
				if rStr, ok := rVal.(string); ok {
					role = rStr
				}
			}
		}
		q := url.Values{}
		q.Set("query", query)
		q.Set("limit", strconv.Itoa(limit))
		if role != "" {
			q.Set("role", role)
		}
		return "/api/memory/user-prompts/search?" + q.Encode()
	case "memory.searchMemoryPivot":
		query := ""
		limit := 10
		if input != nil {
			if qVal, ok := input["query"]; ok {
				if qStr, ok := qVal.(string); ok {
					query = qStr
				}
			}
			if lVal, ok := input["limit"]; ok {
				if lNum, ok := lVal.(float64); ok {
					limit = int(lNum)
				}
			}
		}
		return fmt.Sprintf("/api/memory/pivot/search?query=%s&limit=%d", url.QueryEscape(query), limit)
	case "memory.searchSessionSummaries":
		query := ""
		limit := 10
		if input != nil {
			if qVal, ok := input["query"]; ok {
				if qStr, ok := qVal.(string); ok {
					query = qStr
				}
			}
			if lVal, ok := input["limit"]; ok {
				if lNum, ok := lVal.(float64); ok {
					limit = int(lNum)
				}
			}
		}
		return fmt.Sprintf("/api/memory/session-summaries/search?query=%s&limit=%d", url.QueryEscape(query), limit)
	// Local-equivalent procedures (v1.0.88 compat expansion): these
	// procedures have first-class Go REST handlers, so tRPC callers get
	// real data instead of -32601. Queries map to GET routes; mutations
	// map to the POST routes (the bridge forwards the input body).
	case "workflow.list":
		return "/api/workflows"
	case "workflow.listExecutions":
		return "/api/workflows/executions"
	case "workflow.getGraph":
		workflowID := ""
		if input != nil {
			if v, ok := input["workflowId"]; ok {
				if s, ok := v.(string); ok {
					workflowID = s
				}
			}
			if workflowID == "" {
				if v, ok := input["id"]; ok {
					if s, ok := v.(string); ok {
						workflowID = s
					}
				}
			}
		}
		return "/api/workflows/graph?workflowId=" + url.QueryEscape(workflowID)
	case "workflow.start":
		return "/api/workflows/start"
	case "workflow.pause":
		return "/api/workflows/pause"
	case "workflow.resume":
		return "/api/workflows/resume"
	case "session.getState":
		return "/api/sessions/supervisor/state"
	case "session.start":
		return "/api/sessions/supervisor/start"
	case "session.stop":
		return "/api/sessions/supervisor/stop"
	case "session.restart":
		return "/api/sessions/supervisor/restart"
	case "research.ingestionQueue":
		return "/api/research/queue"
	case "research.enqueuePending":
		return "/api/research/enqueue"
	case "autonomy.getLevel":
		return "/api/autonomy/get-level"
	case "metrics.getStats":
		return "/api/metrics/stats"
	case "metrics.systemSnapshot":
		return "/api/metrics/system-snapshot"
	case "audit.list", "audit.query":
		// handleAuditQuery reads level/agentId/action/limit from the query
		// string only — forward them, or tRPC callers silently get unfiltered
		// results (same bug class as the memory.searchObservations fix).
		q := url.Values{}
		if input != nil {
			if v, ok := input["level"].(string); ok && v != "" {
				q.Set("level", v)
			}
			if v, ok := input["agentId"].(string); ok && v != "" {
				q.Set("agentId", v)
			}
			if v, ok := input["action"].(string); ok && v != "" {
				q.Set("action", v)
			}
			if v, ok := input["limit"].(float64); ok && v > 0 {
				q.Set("limit", strconv.Itoa(int(v)))
			}
		}
		if len(q) == 0 {
			return "/api/audit"
		}
		return "/api/audit?" + q.Encode()
	case "apiKeys.list":
		return "/api/api-keys"
	case "skills.list":
		return "/api/skills/list"
	case "skills.read":
		name := ""
		if input != nil {
			if v, ok := input["name"]; ok {
				if s, ok := v.(string); ok {
					name = s
				}
			}
		}
		return "/api/skills/get?name=" + url.QueryEscape(name)
	case "mcp.listTools", "tools.list":
		return "/api/mcp/tools"
	case "namespaces.list":
		return "/api/namespaces"
	case "namespaces.create":
		return "/api/namespaces/create"
	case "endpoints.create":
		return "/api/endpoints/create"
	case "endpoints.update":
		return "/api/endpoints/update"
	case "mcpServers.list":
		return "/api/mcp/servers/configured"
	case "mcpServers.create":
		return "/api/mcp/servers/create"
	case "healer.getHistory":
		return "/api/healer/history"
	case "tests.status":
		return "/api/tests/status"
	case "tests.results":
		return "/api/tests/results"
	case "darwin.getStatus":
		return "/api/darwin/status"
	case "knowledge.getGraph":
		return "/api/knowledge/graph"
	case "logs.summary":
		return "/api/logs/summary"
	case "serverHealth.check":
		return "/api/health/server"
	case "billing.setRoutingStrategy":
		return "/api/billing/routing-strategy"
	case "billing.setTaskRoutingRule":
		return "/api/billing/task-routing-rule"
	case "billing.stripeSubscribe":
		return "/api/billing/stripe/subscribe"
	case "settings.testConnection":
		return "/api/settings/test-connection"
	// Round two (v1.0.88): MCP working-set/tool ops, config, settings,
	// context, council sessions, squad, marketplace, browser, pulse.
	case "mcp.searchTools":
		query := ""
		if input != nil {
			if v, ok := input["query"]; ok {
				if s, ok := v.(string); ok {
					query = s
				}
			}
		}
		return "/api/mcp/tools/search?query=" + url.QueryEscape(query)
	case "mcp.callTool":
		return "/api/mcp/tools/call"
	case "mcp.getToolSchema":
		// handleMCPToolSchema accepts GET (tRPC queries arrive as GET); map the
		// input into the query string it reads.
		q := url.Values{}
		if input != nil {
			if v, ok := input["name"].(string); ok && v != "" {
				q.Set("name", v)
			}
			if v, ok := input["serverName"].(string); ok && v != "" {
				q.Set("serverName", v)
			}
		}
		if len(q) == 0 {
			return "/api/mcp/tools/schema"
		}
		return "/api/mcp/tools/schema?" + q.Encode()
	case "mcp.getToolPreferences", "mcp.setToolPreferences":
		return "/api/mcp/preferences"
	case "mcp.getWorkingSet":
		return "/api/mcp/working-set"
	case "mcp.getWorkingSetEvictionHistory":
		return "/api/mcp/working-set/evictions"
	case "mcp.clearWorkingSetEvictionHistory":
		return "/api/mcp/working-set/evictions/clear"
	case "mcp.loadTool":
		return "/api/mcp/working-set/load"
	case "mcp.unloadTool":
		return "/api/mcp/working-set/unload"
	case "config.list":
		return "/api/config/list"
	case "config.update":
		return "/api/config/update"
	case "billing.getCorporateSettings":
		return "/api/config/corporate-settings"
	case "billing.setCorporateSettings":
		return "/api/config/corporate-settings/set"
	case "oauth.exchange":
		return "/api/oauth/exchange"
	case "marketplace.list":
		return "/api/marketplace"
	case "marketplace.install":
		return "/api/marketplace/install"
	case "browser.status":
		return "/api/browser/status"
	case "browser.closeAll":
		return "/api/browser/close-all"
	case "pulse.getSystemStatus":
		return "/api/pulse/status"
	case "pulse.getLatestEvents":
		return "/api/pulse/events"
	case "council.listSessions":
		return "/api/council/sessions"
	case "council.getLatestSession":
		return "/api/council/sessions/active"
	case "hypernexusContext.list":
		return "/api/context/list"
	case "hypernexusContext.getPrompt":
		return "/api/context/prompt"
	case "hypernexusContext.add":
		return "/api/context/add"
	case "hypernexusContext.remove":
		return "/api/context/remove"
	case "hypernexusContext.clear":
		return "/api/context/clear"
	case "settings.get":
		return "/api/settings"
	case "settings.update":
		return "/api/settings/update"
	case "settings.updateProviderKey":
		return "/api/settings/provider-key"
	case "squad.list":
		return "/api/squad"
	case "squad.spawn":
		return "/api/squad/spawn"
	case "squad.kill":
		return "/api/squad/kill"
	case "executeTool":
		return "/api/mcp/tools/call"
	// Round three (v1.0.88): agent tool dispatch, memory writes/reads,
	// autonomy mutations, darwin, healer-adjacent reads, supervisor.
	case "agent.runTool":
		return "/api/agent/tool"
	case "agentMemory.stats", "memory.getAgentStats":
		return "/api/agent-memory/stats"
	case "autonomy.setLevel":
		return "/api/autonomy/set-level"
	case "autonomy.activateFullAutonomy":
		return "/api/autonomy/activate-full"
	case "commands.execute":
		return "/api/commands/execute"
	case "darwin.evolve":
		return "/api/darwin/evolve"
	case "darwin.experiment":
		return "/api/darwin/experiment"
	case "directorConfig.test":
		return "/api/director-config/test"
	case "directorConfig.update":
		return "/api/director-config/update"
	case "expert.getStatus":
		return "/api/expert/status"
	case "memory.addFact":
		return "/api/memory/facts/add"
	case "memory.getMemoryTimelineWindow":
		return "/api/memory/timeline/window"
	case "memory.getCrossSessionMemoryLinks":
		return "/api/memory/cross-session-links"
	case "memory.relationsAdd":
		return "/api/memory/relations/add"
	case "namespaces.update":
		return "/api/namespaces/update"
	case "shell.getSystemHistory":
		return "/api/shell/history/system"
	case "mcp.traffic":
		return "/api/mcp/traffic"
	case "mcpServers.registrySnapshot":
		return "/api/mcp/servers/registry-snapshot"
	case "mcpServers.update":
		return "/api/mcp/servers/update"
	case "mcp.getJsoncEditor", "mcp.saveJsoncEditor":
		return "/api/mcp/config/jsonc"
	case "tests.start":
		return "/api/tests/start"
	case "tests.stop":
		return "/api/tests/stop"
	case "supervisor.decompose":
		return "/api/supervisor/decompose"
	case "supervisor.supervise":
		return "/api/supervisor/supervise"
	case "suggestions.list":
		return "/api/mcp/tool-suggestions"
	case "suggestions.resolve":
		return "/api/suggestions/resolve"
	case "suggestions.clearAll":
		return "/api/suggestions/clear"
	case "healer.vaultRecords":
		limit := 50
		if input != nil {
			if lVal, ok := input["limit"]; ok {
				if lNum, ok := lVal.(float64); ok && lNum > 0 {
					limit = int(lNum)
				}
			}
		}
		return fmt.Sprintf("/api/native/healer/vault?limit=%d", limit)
	case "healer.vaultRecordCount":
		return "/api/native/healer/vault/count"
	case "tormentnexusContext.list":
		// Stale pre-rename alias — kept so old clients keep working.
		return "/api/context/list"
	case "tormentnexusContext.add":
		return "/api/context/add"
	case "tormentnexusContext.remove":
		return "/api/context/remove"
	case "tormentnexusContext.clear":
		return "/api/context/clear"
	case "memory.listContexts":
		return "/api/memory/contexts"
	case "memory.getContext":
		if input != nil {
			if idVal, ok := input["id"].(string); ok && strings.TrimSpace(idVal) != "" {
				return "/api/memory/context/get?id=" + url.QueryEscape(idVal)
			}
		}
		return "/api/memory/context/get"
	case "memory.deleteContext":
		return "/api/memory/context/delete"
	case "symbols.list":
		return "/api/symbols"
	case "symbols.find":
		query := ""
		limit := 20
		if input != nil {
			if qVal, ok := input["query"].(string); ok {
				query = qVal
			}
			if lVal, ok := input["limit"].(float64); ok && lVal > 0 {
				limit = int(lVal)
			}
		}
		return fmt.Sprintf("/api/symbols/find?query=%s&limit=%d", url.QueryEscape(query), limit)
	case "symbols.pin":
		return "/api/symbols/pin"
	case "symbols.unpin":
		return "/api/symbols/unpin"
	case "symbols.clear":
		return "/api/symbols/clear"
	case "skills.listLoaded":
		return "/api/skills/list-loaded"
	case "skills.create":
		return "/api/skills/create"
	case "skills.save":
		return "/api/skills/save"
	case "skills.load":
		return "/api/skills/load"
	case "skills.unload":
		return "/api/skills/unload"
	case "squad.getIndexerStatus":
		return "/api/squad/indexer/status"
	case "squad.toggleIndexer":
		return "/api/squad/indexer/toggle"
	case "squad.chat":
		return "/api/squad/chat"
	case "tools.setAlwaysOn":
		return "/api/tools/always-on"
	// Round four (v1.0.95 P2 sweep): procedures the dashboard called but the
	// bridge answered -32601 even though Go REST handlers exist. Queries map
	// to GET (handlers verified paramless); mutations forward the input body.
	case "autoDev.startLoop":
		return "/api/autodev/start-loop"
	case "autoDev.cancelLoop":
		return "/api/autodev/cancel-loop"
	case "autoDev.getLoops":
		return "/api/autodev/loops"
	case "autoDev.clearCompleted":
		return "/api/autodev/clear-completed"
	case "policy.getRules":
		return "/api/policies"
	case "policy.updateRules":
		return "/api/policies/update"
	case "agent.chat":
		return "/api/agent/chat"
	case "agent.getSwarmTranscript":
		return "/api/agent/swarm/transcript"
	case "swarm.startSwarm":
		return "/api/swarm/start"
	case "director.chat":
		return "/api/director/chat"
	}
	return ""
}

func (s *Server) handleTRPC(w http.ResponseWriter, r *http.Request) {
	// CORS origin policy lives in corsMiddleware (loopback + extension origins
	// only) — do NOT Set Access-Control-Allow-Origin here; a handler-level Set
	// runs after the middleware and would replace its allowlist.
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, trpc-accept")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	procedurePath := strings.TrimPrefix(r.URL.Path, "/trpc/")
	if procedurePath == "" {
		http.Error(w, "missing procedure name", http.StatusBadRequest)
		return
	}

	isBatch := strings.Contains(procedurePath, ",") || r.URL.Query().Get("batch") == "1"
	var procedures []string
	if isBatch {
		procedures = strings.Split(procedurePath, ",")
	} else {
		procedures = []string{procedurePath}
	}

	// Parse input parameters
	var inputs map[string]any
	var inputStr string
	if r.Method == http.MethodGet {
		inputStr = r.URL.Query().Get("input")
		if inputStr != "" {
			_ = json.Unmarshal([]byte(inputStr), &inputs)
		}
	} else if r.Method == http.MethodPost {
		bodyBytes, _ := io.ReadAll(r.Body)
		if len(bodyBytes) > 0 {
			inputStr = string(bodyBytes)
			_ = json.Unmarshal(bodyBytes, &inputs)
		}
	}

	// Prepare result wrapper
	var batchResults []any

	for idx, proc := range procedures {
		proc = strings.TrimSpace(proc)
		var singleInput map[string]any

		if isBatch {
			if inputs != nil {
				if keyVal, ok := inputs[strconv.Itoa(idx)]; ok {
					if keyMap, ok := keyVal.(map[string]any); ok {
						if jsonVal, exists := keyMap["json"]; exists {
							if jsonMap, ok := jsonVal.(map[string]any); ok {
								singleInput = jsonMap
							} else {
								singleInput = keyMap
							}
						} else {
							singleInput = keyMap
						}
					}
				}
			}
		} else {
			if inputs != nil {
				if jsonVal, exists := inputs["json"]; exists {
					if jsonMap, ok := jsonVal.(map[string]any); ok {
						singleInput = jsonMap
					} else {
						singleInput = inputs
					}
				} else {
					singleInput = inputs
				}
			}
		}

		// Low-Latency In-Memory Caching (GET requests only)
		var cacheKey string
		var ttl time.Duration
		var hasCache bool

		if r.Method == http.MethodGet {
			if t, ok := cacheableProcedures[proc]; ok {
				ttl = t
				// Key on the CALLER'S INPUT, never on batch position. The old
				// index-based key ("proc:0") collided across inputs: a batch's
				// mcp.searchTools{query:"memory"} at slot 0 poisoned the next
				// batch's mcp.searchTools{query:"billing"} for the whole TTL.
				// Both paths now serialize the unwrapped input map; json.Marshal
				// sorts map keys, so equal inputs always produce equal keys.
				inputKey, mErr := json.Marshal(singleInput)
				if mErr == nil {
					cacheKey = fmt.Sprintf("%s:%s", proc, inputKey)
				}
				// On marshal failure: cacheKey stays "" → the call simply is not
				// cached. Correctness over hit rate.

				trpcCacheMu.RLock()
				entry, ok := trpcCache[cacheKey]
				trpcCacheMu.RUnlock()

				if ok && time.Since(entry.createdAt) < entry.ttl {
					batchResults = append(batchResults, entry.data)
					hasCache = true
				}
			}
		}

		if hasCache {
			continue
		}

		compatRoute := getCompatRoute(proc, singleInput)
		if compatRoute == "" {
			batchResults = append(batchResults, map[string]any{
				"error": map[string]any{
					"message": fmt.Sprintf("Procedure %s not supported natively", proc),
					"code":    -32601,
				},
			})
			continue
		}

		targetURL, err := url.Parse(compatRoute)
		if err != nil {
			batchResults = append(batchResults, map[string]any{
				"error": map[string]any{"message": err.Error(), "code": -32603},
			})
			continue
		}

		internalQuery := targetURL.Query()
		var internalBody io.Reader
		if r.Method == http.MethodPost && len(singleInput) > 0 {
			bodyBytes, _ := json.Marshal(singleInput)
			internalBody = bytes.NewReader(bodyBytes)
		}

		internalReq, err := http.NewRequestWithContext(r.Context(), r.Method, targetURL.Path, internalBody)
		if err != nil {
			batchResults = append(batchResults, map[string]any{
				"error": map[string]any{"message": err.Error(), "code": -32603},
			})
			continue
		}

		internalReq.URL.RawQuery = internalQuery.Encode()
		internalReq.Header = r.Header.Clone()

		rec := newResponseRecorder()
		s.mux.ServeHTTP(rec, internalReq)

		var payloadData any
		bodyBytes := rec.body.Bytes()

		if rec.status >= 400 {
			batchResults = append(batchResults, map[string]any{
				"error": map[string]any{
					"message": string(bodyBytes),
					"code":    -32603,
				},
			})
			continue
		}

		if len(bodyBytes) > 0 {
			var parsedJSON any
			if err := json.Unmarshal(bodyBytes, &parsedJSON); err == nil {
				if m, ok := parsedJSON.(map[string]any); ok {
					if dVal, ok := m["data"]; ok {
						payloadData = dVal
					} else {
						payloadData = parsedJSON
					}
				} else {
					payloadData = parsedJSON
				}
			} else {
				payloadData = string(bodyBytes)
			}
		}

		resultWrapper := map[string]any{
			"result": map[string]any{
				"data": payloadData,
			},
		}

		// Store in cache — bounded. Entries are only validated on read, so
		// without a sweep a burst of unique inputs (e.g. thousands of distinct
		// mcp.searchTools queries) would pin every result payload in memory
		// forever. On insert past the cap: drop expired entries first; if still
		// over the cap, skip caching entirely (serve fresh results — correctness
		// over hit rate).
		if cacheKey != "" {
			const trpcCacheMaxEntries = 1024
			trpcCacheMu.Lock()
			if len(trpcCache) >= trpcCacheMaxEntries {
				now := time.Now()
				for k, e := range trpcCache {
					if now.Sub(e.createdAt) >= e.ttl {
						delete(trpcCache, k)
					}
				}
			}
			if len(trpcCache) < trpcCacheMaxEntries {
				trpcCache[cacheKey] = cacheEntry{
					data:      resultWrapper,
					createdAt: time.Now(),
					ttl:       ttl,
				}
			}
			trpcCacheMu.Unlock()
		}

		batchResults = append(batchResults, resultWrapper)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if isBatch {
		_ = json.NewEncoder(w).Encode(batchResults)
	} else {
		if len(batchResults) > 0 {
			_ = json.NewEncoder(w).Encode(batchResults[0])
		} else {
			_ = json.NewEncoder(w).Encode(map[string]any{})
		}
	}
}
