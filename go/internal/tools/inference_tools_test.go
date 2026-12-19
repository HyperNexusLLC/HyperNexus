package tools

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// fakeBifrost is an httptest fake of the Bifrost management API.
type fakeBifrost struct {
	mu           sync.Mutex
	lastVKMethod string
	lastVKPath   string
	lastVKBody   []byte
}

func (f *fakeBifrost) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/providers", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"providers":[
			{"name":"meta-api","provider_status":"active","status":"unknown","network_config":{"base_url":"https://api.meta.ai"}},
			{"name":"mimo","provider_status":"active","status":"unknown","network_config":{"base_url":"https://token-plan-sgp.xiaomimimo.com"}}
		],"total":2}`)
	})
	mux.HandleFunc("/api/governance/virtual-keys", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			f.mu.Lock()
			f.lastVKMethod, f.lastVKPath, f.lastVKBody = r.Method, r.URL.Path, body
			f.mu.Unlock()
			io.WriteString(w, `{"virtual_key":{"id":"vk-new","name":"tenant-new"}}`)
			return
		}
		io.WriteString(w, `{"count":1,"total_count":1,"virtual_keys":[
			{"id":"vk-acme-1","name":"tenant-acme","is_active":true,"provider_configs":[{"provider":"meta-api","weight":1},{"provider":"mimo","weight":1}]}
		]}`)
	})
	mux.HandleFunc("/api/governance/virtual-keys/", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.lastVKMethod, f.lastVKPath, f.lastVKBody = r.Method, r.URL.Path, body
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"virtual_key":{"id":"vk-acme-1","name":"tenant-acme"}}`)
	})
	mux.HandleFunc("/api/logs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("offset") != "" && r.URL.Query().Get("offset") != "0" {
			io.WriteString(w, `{"logs":[]}`)
			return
		}
		io.WriteString(w, `{"logs":[
			{"timestamp":"2026-12-18T00:00:00Z","provider":"mimo","model":"mimo-v2.6-flash","status":"success","virtual_key_id":"vk-acme-1","virtual_key_name":"tenant-acme","number_of_retries":0,"token_usage":{"prompt_tokens":8,"completion_tokens":16,"total_tokens":24}},
			{"timestamp":"2026-12-18T00:01:00Z","provider":"meta-api","model":"muse-spark-1.3","status":"success","virtual_key_id":"vk-acme-1","virtual_key_name":"tenant-acme","number_of_retries":0,"token_usage":{"prompt_tokens":10,"completion_tokens":20,"total_tokens":30}},
			{"timestamp":"2026-12-18T00:02:00Z","provider":"mimo","model":"mimo-v2.6-pro","status":"success","virtual_key_id":"vk-other-9","virtual_key_name":"tenant-other","number_of_retries":0,"token_usage":{"prompt_tokens":100,"completion_tokens":100,"total_tokens":200}}
		]}`)
	})
	return mux
}

func (f *fakeBifrost) lastRender(t *testing.T) (string, string, bifrostVKRender) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.lastVKMethod == "" {
		t.Fatal("fake Bifrost received no VK create/update")
	}
	var payload bifrostVKRender
	if err := json.Unmarshal(f.lastVKBody, &payload); err != nil {
		t.Fatalf("unmarshal captured VK body: %v", err)
	}
	return f.lastVKMethod, f.lastVKPath, payload
}

func setupInferenceTest(t *testing.T) (*fakeBifrost, string) {
	t.Helper()
	fake := &fakeBifrost{}
	srv := httptest.NewServer(fake.handler())
	t.Cleanup(srv.Close)
	root := t.TempDir()
	t.Setenv("HYPERNEXUS_TENANTS_ROOT", root)
	t.Setenv("BIFROST_BASE_URL", srv.URL)
	t.Setenv("BIFROST_SETUP_TOKEN", "test-token")
	t.Setenv("HYPERNEXUS_TENANT_ID", "")
	return fake, root
}

func callInferenceTool(t *testing.T, h ToolHandler, args map[string]interface{}) map[string]any {
	t.Helper()
	resp, err := h(context.Background(), args)
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if len(resp.Content) != 1 {
		t.Fatalf("expected 1 content block, got %d", len(resp.Content))
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(resp.Content[0].Text), &out); err != nil {
		t.Fatalf("unmarshal tool result: %v (text: %s)", err, resp.Content[0].Text)
	}
	return out
}

func seedInferenceConfig(t *testing.T, root, tenantID, content string) string {
	t.Helper()
	dir := filepath.Join(root, tenantID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "inference.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestInferenceListRoutes(t *testing.T) {
	setupInferenceTest(t)
	out := callInferenceTool(t, HandleInferenceListRoutes, map[string]interface{}{})
	routes, ok := out["routes"].([]interface{})
	if !ok || len(routes) != 2 {
		t.Fatalf("expected 2 routes, got %v", out["routes"])
	}
	names := map[string]bool{}
	for _, r := range routes {
		names[r.(map[string]interface{})["name"].(string)] = true
	}
	if !names["meta-api"] || !names["mimo"] {
		t.Fatalf("expected meta-api and mimo routes, got %v", names)
	}
}

func TestInferenceListRoutesBifrostDown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close() // Bifrost down: connections refused.
	t.Setenv("HYPERNEXUS_TENANTS_ROOT", t.TempDir())
	t.Setenv("BIFROST_BASE_URL", url)
	t.Setenv("BIFROST_SETUP_TOKEN", "test-token")
	if _, err := HandleInferenceListRoutes(context.Background(), map[string]interface{}{}); err == nil {
		t.Fatal("expected error when Bifrost is unreachable")
	}
}

func TestInferenceTenantUsageAggregatesOnlyTenantVK(t *testing.T) {
	_, root := setupInferenceTest(t)
	seedInferenceConfig(t, root, "acme", `{"defaultRoute":"mimo","allowedRoutes":["mimo"],"limits":{"rpm":30},"models":{}}`)
	out := callInferenceTool(t, HandleInferenceTenantUsage, map[string]interface{}{"tenantId": "acme"})
	usage, ok := out["usage"].(map[string]interface{})
	if !ok {
		t.Fatalf("missing usage in %v", out)
	}
	if got := usage["totalRequests"]; got != float64(2) {
		t.Fatalf("totalRequests = %v, want 2 (only acme VK entries)", got)
	}
	if got := usage["totalTokens"]; got != float64(54) {
		t.Fatalf("totalTokens = %v, want 54", got)
	}
	if got := usage["promptTokens"]; got != float64(18) {
		t.Fatalf("promptTokens = %v, want 18", got)
	}
	byModel := usage["byModel"].(map[string]interface{})
	if byModel["mimo/mimo-v2.6-flash"] != float64(1) || byModel["meta-api/muse-spark-1.3"] != float64(1) {
		t.Fatalf("byModel wrong: %v", byModel)
	}
	if _, present := usage["cost"]; !present {
		if _, hasTotal := usage["totalCostUsd"]; !hasTotal {
			t.Fatalf("usage must state cost availability: %v", usage)
		}
	}
	cfg := out["config"].(map[string]interface{})
	if cfg["defaultRoute"] != "mimo" {
		t.Fatalf("config not included/preserved: %v", cfg)
	}
}

func TestInferenceTenantUsageNoVirtualKey(t *testing.T) {
	setupInferenceTest(t)
	out := callInferenceTool(t, HandleInferenceTenantUsage, map[string]interface{}{"tenantId": "ghost"})
	usage := out["usage"].(map[string]interface{})
	if usage["totalRequests"] != float64(0) {
		t.Fatalf("expected zero usage, got %v", usage)
	}
	note, _ := out["note"].(string)
	if !strings.Contains(note, "no virtual key rendered yet") {
		t.Fatalf("expected no-VK note, got %q", note)
	}
}

func TestInferenceSetTenantRouteUnknownRoute(t *testing.T) {
	_, root := setupInferenceTest(t)
	_, err := HandleInferenceSetTenantRoute(context.Background(), map[string]interface{}{
		"tenantId":      "acme",
		"allowedRoutes": []interface{}{"nope-route"},
	})
	if err == nil {
		t.Fatal("expected error for unknown route")
	}
	if !strings.Contains(err.Error(), "nope-route") {
		t.Fatalf("error should name the unknown route: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "acme", "inference.json")); !os.IsNotExist(statErr) {
		t.Fatalf("no file must be written on unknown route (stat err: %v)", statErr)
	}
}

func TestInferenceSetTenantRouteWritesAndRenders(t *testing.T) {
	fake, root := setupInferenceTest(t)
	path := seedInferenceConfig(t, root, "acme", `{"defaultRoute":"meta-api","allowedRoutes":["meta-api","mimo"],"limits":{"monthlyBudgetUsd":25,"rpm":60},"models":{"default":"muse-spark-1.3"}}`)
	out := callInferenceTool(t, HandleInferenceSetTenantRoute, map[string]interface{}{
		"tenantId":      "acme",
		"defaultRoute":  "mimo",
		"allowedRoutes": []interface{}{"mimo"},
	})
	if out["render"] != "updated" {
		t.Fatalf("expected VK update render, got %v", out)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg InferenceConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.DefaultRoute != "mimo" || len(cfg.AllowedRoutes) != 1 || cfg.AllowedRoutes[0] != "mimo" {
		t.Fatalf("config routes wrong: %+v", cfg)
	}
	if cfg.Limits.MonthlyBudgetUsd != 25 || cfg.Limits.RPM != 60 || cfg.Models.Default != "muse-spark-1.3" {
		t.Fatalf("unrelated config fields not preserved: %+v", cfg)
	}
	method, _, payload := fake.lastRender(t)
	if method != http.MethodPut {
		t.Fatalf("expected PUT update for existing VK, got %s", method)
	}
	if len(payload.ProviderConfigs) != 1 || payload.ProviderConfigs[0].Provider != "mimo" || payload.ProviderConfigs[0].Weight != 1 {
		t.Fatalf("rendered provider_configs wrong: %+v", payload.ProviderConfigs)
	}
	if payload.Name != "tenant-acme" {
		t.Fatalf("rendered VK name wrong: %q", payload.Name)
	}
}

func TestInferenceSetTenantLimitsOnlyLimits(t *testing.T) {
	_, root := setupInferenceTest(t)
	path := seedInferenceConfig(t, root, "acme", `{"defaultRoute":"meta-api","allowedRoutes":["meta-api"],"limits":{"rpm":10},"models":{"cheap":"mimo-v2.6-flash"}}`)
	out := callInferenceTool(t, HandleInferenceSetTenantLimits, map[string]interface{}{
		"tenantId":         "acme",
		"monthlyBudgetUsd": float64(42.5),
		"tpm":              float64(123456),
	})
	note, _ := out["note"].(string)
	if !strings.Contains(note, "gateway-side enforcement is not available in this Bifrost build") {
		t.Fatalf("expected honest enforcement note, got %q", note)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg InferenceConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Limits.MonthlyBudgetUsd != 42.5 || cfg.Limits.TPM != 123456 || cfg.Limits.RPM != 10 {
		t.Fatalf("limits wrong: %+v", cfg.Limits)
	}
	if cfg.DefaultRoute != "meta-api" || cfg.Models.Cheap != "mimo-v2.6-flash" {
		t.Fatalf("non-limit fields not preserved: %+v", cfg)
	}
}

func TestInferenceMalformedConfigDefaultsWithAlert(t *testing.T) {
	_, root := setupInferenceTest(t)
	seedInferenceConfig(t, root, "acme", `{not json`)
	out := callInferenceTool(t, HandleInferenceTenantUsage, map[string]interface{}{"tenantId": "acme"})
	alert, _ := out["alert"].(string)
	if !strings.Contains(alert, "malformed") {
		t.Fatalf("expected malformed alert, got %v", out)
	}
	cfg := out["config"].(map[string]interface{})
	if cfg["defaultRoute"] != "meta-api" {
		t.Fatalf("expected fail-closed default config, got %v", cfg)
	}
}

func TestInferenceTenantIDTraversalRejected(t *testing.T) {
	setupInferenceTest(t)
	for _, bad := range []string{"../evil", "..", "a/b", `a\b`, "", "-lead"} {
		if _, err := HandleInferenceTenantUsage(context.Background(), map[string]interface{}{"tenantId": bad}); err == nil {
			t.Fatalf("expected error for tenantId %q", bad)
		}
	}
}

func TestInferenceTenantPinMismatch(t *testing.T) {
	setupInferenceTest(t)
	t.Setenv("HYPERNEXUS_TENANT_ID", "acme")
	if _, err := HandleInferenceTenantUsage(context.Background(), map[string]interface{}{"tenantId": "other"}); err == nil || !strings.Contains(err.Error(), "tenant pin mismatch") {
		t.Fatalf("expected tenant pin mismatch error, got %v", err)
	}
	// The pinned tenant itself is allowed.
	out := callInferenceTool(t, HandleInferenceTenantUsage, map[string]interface{}{"tenantId": "acme"})
	if out["tenantId"] != "acme" {
		t.Fatalf("pinned tenant call failed: %v", out)
	}
}
