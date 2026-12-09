package httpapi

// Regression tests for the tRPC in-memory cache (handleTRPC).
//
// Bug caught 2026-12-06: the cache key for BATCH calls was built from the
// batch slot index ("proc:0"), not the caller's input. A batch containing
// mcp.searchTools{query:"memory"} at slot 0 poisoned the next batch's
// mcp.searchTools{query:"billing"} — for the whole TTL the second caller got
// the first caller's search results, silently. The key is now a canonical
// serialization of the unwrapped input map (json.Marshal sorts map keys).
//
// These tests exercise the REAL batch dispatch path (batch=1, inputs keyed
// "0"), not just getCompatRoute: the bug lived in handleTRPC.

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func newCacheProbeServer(hits *int) *Server {
	m := http.NewServeMux()
	m.HandleFunc("/api/mcp/tools/search", func(w http.ResponseWriter, r *http.Request) {
		*hits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"query":"` + r.URL.Query().Get("query") + `"}}`))
	})
	return &Server{mux: m}
}

// callBatchSearch issues one batch-mode tRPC GET for mcp.searchTools.
func callBatchSearch(t *testing.T, s *Server, query string) string {
	t.Helper()
	input := url.QueryEscape(`{"0":{"json":{"query":"` + query + `"}}}`)
	req := httptest.NewRequest(http.MethodGet, "/trpc/mcp.searchTools?batch=1&input="+input, nil)
	rec := httptest.NewRecorder()
	s.handleTRPC(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("handleTRPC status = %d, want 200", rec.Code)
	}
	return rec.Body.String()
}

// TestTRPCCacheKeyedByInputNotBatchPosition pins the collision fix: two
// different inputs at the same batch slot must NOT share a cache entry.
func TestTRPCCacheKeyedByInputNotBatchPosition(t *testing.T) {
	hits := 0
	s := newCacheProbeServer(&hits)

	first := callBatchSearch(t, s, "memory")
	second := callBatchSearch(t, s, "billing")

	if strings.Contains(second, "memory") {
		t.Fatalf("cache served the other input's result (collision): %s", second)
	}
	if !strings.Contains(second, "billing") {
		t.Fatalf("expected own result, got: %s", second)
	}
	if hits != 2 {
		t.Fatalf("backing handler hits = %d, want 2 (distinct inputs must both be served)", hits)
	}
	_ = first
}

// TestTRPCCacheStillHitsForIdenticalInput guards the other half of the fix:
// keying by input must not accidentally disable caching.
func TestTRPCCacheStillHitsForIdenticalInput(t *testing.T) {
	hits := 0
	s := newCacheProbeServer(&hits)

	first := callBatchSearch(t, s, "same-query")
	second := callBatchSearch(t, s, "same-query")

	if first != second {
		t.Fatalf("identical inputs returned different payloads:\n%s\n%s", first, second)
	}
	if hits != 1 {
		t.Fatalf("backing handler hits = %d, want 1 (second call must be a cache hit)", hits)
	}
}
