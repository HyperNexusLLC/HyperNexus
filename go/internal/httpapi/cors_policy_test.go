package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
)

// The CORS origin policy must live in corsMiddleware (loopback + extension
// origins only) and MUST be identical on Handler() and ListenAndServe().
// Regression guards for two defects: handlers emitting wildcard
// Access-Control-Allow-Origin (which replaced the middleware allowlist), and
// Handler() diverging from the live serving chain (test-only behavior).

func newCORSTestServer(t *testing.T) *Server {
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

func TestCORSPolicyLoopbackOnly(t *testing.T) {
	srv := newCORSTestServer(t)
	h := srv.Handler()

	t.Run("loopback origin is echoed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		req.Header.Set("Origin", "http://localhost:7779")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:7779" {
			t.Fatalf("loopback origin: ACAO = %q, want echoed origin", got)
		}
	})

	t.Run("foreign origin gets no ACAO and never a wildcard", func(t *testing.T) {
		// NOTE: avoid the streaming /api/sse handler here — its event loop blocks
		// until the request context is cancelled, which never happens under
		// httptest. The non-streaming /api/sse/message covers the SSE family.
		for _, target := range []string{"/health", "/trpc/mcp.getStatus", "/api/sse/message"} {
			req := httptest.NewRequest(http.MethodGet, target, nil)
			req.Header.Set("Origin", "https://evil.example")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Fatalf("%s foreign origin: ACAO = %q, want empty (no wildcard)", target, got)
			}
		}
	})

	t.Run("preflight allows trpc-accept header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/trpc/mcp.getStatus", nil)
		req.Header.Set("Origin", "http://127.0.0.1:7779")
		req.Header.Set("Access-Control-Request-Headers", "trpc-accept")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("preflight status = %d, want %d", rec.Code, http.StatusNoContent)
		}
		if ah := rec.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(ah, "trpc-accept") {
			t.Fatalf("Allow-Headers = %q, want to contain trpc-accept", ah)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://127.0.0.1:7779" {
			t.Fatalf("preflight ACAO = %q, want echoed loopback origin", got)
		}
	})
}

// Handler() must be the same chain as ListenAndServe(): CORS middleware and
// panic recovery included (both were previously live-only).
func TestHandlerChainMatchesLiveServeChain(t *testing.T) {
	srv := newCORSTestServer(t)

	// Panic recovery through Handler(): register a panicking route on the mux.
	srv.mux.HandleFunc("/api/chain-parity-panic", func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		m["boom"] = 1 // deliberate nil-map panic
	})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/chain-parity-panic", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("panicking route through Handler(): status = %d, want 500 (recoverMiddleware must be in the chain)", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "internal handler panic recovered") {
		t.Fatalf("recovery body = %q, want structured recovery error", rec.Body.String())
	}

	// CORS middleware through Handler() (would fail if the chain regressed).
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/health", nil)
	req2.Header.Set("Origin", "http://127.0.0.1:7779")
	srv.Handler().ServeHTTP(rec2, req2)
	if got := rec2.Header().Get("Access-Control-Allow-Origin"); got != "http://127.0.0.1:7779" {
		t.Fatalf("Handler() ACAO = %q, want loopback echo (corsMiddleware must be in the chain)", got)
	}
}
