package ctxharvester

import (
	"strings"
	"testing"
	"time"
)

// recordingSink captures CandidateRecords handed to it by Compact().
type recordingSink struct {
	records []CandidateRecord
}

func (r *recordingSink) OnCompactCandidates(records []CandidateRecord) {
	r.records = append(r.records, records...)
}

// harvestOldChunks harvests two chunks from one source and ages them
// past the compaction threshold so Compact() will merge them.
func harvestOldChunks(t *testing.T, ch *ContextHarvester) []*ContextChunk {
	t.Helper()
	chunks := ch.Harvest(SourceConversation, "First we run the suite and check it passes. Then we read back the result before shipping anything.", nil)
	chunks2 := ch.Harvest(SourceConversation, "Always verify the write landed by reading it back from the destination. Only then report success to anyone.", nil)
	all := append(chunks, chunks2...)
	if len(all) < 2 {
		t.Fatalf("expected at least 2 harvested chunks, got %d", len(all))
	}
	ch.mu.Lock()
	for _, c := range ch.chunks {
		c.CreatedAt = time.Now().UnixMilli() - 2*60*60*1000 // 2h old
	}
	ch.mu.Unlock()
	return all
}

func TestCompactEmitsCandidateRecordsToSink(t *testing.T) {
	cfg := DefaultHarvestConfig()
	cfg.CompactAfterMs = 30 * 60 * 1000
	ch := NewContextHarvester(&cfg)
	sink := &recordingSink{}
	ch.SetCandidateSink(sink)

	harvestOldChunks(t, ch)
	compacted := ch.Compact()
	if compacted < 1 {
		t.Fatalf("expected Compact to merge chunks, compacted=%d", compacted)
	}
	if len(sink.records) != 1 {
		t.Fatalf("expected exactly 1 candidate record (one source group), got %d", len(sink.records))
	}
	rec := sink.records[0]
	if rec.Source != string(SourceConversation) {
		t.Errorf("record source = %q, want %q", rec.Source, SourceConversation)
	}
	if len(rec.ChunkIDs) < 2 {
		t.Errorf("record should carry the merged chunk ids as evidence pointers, got %v", rec.ChunkIDs)
	}
	if !strings.Contains(rec.Content, "read back") {
		t.Errorf("record content should carry the compacted material, got %q", rec.Content)
	}
	if rec.Timestamp == 0 {
		t.Error("record timestamp not set")
	}
}

func TestCompactWithNilSinkBehavesAsBefore(t *testing.T) {
	cfg := DefaultHarvestConfig()
	cfg.CompactAfterMs = 30 * 60 * 1000
	ch := NewContextHarvester(&cfg)
	// No sink set: Compact must work exactly as before.
	harvestOldChunks(t, ch)
	compacted := ch.Compact()
	if compacted < 1 {
		t.Fatalf("expected Compact to merge chunks with nil sink, compacted=%d", compacted)
	}
	report := ch.GetReport()
	if report.TotalChunks != 1 {
		t.Fatalf("expected 1 merged chunk after compaction, got %d", report.TotalChunks)
	}
}

func TestCompactSinkCanBeRemoved(t *testing.T) {
	cfg := DefaultHarvestConfig()
	cfg.CompactAfterMs = 30 * 60 * 1000
	ch := NewContextHarvester(&cfg)
	sink := &recordingSink{}
	ch.SetCandidateSink(sink)
	ch.SetCandidateSink(nil)

	harvestOldChunks(t, ch)
	_ = ch.Compact()
	if len(sink.records) != 0 {
		t.Fatalf("removed sink must not receive records, got %d", len(sink.records))
	}
}
