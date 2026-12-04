package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
)

// Session Replay is the proof surface (demo + audit trail). These tests pin:
// timeline merges all three persisted sources in chronological order,
// kind filters work, and activation reports time-to-first-observation
// honestly (including the zero state).

func newReplayTestServer(t *testing.T) *Server {
	t.Helper()
	t.Setenv("HYPERNEXUS_DISABLE_BG", "1")
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "http://127.0.0.1:1/trpc")
	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.MainConfigDir = t.TempDir()
	srv := New(cfg, stubDetector{})
	t.Cleanup(func() { _ = srv.Close() })
	return srv
}

func TestReplayTimelineMergesSources(t *testing.T) {
	srv := newReplayTestServer(t)
	h := srv.Handler()

	batch := []localAgentMemoryEntryInput{
		{
			Content: "Executed MCP tool demo_tool via kernel (succeeded)",
			Metadata: map[string]any{
				"structuredObservation": map[string]any{
					"title":         "Tool execution: demo_tool (succeeded)",
					"narrative":     "Executed MCP tool demo_tool via kernel (succeeded)",
					"toolName":      "demo_tool",
					"contentHash":   "hash-obs-1",
					"filesModified": []any{"a.go"},
					"filesRead":     []any{"b.go"},
					"recordedAt":    float64(2000),
					"type":          "discovery",
				},
			},
		},
		{
			Content: "User prompt submitted in session",
			Metadata: map[string]any{
				"structuredUserPrompt": map[string]any{
					"content":      "please build the thing",
					"promptNumber": float64(1),
					"recordedAt":   float64(1000),
					"role":         "prompt",
				},
			},
		},
		{
			Content: "session wrap-up",
			Metadata: map[string]any{
				"structuredSessionSummary": map[string]any{
					"sessionId":  "sess-1",
					"status":     "completed",
					"content":    "did the thing",
					"recordedAt": float64(3000),
					"cliType":    "pi-cli",
				},
			},
		},
	}
	if _, err := srv.localAddAgentMemoryEntries(batch, "long_term", "project"); err != nil {
		t.Fatalf("seed: %v", err)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/replay/timeline?limit=10", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("timeline status = %d: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Success bool `json:"success"`
		Data    struct {
			Events []map[string]any `json:"events"`
			Total  int              `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("timeline json: %v", err)
	}
	if !body.Success || body.Data.Total != 3 {
		t.Fatalf("timeline total = %d (want 3), success=%v", body.Data.Total, body.Success)
	}
	// Descending by ts: summary(3000) -> tool(2000) -> prompt(1000)
	kinds := []string{body.Data.Events[0]["kind"].(string), body.Data.Events[1]["kind"].(string), body.Data.Events[2]["kind"].(string)}
	want := "session_summary,tool_call,user_prompt"
	got := strings.Join(kinds, ",")
	if got != want {
		t.Fatalf("event order = %s, want %s", got, want)
	}
	if body.Data.Events[1]["tool"] != "demo_tool" {
		t.Fatalf("tool name = %v, want demo_tool", body.Data.Events[1]["tool"])
	}
	if body.Data.Events[1]["success"] != true {
		t.Fatalf("tool success = %v, want true", body.Data.Events[1]["success"])
	}

	// Kind filter
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/replay/timeline?kind=tool_call", nil))
	var filtered struct {
		Data struct {
			Events []map[string]any `json:"events"`
			Total  int              `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &filtered); err != nil {
		t.Fatalf("filter json: %v", err)
	}
	if filtered.Data.Total != 1 || filtered.Data.Events[0]["kind"] != "tool_call" {
		t.Fatalf("kind filter total = %d events=%v", filtered.Data.Total, filtered.Data.Events)
	}

	// Activation: time-to-first-observation = 2000 - 1000
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, "/api/replay/activation", nil))
	var act struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec3.Body.Bytes(), &act); err != nil {
		t.Fatalf("activation json: %v", err)
	}
	if act.Data["captured"] != true {
		t.Fatalf("captured = %v, want true", act.Data["captured"])
	}
	if ttfo, _ := act.Data["timeToFirstObservationMs"].(float64); ttfo != 1000 {
		t.Fatalf("timeToFirstObservationMs = %v, want 1000", act.Data["timeToFirstObservationMs"])
	}
	if act.Data["observationCount"].(float64) != 1 || act.Data["userPromptCount"].(float64) != 1 || act.Data["sessionSummaryCount"].(float64) != 1 {
		t.Fatalf("counts = %v", act.Data)
	}
}

func TestReplayActivationZeroStateIsHonest(t *testing.T) {
	srv := newReplayTestServer(t)
	h := srv.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/replay/activation", nil))
	var act struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &act); err != nil {
		t.Fatalf("activation json: %v", err)
	}
	if act.Data["captured"] != false {
		t.Fatalf("captured = %v, want false on empty store", act.Data["captured"])
	}
	if act.Data["observationCount"].(float64) != 0 {
		t.Fatalf("observationCount = %v, want 0", act.Data["observationCount"])
	}
	if act.Data["timeToFirstObservationMs"] != nil {
		t.Fatalf("timeToFirstObservationMs = %v, want nil when nothing captured", act.Data["timeToFirstObservationMs"])
	}
}
