package ctxharvester

/**
 * @file candidates.go
 * @module go/internal/ctxharvester
 *
 * WHAT: Skill-mining "second output" for the context harvester
 * (follow-on 8b, Hook 2). When Compact() merges old chunks, the same
 * material is also offered to an optional CandidateSink as
 * CandidateRecords, so a downstream skill-extraction pass can mine
 * procedures (not just facts) from it on the harvester's existing
 * auto-compaction cadence. No new scheduler is introduced.
 *
 * WHY: Robert's Dec 18 directive — skill mining must ride the normal
 * context-mining process, not run as a separate campaign.
 *
 * Compromise note: emission happens at the Compact() boundary only.
 * GetReport() is a read-only snapshot taken on arbitrary request
 * paths; emitting there would re-mine the same chunks on every read.
 * StartAutoCompaction already calls Compact() on cadence, so the
 * Compact boundary IS the harvester's mining cycle.
 *
 * The sink is optional and nil-safe: with no sink set, Compact()
 * behaves exactly as before. The sink is invoked AFTER the harvester
 * lock is released, and a panicking sink is recovered so a broken
 * downstream consumer can never break compaction.
 */

// CandidateRecord is one batch of compacted material offered to a
// CandidateSink: the merged chunk contents for one source, plus the
// ids of the chunks that were merged into it (the evidence pointers).
type CandidateRecord struct {
	Source    string   `json:"source"`
	ChunkIDs  []string `json:"chunkIds"`
	Content   string   `json:"content"`
	Timestamp int64    `json:"timestamp"` // unix milliseconds
}

// CandidateSink receives candidate records from Compact(). Implementations
// must be safe to call from the compaction goroutine and should not block
// for long; heavy work (e.g. an LLM extraction pass) belongs in the
// implementation's own bookkeeping, not in Compact's caller path beyond
// this hand-off.
type CandidateSink interface {
	OnCompactCandidates(records []CandidateRecord)
}

// SetCandidateSink installs (or, with nil, removes) the candidate sink
// consulted by Compact(). Additive only: it changes nothing else about
// harvester behavior.
func (ch *ContextHarvester) SetCandidateSink(sink CandidateSink) {
	ch.mu.Lock()
	defer ch.mu.Unlock()
	ch.candidateSink = sink
}
