package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/buildinfo"
)

func TestMCPServerInitializeVersionAndParityMode(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/mcp/tools" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"data": []map[string]any{
					{
						"name":        "bash",
						"description": "Execute a shell command",
						"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"command": map[string]any{"type": "string"}}},
					},
					{
						"name":        "search_memory",
						"description": "Search L2 vault memories across sessions with full BM25 FTS5 ranking, identifier phrase normalization, and cold-archive support for long-running autonomous workflows",
						"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"query": map[string]any{"type": "string"}}},
					},
				},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	srv := NewMCPServer(ts.URL)
	initResp := srv.HandleRequest(MCPRequest{JSONRPC: "2.0", ID: 1, Method: "initialize"})
	resMap, ok := initResp.Result.(map[string]any)
	if !ok {
		t.Fatalf("unexpected initialize result: %#v", initResp.Result)
	}
	info, _ := resMap["serverInfo"].(map[string]any)
	if info["version"] != buildinfo.Version {
		t.Fatalf("expected version %q, got %#v", buildinfo.Version, info["version"])
	}

	// Default mode includes bash + all 7 new practical tools
	defaultTools := srv.getMergedTools()
	seen := map[string]ToolDefinition{}
	for _, td := range defaultTools {
		seen[td.Name] = td
	}
	for _, reqName := range []string{
		"bash",
		"repograph_search",
		"repograph_find_references",
		"repograph_definitions",
		"repograph_stats",
		"memory_fts_search",
		"session_bus",
		"harness_doctor",
		"session_context",
		"tool_context",
		"memory_maintenance",
		"observability_summary",
		"imported_sessions",
	} {
		if _, exists := seen[reqName]; !exists {
			t.Fatalf("missing expected tool %q in default mode", reqName)
		}
	}

	// Parity-only mode removes shell tools and compacts long descriptions, while keeping all read/memory/AST tools
	paritySrv := NewMCPServer(ts.URL)
	paritySrv.parityOnly = true
	parityTools := paritySrv.getMergedTools()
	paritySeen := map[string]bool{}
	for _, td := range parityTools {
		paritySeen[td.Name] = true
		if td.Name == "bash" || td.Name == "run_shell_command" || td.Name == "powershell" {
			t.Fatalf("parity-only mode leaked shell tool %q", td.Name)
		}
		if len(td.Description) > 120 {
			t.Fatalf("parity-only mode did not compact description on %q (%d chars)", td.Name, len(td.Description))
		}
	}
	for _, keepName := range []string{"session_context", "tool_context", "memory_maintenance", "observability_summary", "imported_sessions", "repograph_search", "memory_fts_search"} {
		if !paritySeen[keepName] {
			t.Fatalf("parity-only mode unexpectedly omitted %q", keepName)
		}
	}
}

func TestBuildMCPCallToolPayloadObjectAndString(t *testing.T) {
	p1 := buildMCPCallToolPayload(map[string]any{
		"serverName": "hypernexus",
		"toolName":   "search_memory",
		"arguments":  map[string]any{"query": "v1.0.74", "limit": 5},
	})
	a1, ok := p1["arguments"].(map[string]any)
	if !ok || a1["query"] != "v1.0.74" {
		t.Fatalf("object arguments dropped: %#v", p1)
	}

	p2 := buildMCPCallToolPayload(map[string]any{
		"serverName": "hypernexus",
		"toolName":   "search_memory",
		"arguments":  `{"query":"session-bus","limit":3}`,
	})
	a2, ok := p2["arguments"].(map[string]any)
	if !ok || a2["query"] != "session-bus" {
		t.Fatalf("string arguments not parsed: %#v", p2)
	}
}
