package memorystore

import (
	"context"
	"runtime"
	"testing"
	"time"

	controlplane "gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
)

// TestVecCacheWarmAndTelemetry covers the 2026-12-07 cold-start fix. Before
// it, the first semantic query after boot paid the full matrix lazy-load and
// tripped the addon's ~8s timeout ("HTTP 0 ... Retry"); Warm() must pre-load
// the matrix at startup instead. Also pins the telemetry honesty fix: "rows"
// is the cache's matrix size while storeRows/vaultRows are the on-disk truth
// (39,855 stored vs 0 cached read like a dead store before this change).
func TestVecCacheWarmAndTelemetry(t *testing.T) {
	store, err := NewVectorStore(t.TempDir() + "/memory.db")
	if err != nil {
		t.Fatalf("NewVectorStore: %v", err)
	}
	defer store.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Type is the CHECK-constrained memory_type column ('working'/'long_term'/
	// 'archive') — an empty value fails the insert (found the hard way,
	// 2026-12-07).
	rec := controlplane.L2VaultRecord{
		ID:         "warm-test-1",
		Type:       "long_term",
		Kind:       "fact",
		Content:    "warm-up record",
		Importance: 0.5,
	}
	if err := store.Commit(ctx, rec); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	telem := store.VecCacheTelemetry()
	// vaultRows is deterministic (the record is committed); storeRows depends
	// on whether an embedder produced a vector (absent model = 0, honest).
	if v, _ := telem["vaultRows"].(int); v != 1 {
		t.Fatalf("vaultRows = %v, want 1", telem["vaultRows"])
	}
	if _, ok := telem["storeRows"].(int); !ok {
		t.Fatalf("storeRows missing from telemetry: %v", telem)
	}

	if err := store.Warm(ctx); err != nil {
		t.Fatalf("Warm: %v", err)
	}
	telem = store.VecCacheTelemetry()
	if telem["loaded"] != true {
		t.Fatalf("loaded = %v after Warm, want true", telem["loaded"])
	}
	// Cache rows mirror store rows when the embedder is present; without a
	// model the vector row never lands and 0 cache rows is the honest state.
	if s, _ := telem["storeRows"].(int); s == 1 {
		if rows, _ := telem["rows"].(int); rows != 1 {
			t.Fatalf("cache rows = %v after Warm, want 1 (storeRows=1)", telem["rows"])
		}
	}

	// Warm is idempotent and must not error on a fresh cache.
	if err := store.Warm(ctx); err != nil {
		t.Fatalf("second Warm: %v", err)
	}
}

// warmTestSink keeps hook allocations observable across GC safepoints.
var warmTestSink []byte

// TestWarmMemorySafeWithSlowHook runs the warm path under a slow, GC-churning
// hook (the warmHook test seam on ensureVecCacheLocked) and asserts
// process-level invariants: no goroutine leak across repeated warms and
// deterministic hook accounting.
//
// TEST SCOPE ONLY. This exercises the VectorStore inside the go-test binary,
// never the running kernel process — a prior hand-run of a similar check
// against the live kernel process killed it outright (exit 0xc000013a).
func TestWarmMemorySafeWithSlowHook(t *testing.T) {
	store, err := NewVectorStore(t.TempDir() + "/memory.db")
	if err != nil {
		t.Fatalf("NewVectorStore: %v", err)
	}
	defer store.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	hookCalls := 0
	store.warmHook = func() {
		hookCalls++
		// Slow embedder simulation: churn the heap and force GC while the warm
		// path is active so any unbounded queue / goroutine-spawn regression
		// surfaces in the goroutine-count delta below.
		for i := 0; i < 3; i++ {
			warmTestSink = make([]byte, 1<<20)
			runtime.GC()
		}
		time.Sleep(150 * time.Millisecond)
	}

	// Prime driver/pool goroutines BEFORE sampling: first DB contact may spawn
	// driver-internal goroutines that are not a leak.
	if err := store.Warm(ctx); err != nil {
		t.Fatalf("priming warm: %v", err)
	}
	runtime.GC()
	before := runtime.NumGoroutine()

	const warmRounds = 2
	for i := 0; i < warmRounds; i++ {
		if err := store.Warm(ctx); err != nil {
			t.Fatalf("warm #%d: %v", i+2, err)
		}
	}
	runtime.GC()
	after := runtime.NumGoroutine()

	// A leak regression spawns (at least) one goroutine per warm; the tolerance
	// absorbs scheduler noise only.
	if after > before+warmRounds/2 { // 2 warms -> tolerance 1
		t.Fatalf("goroutine leak across %d warms: %d -> %d", warmRounds, before, after)
	}
	if hookCalls < warmRounds {
		t.Fatalf("hook fired %d times across priming + %d warms", hookCalls, warmRounds)
	}
}
