package tools

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/memorystore"
)

func TestAddMemoryTitleArrayTagsAndUnwrapSearch(t *testing.T) {
	vs, err := memorystore.NewVectorStore(filepath.Join(t.TempDir(), "test_v81.db"))
	if err != nil {
		t.Fatalf("NewVectorStore: %v", err)
	}
	defer vs.Close()

	prevVS := GlobalVectorStore
	GlobalVectorStore = vs
	defer func() { GlobalVectorStore = prevVS }()

	ctx := context.Background()
	addResp, err := HandleAddMemory(ctx, map[string]interface{}{
		"title":    "v1.0.81 Inventory Cache",
		"content":  "Eliminated repeated SQLite opens and disk writes on /api/mcp/tools",
		"tags":     []interface{}{"v1.0.81", "performance", "mcp"},
		"category": "architecture",
	})
	if err != nil || addResp.IsError {
		t.Fatalf("HandleAddMemory failed: %v %#v", err, addResp)
	}
	if !strings.Contains(addResp.Content[0].Text, "v1.0.81,performance,mcp") {
		t.Fatalf("expected array tags coerced to CSV, got %q", addResp.Content[0].Text)
	}

	searchResp, err := HandleSearchMemory(ctx, map[string]interface{}{
		"query": "Inventory Cache SQLite",
		"tag":   "performance",
	})
	if err != nil || searchResp.IsError {
		t.Fatalf("HandleSearchMemory failed: %v %#v", err, searchResp)
	}
	txt := searchResp.Content[0].Text
	if !strings.Contains(txt, "v1.0.81 Inventory Cache: Eliminated repeated SQLite opens") {
		t.Fatalf("expected unwrapped title+content in search_memory output, got %q", txt)
	}
	if strings.Contains(txt, `"timestamp":`) {
		t.Fatalf("expected JSON wrapper stripped in search_memory output, got %q", txt)
	}
}

func TestKernelBridgeSessionToolMaintenanceObservabilityAndDoctorAliases(t *testing.T) {
	var savedBody map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/sessions/context":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"data": map[string]any{
					"activeGoal":    r.URL.Query().Get("activeGoal"),
					"lastObjective": r.URL.Query().Get("lastObjective"),
				},
			})
		case "/api/memory/context/save":
			_ = json.NewDecoder(r.Body).Decode(&savedBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "saved": savedBody})
		case "/api/tools/context":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success":  true,
				"toolName": r.URL.Query().Get("toolName"),
			})
		case "/api/memory/maintenance":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "compacted": true})
		case "/api/observability/summary":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "success": true})
		case "/api/server-health/check":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{"status": "HEALTHY", "serverUuid": r.URL.Query().Get("serverUuid")}})
		case "/api/skills/summary":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": []map[string]any{{"id": "hn-status", "name": "hn-status", "folder": "hn-status"}}})
		case "/api/skills/read":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "name": r.URL.Query().Get("name"), "content": "skill body"})
		case "/api/audit/query":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": []map[string]any{{"action": r.URL.Query().Get("action"), "level": "SUCCESS"}}})
		case "/api/workflows":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"data":    []map[string]any{{"id": "full-build", "name": "Full Monorepo Build"}},
			})
		case "/api/workflows/executions":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": []map[string]any{}})
		case "/api/workflows/start":
			var startBody map[string]any
			_ = json.NewDecoder(r.Body).Decode(&startBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "id": "exec-1", "workflowId": startBody["workflowId"]})
		case "/api/harness/doctor":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"data": map[string]any{
					"harnesses": []map[string]any{
						{"name": "antigravity", "aliases": []string{"antigravity-gui"}, "status": "ok"},
						{"name": "pi", "aliases": []string{"pi-cli"}, "status": "ok"},
					},
					"counts": map[string]any{"total": 39, "ok": 39, "partial": 0},
					"matrix33": map[string]any{
						"total": 33,
						"ok":    33,
						"entries": []map[string]any{
							{"harness": "antigravity-gui", "addon": "antigravity", "status": "ok"},
						},
					},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	t.Setenv("HYPERNEXUS_URL", ts.URL)
	reg := NewRegistry()
	ctx := context.Background()

	// 1. session_context get & set
	getRes, err := reg.Execute(ctx, "session_context", map[string]interface{}{"goal": "ship v1.0.81"})
	if err != nil || !strings.Contains(getRes.Content[0].Text, "ship v1.0.81") {
		t.Fatalf("session_context get failed: %v %#v", err, getRes)
	}
	setRes, err := reg.Execute(ctx, "session_context", map[string]interface{}{"action": "set", "goal": "g81", "objective": "o81"})
	if err != nil || savedBody["goal"] != "g81" || savedBody["objective"] != "o81" {
		t.Fatalf("session_context set failed: %v body=%#v res=%#v", err, savedBody, setRes)
	}

	// 2. tool_context
	tcRes, err := reg.Execute(ctx, "tool_context", map[string]interface{}{"toolName": "repograph_search"})
	if err != nil || !strings.Contains(tcRes.Content[0].Text, "repograph_search") {
		t.Fatalf("tool_context failed: %v %#v", err, tcRes)
	}

	// 3. memory_maintenance
	mmRes, err := reg.Execute(ctx, "memory_maintenance", map[string]interface{}{"prune_noise": true})
	if err != nil || !strings.Contains(mmRes.Content[0].Text, `"compacted":true`) {
		t.Fatalf("memory_maintenance failed: %v %#v", err, mmRes)
	}

	// 4. observability_summary
	obsRes, err := reg.Execute(ctx, "observability_summary", map[string]interface{}{})
	if err != nil || !strings.Contains(obsRes.Content[0].Text, `"ok":true`) {
		t.Fatalf("observability_summary failed: %v %#v", err, obsRes)
	}

	// 5. harness_doctor alias matching + counts/summary
	docRes, err := reg.Execute(ctx, "harness_doctor", map[string]interface{}{"harness": "antigravity-gui"})
	if err != nil {
		t.Fatalf("harness_doctor failed: %v", err)
	}
	var docJSON map[string]any
	if err := json.Unmarshal([]byte(docRes.Content[0].Text), &docJSON); err != nil {
		t.Fatalf("unmarshal harness_doctor: %v", err)
	}
	if docJSON["count"] != float64(1) || docJSON["summary"] == nil {
		t.Fatalf("expected count=1 and non-nil summary for alias filter antigravity-gui, got %#v", docJSON)
	}

	// 6. workflow tools (list / executions / start + required-arg contract)
	wlRes, err := reg.Execute(ctx, "workflow_list", map[string]interface{}{})
	if err != nil || !strings.Contains(wlRes.Content[0].Text, "full-build") {
		t.Fatalf("workflow_list failed: %v %#v", err, wlRes)
	}
	weRes, err := reg.Execute(ctx, "workflow_executions", map[string]interface{}{})
	if err != nil || !strings.Contains(weRes.Content[0].Text, `"data":[]`) {
		t.Fatalf("workflow_executions failed: %v %#v", err, weRes)
	}
	wsRes, err := reg.Execute(ctx, "workflow_start", map[string]interface{}{"workflowId": "full-build"})
	if err != nil || !strings.Contains(wsRes.Content[0].Text, "exec-1") {
		t.Fatalf("workflow_start failed: %v %#v", err, wsRes)
	}
	if _, err := reg.Execute(ctx, "workflow_start", map[string]interface{}{}); err == nil {
		t.Fatalf("workflow_start without workflowId must error")
	}
	for _, name := range []string{"workflow_list", "workflow_executions", "workflow_start"} {
		if _, ok := reg.Describe(name); !ok {
			t.Fatalf("native tool %s has no schema metadata", name)
		}
	}

	// 7. server_health_check / skills_summary / skills_read / audit_query
	shRes, err := reg.Execute(ctx, "server_health_check", map[string]interface{}{"serverUuid": "opencode"})
	if err != nil || !strings.Contains(shRes.Content[0].Text, `"HEALTHY"`) {
		t.Fatalf("server_health_check failed: %v %#v", err, shRes)
	}
	if _, err := reg.Execute(ctx, "server_health_check", map[string]interface{}{}); err == nil {
		t.Fatalf("server_health_check without serverUuid must error")
	}
	ssRes, err := reg.Execute(ctx, "skills_summary", map[string]interface{}{})
	if err != nil || !strings.Contains(ssRes.Content[0].Text, "hn-status") {
		t.Fatalf("skills_summary failed: %v %#v", err, ssRes)
	}
	srRes, err := reg.Execute(ctx, "skills_read", map[string]interface{}{"name": "hn-status"})
	if err != nil || !strings.Contains(srRes.Content[0].Text, "skill body") {
		t.Fatalf("skills_read failed: %v %#v", err, srRes)
	}
	if _, err := reg.Execute(ctx, "skills_read", map[string]interface{}{}); err == nil {
		t.Fatalf("skills_read without name must error")
	}
	aqRes, err := reg.Execute(ctx, "audit_query", map[string]interface{}{"action": "EXECUTE_TOOL", "limit": float64(3)})
	if err != nil || !strings.Contains(aqRes.Content[0].Text, "EXECUTE_TOOL") {
		t.Fatalf("audit_query failed: %v %#v", err, aqRes)
	}
	for _, name := range []string{"server_health_check", "skills_summary", "skills_read", "audit_query"} {
		if _, ok := reg.Describe(name); !ok {
			t.Fatalf("native tool %s has no schema metadata", name)
		}
	}
}
