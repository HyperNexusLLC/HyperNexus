package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
)

func TestLatencyTelemetryAndPostWriteCacheHit(t *testing.T) {
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "http://127.0.0.1:1/trpc")
	t.Setenv("HYPERNEXUS_DISABLE_BG", "1")

	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.MainConfigDir = t.TempDir()

	srv := New(cfg, stubDetector{})
	defer srv.Close()
	h := srv.Handler()

	// 1. Write via /api/memory/facts/add — localWriteAgentMemories must populate agentMemoryCache immediately.
	addReq := httptest.NewRequest(http.MethodPost, "/api/memory/facts/add", strings.NewReader(`{"title":"CacheProbe","content":"post-write cache hit verification","tags":["v1.0.75"]}`))
	addReq.Header.Set("Content-Type", "application/json")
	addRec := httptest.NewRecorder()
	h.ServeHTTP(addRec, addReq)
	if addRec.Code != http.StatusOK {
		t.Fatalf("facts/add expected 200, got %d: %s", addRec.Code, addRec.Body.String())
	}

	before := AgentMemoryCacheStats()
	missesBefore, _ := before["misses"].(uint64)
	hitsBefore, _ := before["hits"].(uint64)

	// 2. Immediate /api/agent-memory/stats must hit in-memory memories.json cache (0 additional misses)
	//    and return caches + latency telemetry alongside total/working/session/longTerm.
	statsRec := httptest.NewRecorder()
	h.ServeHTTP(statsRec, httptest.NewRequest(http.MethodGet, "/api/agent-memory/stats", nil))
	if statsRec.Code != http.StatusOK {
		t.Fatalf("stats expected 200, got %d: %s", statsRec.Code, statsRec.Body.String())
	}

	after := AgentMemoryCacheStats()
	missesAfter, _ := after["misses"].(uint64)
	hitsAfter, _ := after["hits"].(uint64)
	if missesAfter != missesBefore || hitsAfter <= hitsBefore {
		t.Fatalf("expected post-write cache hit without miss (before=%+v after=%+v)", before, after)
	}

	var statsEnv struct {
		Success bool           `json:"success"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(statsRec.Body.Bytes(), &statsEnv); err != nil {
		t.Fatalf("unmarshal stats: %v", err)
	}
	if _, ok := statsEnv.Data["caches"].(map[string]any); !ok {
		t.Fatalf("expected data.caches map in /api/agent-memory/stats: %+v", statsEnv.Data)
	}
	if _, ok := statsEnv.Data["latency"].(map[string]any); !ok {
		t.Fatalf("expected data.latency map in /api/agent-memory/stats: %+v", statsEnv.Data)
	}

	// 3. /api/observability/latency reports route histograms including POST /api/memory/facts/add.
	latRec := httptest.NewRecorder()
	h.ServeHTTP(latRec, httptest.NewRequest(http.MethodGet, "/api/observability/latency?limit=20", nil))
	if latRec.Code != http.StatusOK {
		t.Fatalf("latency endpoint expected 200, got %d: %s", latRec.Code, latRec.Body.String())
	}
	if !strings.Contains(latRec.Body.String(), "POST /api/memory/facts/add") {
		t.Fatalf("expected POST /api/memory/facts/add in latency histogram: %s", latRec.Body.String())
	}

	// 4. POST /api/memory/add unwraps pi-style JSON content and indexes into L2 FTS5.
	piWrapped := `{"content":"{\"content\":\"pi-durable-fact-v75\",\"tags\":[\"project:hypernexus\"],\"category\":\"decision\"}"}`
	memAddReq := httptest.NewRequest(http.MethodPost, "/api/memory/add", strings.NewReader(piWrapped))
	memAddReq.Header.Set("Content-Type", "application/json")
	memAddRec := httptest.NewRecorder()
	h.ServeHTTP(memAddRec, memAddReq)
	if memAddRec.Code != http.StatusCreated {
		t.Fatalf("/api/memory/add expected 201, got %d: %s", memAddRec.Code, memAddRec.Body.String())
	}

	ftsRec := httptest.NewRecorder()
	h.ServeHTTP(ftsRec, httptest.NewRequest(http.MethodGet, "/api/memory/fts-search?q=pi-durable-fact-v75&limit=5", nil))
	if ftsRec.Code != http.StatusOK || !strings.Contains(ftsRec.Body.String(), "pi-durable-fact-v75") {
		t.Fatalf("expected pi-durable-fact-v75 in FTS5 after /api/memory/add, got %d: %s", ftsRec.Code, ftsRec.Body.String())
	}
}
