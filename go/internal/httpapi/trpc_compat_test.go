package httpapi

import "testing"

// The bridge must serve every procedure that has a first-class local
// REST handler instead of returning -32601 (see the compat expansion in
// getCompatRoute). This pins the high-value mappings.
func TestGetCompatRouteLocalEquivalents(t *testing.T) {
	cases := map[string]string{
		"workflow.list":           "/api/workflows",
		"workflow.listExecutions": "/api/workflows/executions",
		"workflow.start":          "/api/workflows/start",
		"session.getState":        "/api/sessions/supervisor/state",
		"session.start":           "/api/sessions/supervisor/start",
		"research.ingestionQueue": "/api/research/queue",
		"autonomy.getLevel":       "/api/autonomy/get-level",
		"metrics.getStats":        "/api/metrics/stats",
		"audit.list":              "/api/audit",
		"apiKeys.list":            "/api/api-keys",
		"skills.list":             "/api/skills/list",
		"mcp.listTools":           "/api/mcp/tools",
		"tools.list":              "/api/mcp/tools",
		"namespaces.list":         "/api/namespaces",
		"mcpServers.list":         "/api/mcp/servers/configured",
		"healer.getHistory":       "/api/healer/history",
		"tests.status":            "/api/tests/status",
		"darwin.getStatus":        "/api/darwin/status",
		"knowledge.getGraph":      "/api/knowledge/graph",
		"logs.summary":            "/api/logs/summary",
		"serverHealth.check":      "/api/health/server",
	}
	for proc, want := range cases {
		if got := getCompatRoute(proc, nil); got != want {
			t.Errorf("getCompatRoute(%q) = %q, want %q", proc, got, want)
		}
	}
	if got := getCompatRoute("workflow.getGraph", map[string]any{"workflowId": "full-build"}); got != "/api/workflows/graph?workflowId=full-build" {
		t.Errorf("getCompatRoute(workflow.getGraph) = %q", got)
	}
	// Procedures with no local equivalent stay unsupported on purpose.
	for _, proc := range []string{"agent.chat", "council.runSession", "swarm.startSwarm"} {
		if got := getCompatRoute(proc, nil); got != "" {
			t.Errorf("getCompatRoute(%q) = %q, want unsupported", proc, got)
		}
	}
}
