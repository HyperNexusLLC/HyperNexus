package httpapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/enclave"
)

func newEnclaveTestServer(t *testing.T) (*Server, *enclave.Vault) {
	t.Helper()
	// Not t.TempDir: the SQLite file can outlive the test on Windows while
	// pooled connections drain, which fails TempDir cleanup spuriously.
	dir, err := os.MkdirTemp("", "enclave-mw-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	vault, err := enclave.New(filepath.Join(dir, "test.db"), dir)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/probe", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"success": true})
	})
	server := &Server{
		cfg:          config.Config{WorkspaceRoot: dir, ConfigDir: dir},
		mux:          mux,
		enclaveVault: vault,
	}
	return server, vault
}

func TestEnclaveAuthMiddlewareAuditModeRecordsCapabilityUse(t *testing.T) {
	server, vault := newEnclaveTestServer(t)
	if _, err := vault.CreateTenant("acme", "Acme", "core"); err != nil {
		t.Fatal(err)
	}
	_, token, err := vault.IssueCapability("acme", []string{"read"}, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	handler := server.Handler()

	req := httptest.NewRequest(http.MethodGet, "/api/probe", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("audit-mode request status = %d, want 200", rec.Code)
	}
	caps, err := vault.ListCapabilities("acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(caps) != 1 || caps[0].Uses != 1 {
		t.Fatalf("capability uses = %+v, want 1 consumed use", caps)
	}

	// Second use exceeds maxUses=1: audit mode still serves (200) but the
	// capability validation fails, which is what enforce mode would 401.
	req2 := httptest.NewRequest(http.MethodGet, "/api/probe", nil)
	req2.Header.Set("Authorization", "Bearer "+token)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("audit-mode exhausted-token status = %d, want 200", rec2.Code)
	}
}

func TestEnclaveAuthMiddlewareEnforceMode(t *testing.T) {
	t.Setenv("HYPERNEXUS_API_AUTH", "enforce")
	server, vault := newEnclaveTestServer(t)
	if _, err := vault.CreateTenant("acme", "Acme", "core"); err != nil {
		t.Fatal(err)
	}
	_, plaintext, err := vault.IssueKey("acme", "ci", []string{"read"})
	if err != nil {
		t.Fatal(err)
	}
	handler := server.enclaveAuthMiddleware(server.mux)

	anon := httptest.NewRecorder()
	handler.ServeHTTP(anon, httptest.NewRequest(http.MethodGet, "/api/probe", nil))
	if anon.Code != http.StatusUnauthorized {
		t.Fatalf("enforce anon status = %d, want 401", anon.Code)
	}

	authed := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/probe", nil)
	req.Header.Set("X-API-Key", plaintext)
	handler.ServeHTTP(authed, req)
	if authed.Code != http.StatusOK {
		t.Fatalf("enforce authed status = %d, want 200", authed.Code)
	}

	// A read-scoped key must not satisfy a write request.
	writeReq := httptest.NewRecorder()
	post := httptest.NewRequest(http.MethodPost, "/api/probe", nil)
	post.Header.Set("X-API-Key", plaintext)
	handler.ServeHTTP(writeReq, post)
	if writeReq.Code != http.StatusUnauthorized {
		t.Fatalf("enforce read-key write status = %d, want 401", writeReq.Code)
	}
}
