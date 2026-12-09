package httpapi

// Transport-layer tests for /api/memory/export + /api/memory/import
// (MEMORY_PORTABILITY.md §8.4). The core's six acceptance tests own the
// format and merge semantics; these pin only the HTTP contract: NDJSON
// download headers, idempotent POST, 207-on-rejection, and the fail-closed
// 503 when the vault never opened.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/memorystore"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/tools"
)

// withTestVault swaps the package global the handlers read (server.go wires
// the real one at boot) and restores it — the nil-swallow upstream means the
// nil case is part of the contract, hence the explicit restore.
func withTestVault(t *testing.T, path string) {
	t.Helper()
	prev := tools.GlobalVectorStore
	t.Cleanup(func() { tools.GlobalVectorStore = prev })
	vs, err := memorystore.NewVectorStore(path)
	if err != nil {
		t.Fatalf("NewVectorStore: %v", err)
	}
	t.Cleanup(func() { _ = vs.Close() })
	tools.GlobalVectorStore = vs
}

func TestMemoryExportHTTP_ServesNDJSON(t *testing.T) {
	withTestVault(t, filepath.Join(t.TempDir(), "vault.db"))
	if err := tools.GlobalVectorStore.Commit(context.Background(), controlplane.L2VaultRecord{
		ID: "h1", Type: controlplane.MemoryType("working"), Kind: "fact",
		Content: "http export fact",
	}); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	rec := httptest.NewRecorder()
	(&Server{}).handlePortabilityExport(rec, httptest.NewRequest(http.MethodGet, "/api/memory/portability/export", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "ndjson") {
		t.Fatalf("content-type=%q, want ndjson", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") {
		t.Fatalf("content-disposition=%q, want attachment", cd)
	}
	if !strings.Contains(rec.Body.String(), `"schema":"hn-memory-export/1"`) {
		t.Fatalf("missing manifest line: %s", rec.Body.String())
	}
}

func TestMemoryImportHTTP_IdempotentAndLoud(t *testing.T) {
	withTestVault(t, filepath.Join(t.TempDir(), "vault.db"))
	if err := tools.GlobalVectorStore.Commit(context.Background(), controlplane.L2VaultRecord{
		ID: "h2", Type: controlplane.MemoryType("working"), Kind: "fact",
		Content: "http import fact",
	}); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	export := httptest.NewRecorder()
	(&Server{}).handlePortabilityExport(export, httptest.NewRequest(http.MethodGet, "/api/memory/portability/export", nil))
	body := export.Body.String()

	// Fresh vault for the import leg.
	withTestVault(t, filepath.Join(t.TempDir(), "dst.db"))
	req := httptest.NewRequest(http.MethodPost, "/api/memory/import", strings.NewReader(body))
	rec := httptest.NewRecorder()
	(&Server{}).handlePortabilityImport(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("import status=%d body=%s, want 200", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"inserted":1`) {
		t.Fatalf("import result=%s, want inserted:1", rec.Body.String())
	}

	// Re-import: the byte-level no-op contract (spec §5).
	rec2 := httptest.NewRecorder()
	(&Server{}).handlePortabilityImport(rec2, httptest.NewRequest(http.MethodPost, "/api/memory/portability/import", strings.NewReader(body)))
	if rec2.Code != http.StatusOK || !strings.Contains(rec2.Body.String(), `"inserted":0`) {
		t.Fatalf("re-import status=%d body=%s, want 200 + inserted:0", rec2.Code, rec2.Body.String())
	}

	// Same id, different content: 207 + rejected, never a silent overwrite.
	malformed := `{"schema":"hn-memory-export/1","exported_at":"2026-12-08T00:00:00Z","source":"t","counts":{"move":1},"redaction":"applied"}
{"id":"h2","content":"totally different content"}
`
	rec3 := httptest.NewRecorder()
	(&Server{}).handlePortabilityImport(rec3, httptest.NewRequest(http.MethodPost, "/api/memory/portability/import", strings.NewReader(malformed)))
	if rec3.Code != http.StatusMultiStatus || !strings.Contains(rec3.Body.String(), `"rejected":1`) {
		t.Fatalf("malformed import status=%d body=%s, want 207 + rejected:1", rec3.Code, rec3.Body.String())
	}
}

func TestMemoryPortabilityHTTP_VaultUnavailableFailsClosed(t *testing.T) {
	prev := tools.GlobalVectorStore
	tools.GlobalVectorStore = nil
	t.Cleanup(func() { tools.GlobalVectorStore = prev })

	for _, h := range []http.HandlerFunc{
		(&Server{}).handlePortabilityExport,
		(&Server{}).handlePortabilityImport,
	} {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodGet, "/api/memory/portability/export", nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("nil vault status=%d, want 503", rec.Code)
		}
	}
}
