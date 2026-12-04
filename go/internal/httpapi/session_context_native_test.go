package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
)

func TestSessionContextHydratesLocalL1ScratchpadAndL2Vault(t *testing.T) {
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "")
	t.Setenv("HYPERNEXUS_PREDICT_LLM_URL", "http://127.0.0.1:1/v1/chat/completions")

	workspaceRoot := t.TempDir()
	toolsDir := filepath.Join(workspaceRoot, "submodules", "hypernexus", "tools")
	if err := os.MkdirAll(toolsDir, 0o755); err != nil {
		t.Fatalf("failed to create tools dir: %v", err)
	}
	toolSource := `package tools

var SearchMemory = struct{ Name string }{ Name: "search_memory" }
var RepoGraphSearch = struct{ Name string }{ Name: "repograph_search" }
`
	if err := os.WriteFile(filepath.Join(toolsDir, "registry.go"), []byte(toolSource), 0o644); err != nil {
		t.Fatalf("failed to write tool source: %v", err)
	}

	cfg := config.Default()
	cfg.WorkspaceRoot = workspaceRoot
	cfg.ConfigDir = t.TempDir()
	cfg.MainConfigDir = t.TempDir()

	server := New(cfg, stubDetector{tools: []controlplane.Tool{{Type: "go", Name: "Go", Command: "go", Available: true}}})
	defer server.Close()
	h := server.Handler()

	// 1. Seed L1 scratchpad goal + JSON handoff artifact via /api/memory/scratchpad & /api/memory/handoff
	spGoal := httptest.NewRecorder()
	h.ServeHTTP(spGoal, httptest.NewRequest(http.MethodPost, "/api/memory/scratchpad", strings.NewReader(`{"key":"goal","value":"optimize repograph search and l2 memory bootstrap latency"}`)))
	if spGoal.Code != http.StatusOK {
		t.Fatalf("seed scratchpad goal failed: %d %s", spGoal.Code, spGoal.Body.String())
	}

	hoRec := httptest.NewRecorder()
	h.ServeHTTP(hoRec, httptest.NewRequest(http.MethodPost, "/api/memory/handoff", strings.NewReader(`{"notes":"completed v1.0.78 rawJSON streaming writer; next ship v1.0.79 session bootstrap"}`)))
	if hoRec.Code != http.StatusOK {
		t.Fatalf("seed handoff failed: %d %s", hoRec.Code, hoRec.Body.String())
	}

	// 2. Seed L2 vault fact via /api/memory/facts/add
	factRec := httptest.NewRecorder()
	h.ServeHTTP(factRec, httptest.NewRequest(http.MethodPost, "/api/memory/facts/add", strings.NewReader(`{"title":"BootstrapLatencyLesson","content":"Use pre-indexed FTS5 and circuit-broken PredictTools for sub-15ms session bootstrap","tags":["memory","bootstrap"]}`)))
	if factRec.Code != http.StatusOK {
		t.Fatalf("seed fact failed: %d %s", factRec.Code, factRec.Body.String())
	}

	// 3. Query /api/sessions/context with NO query parameters (exact pattern used by session-start hooks)
	ctxRec := httptest.NewRecorder()
	h.ServeHTTP(ctxRec, httptest.NewRequest(http.MethodGet, "/api/sessions/context", nil))
	if ctxRec.Code != http.StatusOK {
		t.Fatalf("GET /api/sessions/context failed: %d %s", ctxRec.Code, ctxRec.Body.String())
	}

	var env struct {
		Success bool           `json:"success"`
		Data    SessionContext `json:"data"`
	}
	if err := json.Unmarshal(ctxRec.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal session context: %v", err)
	}
	if !env.Success {
		t.Fatalf("expected success=true")
	}
	if !strings.Contains(env.Data.ActiveGoal, "optimize repograph search") {
		t.Fatalf("expected ActiveGoal hydrated from scratchpad['goal'], got %q", env.Data.ActiveGoal)
	}
	if env.Data.Bootstrap.SummaryCount < 1 {
		t.Fatalf("expected SummaryCount >= 1 from handoff, got %d", env.Data.Bootstrap.SummaryCount)
	}
	if env.Data.Bootstrap.ObservationCount < 1 {
		t.Fatalf("expected ObservationCount >= 1 from L2 fact, got %d", env.Data.Bootstrap.ObservationCount)
	}
	if strings.Contains(env.Data.Bootstrap.Prompt, "No relevant prior memory was found.") {
		t.Fatalf("unexpected empty-memory message when L1+L2 populated: %s", env.Data.Bootstrap.Prompt)
	}
	if !strings.Contains(env.Data.Bootstrap.Prompt, "completed v1.0.78 rawJSON streaming writer") {
		t.Fatalf("expected unwrapped handoff notes in prompt, got: %s", env.Data.Bootstrap.Prompt)
	}
	if strings.Contains(env.Data.Bootstrap.Prompt, `"version":"0.99.1"`) {
		t.Fatalf("handoff JSON wrapper leaked into prompt: %s", env.Data.Bootstrap.Prompt)
	}
	if !strings.Contains(env.Data.Bootstrap.Prompt, "BootstrapLatencyLesson") && !strings.Contains(env.Data.Bootstrap.Prompt, "sub-15ms session bootstrap") {
		t.Fatalf("expected unwrapped L2 fact in prompt, got: %s", env.Data.Bootstrap.Prompt)
	}

	// 4. Verify POST /api/memory/context/save with {goal, objective} (sent by pi & mimo) succeeds & updates session context
	saveCtxRec := httptest.NewRecorder()
	h.ServeHTTP(saveCtxRec, httptest.NewRequest(http.MethodPost, "/api/memory/context/save", strings.NewReader(`{"goal":"ship v1.0.79 control plane","objective":"verify context save roundtrip"}`)))
	if saveCtxRec.Code != http.StatusOK {
		t.Fatalf("POST /api/memory/context/save {goal,objective} failed: %d %s", saveCtxRec.Code, saveCtxRec.Body.String())
	}

	// 5. Verify newly saved goal & objective round-trip cleanly, then measure true warm call (< 35ms)
	afterSaveRec := httptest.NewRecorder()
	h.ServeHTTP(afterSaveRec, httptest.NewRequest(http.MethodGet, "/api/agent/session/context", nil))
	if afterSaveRec.Code != http.StatusOK {
		t.Fatalf("afterSave /api/agent/session/context failed: %d", afterSaveRec.Code)
	}
	if !strings.Contains(afterSaveRec.Body.String(), "ship v1.0.79 control plane") || !strings.Contains(afterSaveRec.Body.String(), "verify context save roundtrip") {
		t.Fatalf("expected updated goal & objective after /api/memory/context/save, got %s", afterSaveRec.Body.String())
	}

	start := time.Now()
	warmRec := httptest.NewRecorder()
	h.ServeHTTP(warmRec, httptest.NewRequest(http.MethodGet, "/api/agent/session/context", nil))
	elapsed := time.Since(start)
	if warmRec.Code != http.StatusOK {
		t.Fatalf("warm /api/agent/session/context failed: %d", warmRec.Code)
	}
	if elapsed > 35*time.Millisecond {
		t.Fatalf("warm session context took %v (expected < 35ms with cached startup + snapshot + circuit breaker)", elapsed)
	}
}

func TestToolsContextHydratesRepoGraphPathsAndL2Memories(t *testing.T) {
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "")
	t.Setenv("HYPERNEXUS_PREDICT_LLM_URL", "http://127.0.0.1:1/v1/chat/completions")

	workspaceRoot := t.TempDir()
	pkgDir := filepath.Join(workspaceRoot, "pkg", "tools")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatalf("mkdir pkg/tools: %v", err)
	}
	goSrc := `package tools

func SearchTools(query string) []string {
	return []string{query}
}
`
	if err := os.WriteFile(filepath.Join(pkgDir, "search.go"), []byte(goSrc), 0o644); err != nil {
		t.Fatalf("write search.go: %v", err)
	}

	cfg := config.Default()
	cfg.WorkspaceRoot = workspaceRoot
	cfg.ConfigDir = t.TempDir()
	cfg.MainConfigDir = t.TempDir()

	server := New(cfg, stubDetector{tools: []controlplane.Tool{{Type: "go", Name: "Go", Command: "go", Available: true}}})
	defer server.Close()
	if _, err := server.repoGraph.Build(context.Background()); err != nil {
		t.Fatalf("repoGraph.Build: %v", err)
	}
	h := server.Handler()

	// Seed L2 memory referencing search_tools
	factRec := httptest.NewRecorder()
	h.ServeHTTP(factRec, httptest.NewRequest(http.MethodPost, "/api/memory/facts/add", strings.NewReader(`{"title":"SearchToolsTip","content":"search_tools ranks exact symbol matches ahead of substring matches","tags":["tools"]}`)))
	if factRec.Code != http.StatusOK {
		t.Fatalf("seed fact failed: %d %s", factRec.Code, factRec.Body.String())
	}

	tcRec := httptest.NewRecorder()
	h.ServeHTTP(tcRec, httptest.NewRequest(http.MethodGet, "/api/tools/context?toolName=search_tools", nil))
	if tcRec.Code != http.StatusOK {
		t.Fatalf("GET /api/tools/context failed: %d %s", tcRec.Code, tcRec.Body.String())
	}

	var env struct {
		Success bool         `json:"success"`
		Data    ToolsContext `json:"data"`
	}
	if err := json.Unmarshal(tcRec.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal tools context: %v", err)
	}
	if len(env.Data.ToolContext.MatchedPaths) == 0 || env.Data.ToolContext.MatchedPaths[0] != "pkg/tools/search.go" {
		t.Fatalf("expected MatchedPaths=['pkg/tools/search.go'], got %v", env.Data.ToolContext.MatchedPaths)
	}
	if env.Data.ToolContext.ObservationCount < 1 {
		t.Fatalf("expected ObservationCount >= 1, got %d", env.Data.ToolContext.ObservationCount)
	}
	if !strings.Contains(env.Data.ToolContext.Prompt, "Matched paths: pkg/tools/search.go") {
		t.Fatalf("expected Matched paths in prompt, got: %s", env.Data.ToolContext.Prompt)
	}
	if !strings.Contains(env.Data.ToolContext.Prompt, "SearchToolsTip") {
		t.Fatalf("expected L2 memory in prompt, got: %s", env.Data.ToolContext.Prompt)
	}
}
