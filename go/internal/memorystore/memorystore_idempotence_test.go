package memorystore

// Write-side idempotence (2026-12-08): AddMemory used to time-mint
// mem-<unixnano> ids, so the same fact stored twice forked two physical rows
// (surfacing as duplicate search hits). With content-addressed ids
// (controlplane.DeriveMemID) the second store upserts the first row.
//
// The Manager is built as a literal, not via NewManager: NewManager boots the
// sleep-cycle engine + L3 cold-archive handle, which stay open past test end
// and break TempDir cleanup on Windows (file locks). The write path under
// test touches only vs and enc, so the literal is the honest harness.

import (
	"path/filepath"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
)

func TestAddMemory_SameContentSingleRow(t *testing.T) {
	vs, err := NewVectorStore(filepath.Join(t.TempDir(), "vault.db"))
	if err != nil {
		t.Fatalf("NewVectorStore: %v", err)
	}
	t.Cleanup(func() { _ = vs.Close() })

	m := &Manager{vs: vs}

	m.AddMemory("idempotent fact stored twice")
	m.AddMemory("idempotent fact stored twice")

	var n int
	if err := vs.DB().QueryRow(`SELECT COUNT(*) FROM l2_vault`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 1 {
		t.Fatalf("same content created %d rows, want 1 (write-side idempotence)", n)
	}
	// And the surviving id IS the content-addressed contract id.
	var id string
	if err := vs.DB().QueryRow(`SELECT id FROM l2_vault`).Scan(&id); err != nil {
		t.Fatalf("select id: %v", err)
	}
	if want := controlplane.DeriveMemID("idempotent fact stored twice"); id != want {
		t.Fatalf("id=%q, want content-addressed %q", id, want)
	}
	// Distinct content still lands separately — dedup must not over-collapse.
	m.AddMemory("a genuinely different fact")
	if err := vs.DB().QueryRow(`SELECT COUNT(*) FROM l2_vault`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 2 {
		t.Fatalf("distinct content rows=%d, want 2", n)
	}
}
