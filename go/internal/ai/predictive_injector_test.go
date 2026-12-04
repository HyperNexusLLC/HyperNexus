package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPredictToolsCircuitBreakerAndLexicalFallback(t *testing.T) {
	// Point to a closed port so first call trips cooldown and falls back to lexical ranking.
	t.Setenv("HYPERNEXUS_PREDICT_LLM_URL", "http://127.0.0.1:1/v1/chat/completions")

	tools := []string{
		"echo",
		"hello_world",
		"search_memory",
		"memory_fts_search",
		"add_memory",
		"repograph_search",
		"repograph_find_references",
		"session_bus",
		"harness_doctor",
		"apply_search_replace",
	}

	got, err := PredictTools(context.Background(), "recall memory facts and find symbol references in code", tools)
	if err != nil {
		t.Fatalf("expected nil error on lexical fallback, got %v", err)
	}
	if len(got) == 0 {
		t.Fatalf("expected non-empty lexical tool predictions")
	}

	// Second call must hit the 60s cooldown and finish in <5ms (zero network dial).
	start := time.Now()
	got2, err := PredictTools(context.Background(), "coordinate swarm workers over session bus", tools)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("expected nil error on cached cooldown fallback, got %v", err)
	}
	if elapsed > 20*time.Millisecond {
		t.Fatalf("expected <20ms with active cooldown, took %v", elapsed)
	}
	foundBus := false
	for _, name := range got2 {
		if name == "session_bus" {
			foundBus = true
			break
		}
	}
	if !foundBus {
		t.Fatalf("expected session_bus in lexical predictions, got %v", got2)
	}
}

func TestPredictToolsUsesConfiguredEndpointWhenHealthy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": `["repograph_search", "read_file"]`}},
			},
		})
	}))
	defer srv.Close()

	t.Setenv("HYPERNEXUS_PREDICT_LLM_URL", srv.URL)
	got, err := PredictTools(context.Background(), "inspect symbols", []string{"repograph_search", "read_file", "echo"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 || got[0] != "repograph_search" || got[1] != "read_file" {
		t.Fatalf("unexpected LLM prediction result: %v", got)
	}
}

func TestPredictToolsDefaultOfflinePortsNeverStallForeground(t *testing.T) {
	t.Setenv("HYPERNEXUS_PREDICT_LLM_URL", "")
	// Simulate an expired probe window >60s after boot so foreground call exercises refresh path.
	defaultPredictLastProbeNano.Store(time.Now().Add(-5 * time.Minute).UnixNano())
	for _, ep := range defaultPredictEndpoints {
		defaultPredictVerified.Store(ep, false)
		predictUnreachableUntil.Delete(ep)
	}

	start := time.Now()
	got, err := PredictTools(context.Background(), "resume imported session transcript and check latency", []string{
		"session_context", "imported_sessions", "observability_summary", "echo",
	})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if elapsed > 20*time.Millisecond {
		t.Fatalf("foreground PredictTools stalled %v on unconfigured default ports (expected <20ms)", elapsed)
	}
	if len(got) == 0 {
		t.Fatalf("expected lexical predictions on unconfigured default ports")
	}
}
