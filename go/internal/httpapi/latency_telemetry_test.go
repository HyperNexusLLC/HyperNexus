package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/memorystore"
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

func TestPreindexedAgentMemorySearchAndIncrementalWrite(t *testing.T) {
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "")
	t.Setenv("HYPERNEXUS_DISABLE_BG", "1")

	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.MainConfigDir = t.TempDir()

	srv := New(cfg, stubDetector{})
	defer srv.Close()
	h := srv.Handler()

	// Warm the bundled ONNX embedder so the search timing below measures the
	// steady-state agent-memory path, not the ~1s first-call model load. Safe
	// in CI too: PreloadEmbedder is a no-op when model.onnx is absent.
	memorystore.PreloadEmbedder()

	// Seed 5,000 agent memory entries in a single batch write.
	batch := make([]localAgentMemoryEntryInput, 5000)
	for i := range batch {
		batch[i] = localAgentMemoryEntryInput{
			Content: fmt.Sprintf("bulk record %d with background noise text", i),
			Metadata: map[string]any{
				"title":  fmt.Sprintf("Title %d", i),
				"tags":   []string{"bulk", fmt.Sprintf("bucket-%d", i%20)},
				"source": "bench",
			},
		}
	}
	batch[4321] = localAgentMemoryEntryInput{
		Content: "needle-v1-0-78-superfast-search target payload",
		Metadata: map[string]any{
			"title":  "NeedleRecordTitle",
			"tags":   []string{"v1.0.78", "perf-verified"},
			"source": "unit-test",
		},
	}
	if _, err := srv.localAddAgentMemoryEntries(batch, "working", "project"); err != nil {
		t.Fatalf("localAddAgentMemoryEntries: %v", err)
	}

	// Search via /api/memory/search must find the needle in <250ms without cloning
	// 5,000 maps. Perf-budget technique: take the MINIMUM of 5 attempts. Load
	// spikes inflate worst-case latency, never best-case — so min-of-N measures
	// the machinery under test while staying robust to this box running many
	// concurrent agent processes. A real regression (cloning 5k maps) never
	// lands under budget regardless of attempts.
	var searchDur time.Duration
	var searchRec *httptest.ResponseRecorder
	best := time.Duration(1<<63 - 1)
	for attempt := 1; attempt <= 5; attempt++ {
		t0 := time.Now()
		searchRec = httptest.NewRecorder()
		h.ServeHTTP(searchRec, httptest.NewRequest(http.MethodGet, "/api/memory/search?query=needle-v1-0-78-superfast-search+perf-verified&limit=5", nil))
		searchDur = time.Since(t0)
		if searchRec.Code != http.StatusOK || !strings.Contains(searchRec.Body.String(), "NeedleRecordTitle") {
			t.Fatalf("/api/memory/search failed (%d): %s", searchRec.Code, searchRec.Body.String())
		}
		if searchDur < best {
			best = searchDur
		}
		if best <= 250*time.Millisecond {
			break
		}
		t.Logf("search attempt %d took %v (over 250ms budget), retrying", attempt, searchDur)
	}
	if best > 250*time.Millisecond {
		t.Fatalf("expected pre-indexed /api/memory/search <250ms over 5k records (best of 5), best was %v (real regression, not load)", best)
	}

	// Append 1 new fact via /api/memory/facts/add (reusing rawJSON on the 5,000 existing records) and verify search finds it immediately.
	tWrite := time.Now()
	addReq := httptest.NewRequest(http.MethodPost, "/api/memory/facts/add", strings.NewReader(`{"title":"IncrementalWrite78","content":"incremental-rawjson-append-v78","tags":["v1.0.78"]}`))
	addReq.Header.Set("Content-Type", "application/json")
	addRec := httptest.NewRecorder()
	h.ServeHTTP(addRec, addReq)
	writeDur := time.Since(tWrite)
	if addRec.Code != http.StatusOK {
		t.Fatalf("facts/add failed (%d): %s", addRec.Code, addRec.Body.String())
	}
	t.Logf("5k-record search=%v, incremental append=%v", searchDur, writeDur)

	search2 := httptest.NewRecorder()
	h.ServeHTTP(search2, httptest.NewRequest(http.MethodGet, "/api/memory/search?query=incremental-rawjson-append-v78&limit=5", nil))
	if search2.Code != http.StatusOK || !strings.Contains(search2.Body.String(), "IncrementalWrite78") {
		t.Fatalf("expected IncrementalWrite78 in /api/memory/search, got %d: %s", search2.Code, search2.Body.String())
	}
}
