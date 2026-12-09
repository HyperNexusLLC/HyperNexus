package main

// Smoke coverage for the export/import CLI layer (spec §8.3). The portability
// CORE is acceptance-tested under -tags portability in internal/httpapi; what
// needs pinning HERE is only the glue: flag parsing, vault resolution, file
// I/O, and the exit-code contract (2 = partial, records rejected).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"context"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/memorystore"
)

func TestExportImportCLI_RoundTrip(t *testing.T) {
	srcDB := filepath.Join(t.TempDir(), "src.db")
	vs, err := memorystore.NewVectorStore(srcDB)
	if err != nil {
		t.Fatalf("NewVectorStore: %v", err)
	}
	if err := vs.Commit(context.Background(), controlplane.L2VaultRecord{
		ID: "cli1", Type: controlplane.MemoryType("working"), Kind: "fact",
		Content: "cli round trip fact",
	}); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	_ = vs.Close()

	out := filepath.Join(t.TempDir(), "out.ndjson")
	if code := runExport([]string{"--out", out, "--db", srcDB}); code != 0 {
		t.Fatalf("runExport exit=%d, want 0", code)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("export file: %v", err)
	}
	if !strings.Contains(string(data), `"schema":"hn-memory-export/1"`) {
		t.Fatalf("export missing manifest line: %s", data)
	}
	if !strings.Contains(string(data), "cli round trip fact") {
		t.Fatalf("export missing the seeded fact")
	}

	dstDB := filepath.Join(t.TempDir(), "dst.db")
	// flags before the file — Go's flag stdlib stops parsing at the first
	// positional (the gotcha this test itself fell into on first run).
	if code := runImport([]string{"--db", dstDB, out}); code != 0 {
		t.Fatalf("runImport exit=%d, want 0", code)
	}
	// Second import of the same file must be a clean no-op (exit 0, not 2).
	if code := runImport([]string{"--db", dstDB, out}); code != 0 {
		t.Fatalf("re-import exit=%d, want 0 (idempotent)", code)
	}

	dst, err := memorystore.NewVectorStore(dstDB)
	if err != nil {
		t.Fatalf("open dst: %v", err)
	}
	defer dst.Close()
	var n int
	if err := dst.DB().QueryRow(`SELECT COUNT(*) FROM l2_vault`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 1 {
		t.Fatalf("dst rows=%d, want 1", n)
	}
}

func TestImportCLI_RejectsMalformedLoudly(t *testing.T) {
	// Same id, different content: the importer must reject, never pick a
	// winner (spec §5) — and the CLI must surface it as exit code 2.
	bad := filepath.Join(t.TempDir(), "bad.ndjson")
	body := `{"schema":"hn-memory-export/1","exported_at":"2026-12-08T00:00:00Z","source":"t","counts":{"move":2},"redaction":"applied"}
{"id":"x1","content":"first content here"}
{"id":"x1","content":"second different content"}
`
	if err := os.WriteFile(bad, []byte(body), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	dstDB := filepath.Join(t.TempDir(), "dst.db")
	if code := runImport([]string{"--db", dstDB, bad}); code != 2 {
		t.Fatalf("runImport exit=%d, want 2 (partial: rejected records)", code)
	}
}
