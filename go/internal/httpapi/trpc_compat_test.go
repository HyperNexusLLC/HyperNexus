package httpapi

import "testing"

// The bridge must serve every procedure that has a first-class local
// REST handler instead of returning -32601 (see the compat expansion in
// getCompatRoute). This pins the high-value mappings.
func TestGetCompatRouteLocalEquivalents(t *testing.T) {
	cases := map[string]string{
		"workflow.list":              "/api/workflows",
		"workflow.listExecutions":    "/api/workflows/executions",
		"workflow.start":             "/api/workflows/start",
		"session.getState":           "/api/sessions/supervisor/state",
		"session.start":              "/api/sessions/supervisor/start",
		"research.ingestionQueue":    "/api/research/queue",
		"autonomy.getLevel":          "/api/autonomy/get-level",
		"metrics.getStats":           "/api/metrics/stats",
		"audit.list":                 "/api/audit",
		"apiKeys.list":               "/api/api-keys",
		"skills.list":                "/api/skills/list",
		"mcp.listTools":              "/api/mcp/tools",
		"tools.list":                 "/api/mcp/tools",
		"namespaces.list":            "/api/namespaces",
		"mcpServers.list":            "/api/mcp/servers/configured",
		"healer.getHistory":          "/api/healer/history",
		"tests.status":               "/api/tests/status",
		"darwin.getStatus":           "/api/darwin/status",
		"knowledge.getGraph":         "/api/knowledge/graph",
		"logs.summary":               "/api/logs/summary",
		"serverHealth.check":         "/api/health/server",
		"mcp.callTool":               "/api/mcp/tools/call",
		"mcp.getToolSchema":          "/api/mcp/tools/schema",
		"mcp.getWorkingSet":          "/api/mcp/working-set",
		"mcp.loadTool":               "/api/mcp/working-set/load",
		"mcp.getToolPreferences":     "/api/mcp/preferences",
		"config.list":                "/api/config/list",
		"config.update":              "/api/config/update",
		"oauth.exchange":             "/api/oauth/exchange",
		"marketplace.list":           "/api/marketplace",
		"browser.status":             "/api/browser/status",
		"pulse.getSystemStatus":      "/api/pulse/status",
		"council.listSessions":       "/api/council/sessions",
		"hypernexusContext.list":     "/api/context/list",
		"settings.get":               "/api/settings",
		"squad.list":                 "/api/squad",
		"executeTool":                "/api/mcp/tools/call",
		"agent.runTool":              "/api/agent/tool",
		"memory.addFact":             "/api/memory/facts/add",
		"memory.getAgentStats":       "/api/agent-memory/stats",
		"autonomy.setLevel":          "/api/autonomy/set-level",
		"commands.execute":           "/api/commands/execute",
		"darwin.evolve":              "/api/darwin/evolve",
		"expert.getStatus":           "/api/expert/status",
		"namespaces.update":          "/api/namespaces/update",
		"mcp.traffic":                "/api/mcp/traffic",
		"supervisor.supervise":       "/api/supervisor/supervise",
		"suggestions.list":           "/api/mcp/tool-suggestions",
		"suggestions.resolve":        "/api/suggestions/resolve",
		"suggestions.clearAll":       "/api/suggestions/clear",
		"healer.vaultRecordCount":    "/api/native/healer/vault/count",
		"tormentnexusContext.add":    "/api/context/add",
		"tormentnexusContext.remove": "/api/context/remove",
		"tormentnexusContext.clear":  "/api/context/clear",
		"memory.listContexts":        "/api/memory/contexts",
		"memory.deleteContext":       "/api/memory/context/delete",
		"symbols.list":               "/api/symbols",
		"symbols.pin":                "/api/symbols/pin",
		"symbols.unpin":              "/api/symbols/unpin",
		"symbols.clear":              "/api/symbols/clear",
		"skills.listLoaded":          "/api/skills/list-loaded",
		"skills.create":              "/api/skills/create",
		"skills.save":                "/api/skills/save",
		"skills.load":                "/api/skills/load",
		"skills.unload":              "/api/skills/unload",
		"squad.getIndexerStatus":     "/api/squad/indexer/status",
		"squad.toggleIndexer":        "/api/squad/indexer/toggle",
		"squad.chat":                 "/api/squad/chat",
		// Round four (P2 sweep): handlers landed after the original pin.
		"autoDev.startLoop":          "/api/autodev/start-loop",
		"autoDev.cancelLoop":         "/api/autodev/cancel-loop",
		"autoDev.getLoops":           "/api/autodev/loops",
		"autoDev.clearCompleted":     "/api/autodev/clear-completed",
		"policy.getRules":            "/api/policies",
		"policy.updateRules":         "/api/policies/update",
		"agent.chat":                 "/api/agent/chat",
		"agent.getSwarmTranscript":   "/api/agent/swarm/transcript",
		"swarm.startSwarm":           "/api/swarm/start",
		"director.chat":              "/api/director/chat",
	}
	for proc, want := range cases {
		if got := getCompatRoute(proc, nil); got != want {
			t.Errorf("getCompatRoute(%q) = %q, want %q", proc, got, want)
		}
	}
	if got := getCompatRoute("healer.vaultRecords", map[string]any{"limit": 25.0}); got != "/api/native/healer/vault?limit=25" {
		t.Errorf("getCompatRoute(healer.vaultRecords) = %q", got)
	}
	if got := getCompatRoute("memory.getContext", map[string]any{"id": "ctx one"}); got != "/api/memory/context/get?id=ctx+one" {
		t.Errorf("getCompatRoute(memory.getContext) = %q", got)
	}
	if got := getCompatRoute("symbols.find", map[string]any{"query": "foo bar", "limit": 10.0}); got != "/api/symbols/find?query=foo+bar&limit=10" {
		t.Errorf("getCompatRoute(symbols.find) = %q", got)
	}
	if got := getCompatRoute("workflow.getGraph", map[string]any{"workflowId": "full-build"}); got != "/api/workflows/graph?workflowId=full-build" {
		t.Errorf("getCompatRoute(workflow.getGraph) = %q", got)
	}
	if got := getCompatRoute("mcp.searchTools", map[string]any{"query": "memory tools"}); got != "/api/mcp/tools/search?query=memory+tools" {
		t.Errorf("getCompatRoute(mcp.searchTools) = %q", got)
	}
	// Procedures with no Go handler stay unsupported on purpose (streaming
	// subscriptions and TS-era features without REST surfaces). The P2 client
	// pass gives these honest-unavailable UI states.
	for _, proc := range []string{"council.runSession", "agent.swarmEvents", "healer.subscribe", "policy.lockdown", "policy.unlock", "prompts.list", "prompts.save", "prompts.delete", "getTaskStatus", "indexingStatus"} {
		if got := getCompatRoute(proc, nil); got != "" {
			t.Errorf("getCompatRoute(%q) = %q, want unsupported", proc, got)
		}
	}
}

// Regression: audit.query silently dropped its filters (handleAuditQuery
// reads only r.URL.Query() — tRPC callers got unfiltered results) and
// mcp.getToolSchema arrived over GET with no params (405/-32603).
func TestGetCompatRouteForwardsSearchFilters(t *testing.T) {
	if got := getCompatRoute("audit.query", map[string]any{"level": "error", "agentId": "a1", "action": "EXECUTE_TOOL", "limit": 2.0}); got != "/api/audit?action=EXECUTE_TOOL&agentId=a1&level=error&limit=2" {
		t.Errorf("getCompatRoute(audit.query) = %q", got)
	}
	if got := getCompatRoute("mcp.getToolSchema", map[string]any{"name": "search_tools", "serverName": "native"}); got != "/api/mcp/tools/schema?name=search_tools&serverName=native" {
		t.Errorf("getCompatRoute(mcp.getToolSchema) = %q", got)
	}
	// Empty input keeps the bare route (the pinned mapping stays stable).
	if got := getCompatRoute("audit.list", nil); got != "/api/audit" {
		t.Errorf("getCompatRoute(audit.list, nil) = %q", got)
	}
}
