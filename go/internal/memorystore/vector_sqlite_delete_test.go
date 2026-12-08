package memorystore

import (
	"context"
	"path/filepath"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
)

// TestDeleteMemory_InvalidatesSearchProjection pins e2e audit 2026-12-08 F3:
// a deleted memory must stop being searchable. DeleteMemory used to clean
// l2_memory_fts + l2_vault + vec but the live audit still found 10/10
// zombies in fts-search; whatever the addressing cause, the projection
// contract is: after DeleteMemory returns nil, NO search surface may still
// match the row. We pin all three tables directly.
func TestDeleteMemory_InvalidatesSearchProjection(t *testing.T) {
	vs, err := NewVectorStore(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatalf("NewVectorStore: %v", err)
	}
	t.Cleanup(func() { _ = vs.Close() })

	ctx := context.Background()
	id := "mem-del-probe-1"
	if err := vs.Commit(ctx, controlplane.L2VaultRecord{
		ID:      id,
		Type:    controlplane.MemoryType("working"), // CHECK-constrained enum
		Content: "del-probe zombie token xylophone42 must not survive deletion",
		Kind:    "fact",
	}); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	assertCount := func(table, keyCol string, want int64) {
		t.Helper()
		var n int64
		q := `SELECT COUNT(*) FROM ` + table + ` WHERE ` + keyCol + ` = ?`
		if err := vs.DB().QueryRowContext(ctx, q, id).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if n != want {
			t.Fatalf("%s rows for %s = %d, want %d", table, id, n, want)
		}
	}

	// Write path must populate every search projection (trigger-maintained).
	assertCount("l2_vault", "id", 1)
	assertCount("l2_vault_fts", "id", 1)
	assertCount("l2_memory_fts", "memory_id", 1)

	if err := vs.DeleteMemory(ctx, id); err != nil {
		t.Fatalf("DeleteMemory: %v", err)
	}

	// THE contract: every projection dies with the record.
	assertCount("l2_vault", "id", 0)
	assertCount("l2_vault_fts", "id", 0)
	assertCount("l2_memory_fts", "memory_id", 0)
	assertCount("vec_l2_vault", "id", 0)
}
