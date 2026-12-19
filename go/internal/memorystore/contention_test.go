package memorystore

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
)

// TestConsolidationContention measures how badly ConsolidateMemories starves
// the Commit() write path while a sleep-cycle consolidation pass runs.
//
// It seeds 4000 records (3920 unique + 40 near-duplicate pairs with Jaccard
// similarity > 0.8 so merges actually happen), starts a writer goroutine that
// loops Commit() recording per-commit latency, and runs one
// ConsolidateMemories pass. The test always passes — it is a measurement
// harness; the before/after numbers in the log output are the evidence.
func TestConsolidationContention(t *testing.T) {
	vs, err := NewVectorStore(filepath.Join(t.TempDir(), "contention.db"))
	if err != nil {
		t.Fatalf("failed to open temp-dir store: %v", err)
	}
	defer vs.Close()
	ctx := context.Background()

	// --- Seed 4000 records via direct SQL (fast; bypasses the embed queue).
	const total = 4000
	const dupPairs = 40
	seedStart := time.Now()
	tx, err := vs.DB().Begin()
	if err != nil {
		t.Fatalf("begin seed tx: %v", err)
	}
	stmt, err := tx.Prepare(`
		INSERT INTO l2_vault (id, session_id, memory_type, memory_kind, category, tags, source_url, content, importance, heat_score, last_accessed_at, created_at)
		VALUES (?, 'seed', 'long_term', 'fact', 'general', '', '', ?, 0.5, 50.0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`)
	if err != nil {
		t.Fatalf("prepare seed stmt: %v", err)
	}
	uniqueCount := total - 2*dupPairs
	for i := 0; i < uniqueCount; i++ {
		content := fmt.Sprintf("memory record entry number %d unitok%da unitok%db unitok%dc unitok%dd", i, i, i, i, i)
		if _, err := stmt.Exec(fmt.Sprintf("seed-%d", i), content); err != nil {
			t.Fatalf("seed insert %d: %v", i, err)
		}
	}
	// Near-duplicate pairs: 20 shared words, one word differs -> Jaccard 19/21 ~= 0.905.
	baseWords := "alpha bravo charlie delta echo foxtrot golf hotel india juliet kilo lima mike november oscar papa quebec romeo sierra"
	for p := 0; p < dupPairs; p++ {
		a := fmt.Sprintf("duppair%d %s tango", p, baseWords)
		b := fmt.Sprintf("duppair%d %s uniform", p, baseWords)
		if _, err := stmt.Exec(fmt.Sprintf("dup-%d-a", p), a); err != nil {
			t.Fatalf("seed dup a %d: %v", p, err)
		}
		if _, err := stmt.Exec(fmt.Sprintf("dup-%d-b", p), b); err != nil {
			t.Fatalf("seed dup b %d: %v", p, err)
		}
	}
	if err := stmt.Close(); err != nil {
		t.Fatalf("close seed stmt: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit seed tx: %v", err)
	}
	t.Logf("seeded %d records in %v", total, time.Since(seedStart))

	var rowsBefore int
	if err := vs.DB().QueryRow(`SELECT COUNT(*) FROM l2_vault`).Scan(&rowsBefore); err != nil {
		t.Fatalf("count before: %v", err)
	}

	// --- Writer goroutine: loop Commit(), record each latency.
	var stop atomic.Bool
	var commitCount atomic.Int64
	var latMu sync.Mutex
	var latencies []time.Duration
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		n := 0
		for !stop.Load() {
			n++
			rec := controlplane.L2VaultRecord{
				ID:         fmt.Sprintf("writer-%d", n),
				SessionID:  "contention",
				Type:       controlplane.MemoryLongTerm,
				Kind:       "fact",
				Category:   "general",
				Content:    fmt.Sprintf("writer record %d writetok%d", n, n),
				Importance: 0.5,
				HeatScore:  50.0,
			}
			start := time.Now()
			if err := vs.Commit(ctx, rec); err != nil {
				continue
			}
			d := time.Since(start)
			latMu.Lock()
			latencies = append(latencies, d)
			latMu.Unlock()
			commitCount.Add(1)
		}
	}()
	// Give the writer a head start so it is parked on the mutex (before-fix)
	// or actively committing (after-fix) when consolidation begins.
	time.Sleep(200 * time.Millisecond)

	// --- One consolidation pass, timed.
	consStart := time.Now()
	if err := vs.ConsolidateMemories(ctx); err != nil {
		stop.Store(true)
		wg.Wait()
		t.Fatalf("ConsolidateMemories: %v", err)
	}
	consWall := time.Since(consStart)
	stop.Store(true)
	wg.Wait()

	var rowsAfter int
	if err := vs.DB().QueryRow(`SELECT COUNT(*) FROM l2_vault`).Scan(&rowsAfter); err != nil {
		t.Fatalf("count after: %v", err)
	}
	merges := rowsBefore + int(commitCount.Load()) - rowsAfter

	// --- Report.
	var maxLat, p95Lat time.Duration
	if len(latencies) > 0 {
		sorted := append([]time.Duration(nil), latencies...)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
		maxLat = sorted[len(sorted)-1]
		p95Lat = sorted[int(float64(len(sorted))*0.95)]
	}
	t.Logf("CONTENTION RESULTS: commits completed=%d max commit latency=%v p95 commit latency=%v consolidation wall time=%v merges observed=%d (rows before=%d after=%d)",
		commitCount.Load(), maxLat, p95Lat, consWall, merges, rowsBefore, rowsAfter)
}
