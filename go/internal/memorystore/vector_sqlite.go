package memorystore

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	_ "github.com/glebarez/go-sqlite"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/ai"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/database"
)

const (
	fallbackDim = 384
	// archiveRankPenalty demotes archived memories in search ranking so active
	// (working/long_term) memories surface first, while archived ones remain
	// fully recallable (they hold real history, just lower priority).
	archiveRankPenalty = 0.55
	// turnEchoRankPenalty demotes harvested conversation turns and tool results
	// (tags system:turn / system:tool_result) below curated memories (facts,
	// decisions, patterns, gotchas) at equal relevance. They remain recallable
	// — pure-echo queries still reach them via the keyword fallback — but they
	// no longer crowd out the curated vault in mixed searches.
	turnEchoRankPenalty = 0.5
	// Hybrid retrieval bounds the expensive vector scan to an FTS-retrieved
	// candidate set. Fast + full-coverage; falls back to a full scan when FTS
	// returns too few candidates (pure-semantic matches with no keyword overlap).
	hybridCandidateCap  = 600
	hybridMinCandidates = 40
)

// ftsCandidateIDs returns up to cap memory ids whose content matches the query
// via FTS5. Used to bound the vector-search scan (hybrid retrieve + rerank).
func (s *VectorStore) ftsCandidateIDs(ctx context.Context, query string, cap int) []string {
	clean := NormalizeFTS5Query(query)
	if clean == "" {
		return nil
	}
	scanCandidateRows := func(expr string) ([]string, error) {
		rows, err := s.db.QueryContext(ctx, `SELECT id FROM l2_vault_fts WHERE content MATCH ? LIMIT ?`, expr, cap)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		ids := make([]string, 0, 64)
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return ids, nil
	}
	ids, err := scanCandidateRows(clean)
	if err != nil {
		if quoted := safeQuoteAllTokens(query); quoted != "" && quoted != clean {
			ids, _ = scanCandidateRows(quoted)
		}
	}
	if len(ids) == 0 {
		if orExpr := buildORFallbackFTS5Query(query); orExpr != "" && orExpr != clean {
			if orIDs, orErr := scanCandidateRows(orExpr); orErr == nil {
				ids = orIDs
			}
		}
	}
	return ids
}

// Search-path embeds are latency-critical: SemanticSearch holds the store mutex
// across the embed call. Bound the local-embed timeout so a slow model load or
// inference falls back to hash embeddings instead of serializing every search.
const (
	searchEmbedTimeout = 2 * time.Second
)

type l1Entry struct {
	value      controlplane.L2VaultRecord
	heat       float64
	lastAccess time.Time
}

type QueryPayload struct {
	QueryText string    `json:"query_text"`
	QueryVec  []float32 `json:"query_vec"`
	Kind      string    `json:"kind"`
	Category  string    `json:"category"`
	Tags      []string  `json:"tags"`
}

// vecCacheEntry is one row of the in-memory vector matrix: the decoded
// embedding, its precomputed norm, and the metadata scoring needs. Content
// stays in SQL and is hydrated only for top candidates.
type vecCacheEntry struct {
	vec        []float32
	norm       float64
	mType      string
	kind       string
	category   string
	importance float64
}

type VectorStore struct {
	db            *sql.DB
	mu            sync.Mutex
	l1Cache       map[string]*l1Entry
	l1Max         int
	coldArchive   *L3ColdArchive
	relationStore *RelationStore
	// In-memory vector matrix (see vecCacheEntry). Loaded lazily, refreshed
	// on a short TTL; Commit/Delete update it eagerly. Scoring the full
	// vault from SQLite blobs per query cost ~2.7s at 31k rows; the matrix
	// reduces that to tens of ms and bounds SQL hydration to top hits.
	vecMu          sync.RWMutex
	vecCache       map[string]vecCacheEntry
	vecLoadedAt    time.Time
	vecCacheHits   atomic.Uint64
	vecCacheMisses atomic.Uint64
	vecCacheLoads  atomic.Uint64
	// dbPath is the memory.db file path ("" only before construction) —
	// used to size the WAL sidecar for hub status and checkpoint telemetry.
	dbPath string
	// embedDeadLetter counts embeddings whose insert failed AND whose retry
	// enqueue also failed (or that exhausted drain retries): truly lost
	// vectors, kept visible instead of silently dropped (Phase 1 step 4).
	embedDeadLetter atomic.Uint64
	// warmHook is a TEST-ONLY seam fired at the top of every vec-cache ensure
	// (ensureVecCacheLocked) — the cold-start step the boot Warm() exercises
	// (embedder warm-up + matrix load cost). Tests inject a slow or GC-churning
	// hook to prove warm-up stays memory-safe and bounded at process scope.
	// Production leaves it nil: one nil-check per ensure, no allocation.
	warmHook func()
}

// sqliteDSNWithPragmas embeds connection-level PRAGMAs in the DSN so EVERY
// pooled connection — including ones database/sql opens after recycling the
// original — inherits them. The previous db.Exec("PRAGMA ...") approach only
// covered the first connection; once it was replaced, new connections ran with
// busy_timeout=0 and concurrent access surfaced SQLITE_BUSY ("database is
// locked") on writes.
func sqliteDSNWithPragmas(dbPath string) string {
	if dbPath == ":memory:" || strings.Contains(dbPath, "_pragma=") {
		return dbPath
	}
	sep := "?"
	if strings.Contains(dbPath, "?") {
		sep = "&"
	}
	return dbPath + sep + "_pragma=busy_timeout(20000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=wal_autocheckpoint(4096)"
}

// isSQLITEBusy reports whether err is transient lock contention.
func isSQLITEBusy(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "database is locked") ||
		strings.Contains(msg, "database table is locked") ||
		strings.Contains(msg, "sqlite_busy")
}

// execBusyRetry runs exec, retrying transient SQLITE_BUSY with exponential
// backoff. In-process writers are serialized (store mutex + single connection),
// so a busy error means cross-connection/file contention — sibling kernels or
// test loops can hold the file lock for seconds on a saturated box, so the
// window must cover multi-second holds, not just brief blips.
func execBusyRetry(ctx context.Context, exec func(context.Context) error) error {
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		if err = exec(ctx); err == nil || !isSQLITEBusy(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(time.Duration(100*(1<<attempt)) * time.Millisecond):
		}
	}
	return err
}

func NewVectorStore(dbPath string) (*VectorStore, error) {
	db, err := database.Open("sqlite", sqliteDSNWithPragmas(dbPath))
	if err != nil {
		return nil, err
	}

	if dbPath != ":memory:" {
		if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
			db.Close()
			return nil, fmt.Errorf("failed to set WAL mode: %w", err)
		}
		if _, err := db.Exec("PRAGMA synchronous=NORMAL"); err != nil {
			db.Close()
			return nil, fmt.Errorf("failed to set synchronous mode: %w", err)
		}
		if _, err := db.Exec("PRAGMA busy_timeout=5000"); err != nil {
			db.Close()
			return nil, fmt.Errorf("failed to set busy timeout: %w", err)
		}
	}

	// SQLite is a single-writer store. The connection pool hands out fresh
	// connections that don't inherit the PRAGMA busy_timeout above, so concurrent
	// writes (Commit + background embed goroutines) raced and surfaced SQLITE_BUSY.
	// Serializing access through one connection removes that contention; queries
	// are brief (embeds happen outside the connection), so this is cheap.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if _, err := db.Exec(controlplane.VectorSchemaSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to init vector schema: %w", err)
	}

	if err := InitSpacedRepetition(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to init spaced repetition schema: %w", err)
	}

	if err := InitScratchpad(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to init scratchpad schema: %w", err)
	}

	// Embedding retry queue (Phase 1 step 4): storeEmbedding used to
	// discard its insert error, silently orphaning records from semantic
	// search. Failed inserts land in embed_retry_queue and are drained by
	// the memory manager's maintenance engine; only a failed enqueue (or
	// exhausted retries) counts as a dead letter.
	if _, err := db.Exec(embedRetrySchemaSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to init embed retry schema: %w", err)
	}

	// Initialize FTS5 full-text search (creates l2_memory_fts virtual table + triggers)
	if _, err := db.Exec(ftsSchemaSQL); err != nil {
		fmt.Printf("Warning: failed to init FTS5 schema: %v\n", err)
	}
	// Rebuild FTS index from existing L2 vault data (async — can be slow)
	go rebuildFTSIndex(db)

	var l3 *L3ColdArchive
	var l3Err error
	if dbPath == ":memory:" {
		l3, l3Err = NewColdArchive(":memory:")
	} else {
		l3, l3Err = NewColdArchive(filepath.Join(filepath.Dir(dbPath), "l3_cold_archive.db"))
	}
	if l3Err != nil {
		fmt.Printf("Warning: failed to initialize L3 Cold Archive: %v\n", l3Err)
	}

	relStore, err := NewRelationStore(db)
	if err != nil {
		fmt.Printf("Warning: failed to initialize RelationStore: %v\n", err)
	}

	return &VectorStore{
		db:            db,
		dbPath:        dbPath,
		l1Cache:       make(map[string]*l1Entry),
		l1Max:         100,
		coldArchive:   l3,
		relationStore: relStore,
	}, nil
}

func (s *VectorStore) Close() error {
	if s.coldArchive != nil {
		_ = s.coldArchive.Close()
	}
	return s.db.Close()
}

func (s *VectorStore) DB() *sql.DB {
	return s.db
}

func (s *VectorStore) ColdArchive() *L3ColdArchive {
	return s.coldArchive
}

func (s *VectorStore) Commit(ctx context.Context, entry controlplane.L2VaultRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Only run conflict detection for brand-new IDs. Upserting an existing
	// record (import restore) must never cascade-supersede its neighbors.
	// Conflict detection embeds the content (ONNX) to find near-duplicates, which
	// is slow and runs under this mutex — it dominated memory-write latency. It is
	// now opt-in (HYPERNEXUS_MEMORY_DEDUP=1); by default writes are instant and the
	// vault may accumulate near-duplicates, which search handles fine.
	var exists int
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM l2_vault WHERE id = ?`, entry.ID).Scan(&exists)
	if exists == 0 && os.Getenv("HYPERNEXUS_MEMORY_DEDUP") == "1" {
		conflicts, _ := s.detectConflicts(ctx, entry)
		if len(conflicts) > 0 {
			// Mark the old memory as superseded
			for _, conflict := range conflicts {
				s.db.ExecContext(ctx, `UPDATE l2_vault SET memory_kind = 'superseded', tags = tags || ',superseded-by:' || ? WHERE id = ?`, entry.ID, conflict.ID)
			}
		}
	}

	if entry.HeatScore == 0 {
		entry.HeatScore = 50.0
	}
	if entry.LastAccessedAt.IsZero() {
		entry.LastAccessedAt = time.Now()
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now()
	}
	if entry.Kind == "" {
		entry.Kind = "fact"
	}
	if entry.Category == "" {
		entry.Category = "general"
	}

	err := execBusyRetry(ctx, func(c context.Context) error {
		_, e := s.db.ExecContext(c, `
			INSERT INTO l2_vault (id, session_id, memory_type, memory_kind, category, tags, source_url, content, importance, heat_score, last_accessed_at, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				content = excluded.content,
				memory_kind = excluded.memory_kind,
				category = excluded.category,
				tags = excluded.tags,
				source_url = excluded.source_url,
				importance = excluded.importance,
				heat_score = excluded.heat_score,
				last_accessed_at = excluded.last_accessed_at,
				created_at = excluded.created_at
		`, entry.ID, entry.SessionID, string(entry.Type), entry.Kind, entry.Category, entry.Tags, entry.SourceURL, entry.Content, entry.Importance, entry.HeatScore, entry.LastAccessedAt.UTC().Format("2006-01-02 15:04:05"), entry.CreatedAt.UTC().Format("2006-01-02 15:04:05"))
		return e
	})
	if err != nil {
		return fmt.Errorf("memorystore commit insert: %w", err)
	}

	// Update L1 cache
	if len(s.l1Cache) >= s.l1Max {
		s.evictColdestL1Locked()
	}
	s.l1Cache[entry.ID] = &l1Entry{
		value:      entry,
		heat:       1.0,
		lastAccess: time.Now(),
	}

	if len(entry.Embedding) > 0 {
		_, err = s.db.ExecContext(ctx, `
			INSERT INTO vec_l2_vault (id, embedding)
			VALUES (?, ?)
			ON CONFLICT(id) DO UPDATE SET embedding = excluded.embedding
		`, entry.ID, encodeVec(entry.Embedding))
		if err != nil {
			return fmt.Errorf("memorystore commit embedding: %w", err)
		}
		s.vecCacheRefresh(ctx, entry.ID)
	} else if entry.Content != "" {
		// Embed + store the vector through the bounded embed queue so the write
		// returns immediately and ONNX inference can never stampede the kernel.
		// FTS (updated by trigger on l2_vault) is searchable synchronously — the
		// semantic vector lands a moment later.
		if !tryQueueEmbed(entry.Content, func(vec []float32) {
			s.storeEmbedding(entry.ID, entry.Content, vec)
		}) {
			// Queue saturated or model unavailable: degrade to the cheap hash
			// vector immediately instead of queueing without limit.
			s.storeEmbedding(entry.ID, entry.Content, nil)
		}
	}
	return nil
}

// storeEmbedding persists an embedding for an L2 record (falling back to the
// cheap deterministic hash vector when the semantic model returned nothing)
// and refreshes the in-process vector cache. Safe to call from the embed
// worker or inline: it touches the DB and vecMu, never s.mu.
//
// Phase 1 step 4: the insert error is NO LONGER discarded. A failed insert
// is queued in embed_retry_queue for the maintenance drain and the error is
// returned to the caller; only if the enqueue itself fails does the vector
// count as a dead letter (see EmbedRetryStats).
func (s *VectorStore) storeEmbedding(id, content string, vec []float32) error {
	if err := s.insertVec(id, vec, content); err != nil {
		s.enqueueEmbedRetry(id, content, err)
		return err
	}
	// A durable vector supersedes any queued retry for the same record.
	_, _ = s.db.Exec(`DELETE FROM embed_retry_queue WHERE id = ?`, id)
	s.vecCacheRefresh(context.Background(), id)
	return nil
}

// insertVec writes one embedding row, substituting the deterministic hash
// vector when vec is nil (model unavailable). Shared by storeEmbedding and
// the retry drain so both honour the same fallback contract.
func (s *VectorStore) insertVec(id string, vec []float32, content string) error {
	if vec == nil {
		vec = simpleEmbed(content, fallbackDim)
	}
	_, err := s.db.Exec(`
		INSERT INTO vec_l2_vault (id, embedding)
		VALUES (?, ?)
		ON CONFLICT(id) DO UPDATE SET embedding = excluded.embedding
	`, id, encodeVec(vec))
	return err
}

// DeleteMemory removes a memory from the L2 vault AND every in-process cache.
// Deleting only the SQL rows left stale L1 cache entries that kept resurfacing
// in search results long after deletion (search checks L1 before the DB).
func (s *VectorStore) DeleteMemory(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.l1Cache, id)
	if err := execBusyRetry(ctx, func(c context.Context) error {
		if _, e := s.db.ExecContext(c, `DELETE FROM l2_vault WHERE id = ?`, id); e != nil {
			return e
		}
		if _, e := s.db.ExecContext(c, `DELETE FROM l2_memory_fts WHERE memory_id = ?`, id); e != nil {
			return e
		}
		// Search reads l2_vault_fts (a DIFFERENT projection than l2_memory_fts)
		// — without this the deleted row stays matchable forever. e2e audit
		// 2026-12-08 F3: 10/10 deleted probes survived fts-search as zombies.
		_, e := s.db.ExecContext(c, `DELETE FROM l2_vault_fts WHERE id = ?`, id)
		return e
	}); err != nil {
		return err
	}
	_, _ = s.db.ExecContext(ctx, `DELETE FROM vec_l2_vault WHERE id = ?`, id)
	s.vecCacheDelete(id)
	return nil
}

func (s *VectorStore) evictColdestL1Locked() {
	if len(s.l1Cache) == 0 {
		return
	}
	var coldestKey string
	minHeat := math.MaxFloat64
	for k, e := range s.l1Cache {
		if e.heat < minHeat {
			minHeat = e.heat
			coldestKey = k
		}
	}
	delete(s.l1Cache, coldestKey)
}

// detectConflicts finds existing memories that are near-duplicates or clear contradictions.
// Only high-confidence conflicts are returned so distinct facts are never superseded.
func (s *VectorStore) detectConflicts(ctx context.Context, entry controlplane.L2VaultRecord) ([]controlplane.L2VaultRecord, error) {
	results, _, err := s.semanticSearchLocked(ctx, entry.Content, 5)
	if err != nil {
		return nil, err
	}

	var conflicts []controlplane.L2VaultRecord
	for _, existing := range results {
		if existing.ID == entry.ID || existing.Kind == "superseded" {
			continue
		}
		if isContradiction(entry.Content, existing.Content) {
			conflicts = append(conflicts, existing)
		}
	}
	return conflicts, nil
}

// isContradiction returns true only for exact duplicates or high-overlap contradictions.
// Broad substring pairs (e.g. "is" / "is not") are intentionally NOT used — they
// fire on nearly every memory and caused mass over-supersede.
func isContradiction(newContent, existingContent string) bool {
	newNorm := normalizeMemText(newContent)
	existNorm := normalizeMemText(existingContent)

	// Exact (normalized) duplicate — safe to supersede
	if newNorm == existNorm {
		return true
	}

	// Near-duplicate: very high token overlap
	overlap := jaccardTokens(newNorm, existNorm)
	if overlap >= 0.9 {
		return true
	}

	// High overlap + opposite polarity on the SAME claim
	if overlap >= 0.6 && hasOppositePolarity(newNorm, existNorm) {
		return true
	}

	// Same topic, conflicting numeric values (port 7778 vs 8080)
	newNumbers := extractNumbers(newNorm)
	existNumbers := extractNumbers(existNorm)
	if overlap >= 0.7 && len(newNumbers) > 0 && len(existNumbers) > 0 && !slicesOverlap(newNumbers, existNumbers) {
		return true
	}

	return false
}

func normalizeMemText(s string) string {
	s = strings.ToLower(s)
	// Unwrap JSON-encoded memory payloads: prefer "content" field when present
	if strings.HasPrefix(strings.TrimSpace(s), "{") {
		var wrapped map[string]any
		if err := json.Unmarshal([]byte(s), &wrapped); err == nil {
			if c, ok := wrapped["content"].(string); ok {
				s = strings.ToLower(c)
			}
		}
	}
	return strings.Join(strings.Fields(s), " ")
}

func jaccardTokens(a, b string) float64 {
	setA := tokenize(a)
	setB := tokenize(b)
	if len(setA) == 0 || len(setB) == 0 {
		return 0
	}
	inter := 0
	for w := range setA {
		if setB[w] {
			inter++
		}
	}
	union := len(setA) + len(setB) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func tokenize(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(s) {
		if len(w) >= 3 {
			out[w] = true
		}
	}
	return out
}

// hasOppositePolarity detects word-boundary negation flips (works / does not work)
// rather than raw substring matches.
func hasOppositePolarity(a, b string) bool {
	pairs := [][2]string{
		{"is not", "is"},
		{"are not", "are"},
		{"does not", "does"},
		{"did not", "did"},
		{"will not", "will"},
		{"cannot", "can"},
		{"can not", "can"},
		{"disabled", "enabled"},
		{"inactive", "active"},
		{"broken", "works"},
		{"failing", "passing"},
		{"false", "true"},
		{"insecure", "secure"},
	}
	for _, p := range pairs {
		if containsPhrase(a, p[0]) && containsPhrase(b, p[1]) {
			return true
		}
		if containsPhrase(b, p[0]) && containsPhrase(a, p[1]) {
			return true
		}
	}
	return false
}

func containsPhrase(s, phrase string) bool {
	return strings.Contains(" "+s+" ", " "+phrase+" ")
}

func extractNumbers(s string) []string {
	var nums []string
	for _, word := range strings.Fields(s) {
		for _, c := range word {
			if c >= '0' && c <= '9' {
				nums = append(nums, word)
				break
			}
		}
	}
	return nums
}

func sharedKeywords(a, b string) int {
	wordsA := make(map[string]bool)
	for _, w := range strings.Fields(a) {
		if len(w) > 3 {
			wordsA[w] = true
		}
	}
	count := 0
	for _, w := range strings.Fields(b) {
		if len(w) > 3 && wordsA[w] {
			count++
		}
	}
	return count
}

func slicesOverlap(a, b []string) bool {
	set := make(map[string]bool)
	for _, v := range a {
		set[v] = true
	}
	for _, v := range b {
		if set[v] {
			return true
		}
	}
	return false
}

// scored pairs a vault record with a search relevance score.
type scored struct {
	record controlplane.L2VaultRecord
	score  float64
}

// vecCacheTTL bounds cache staleness for writes that bypass the store API
// (restores, external SQL). In-band writes keep the matrix current per-row via
// vecCacheRefresh (commit, storeEmbedding, ReEmbedAll), so this is a safety
// net — not a correctness bound — and can be long. The short 30s value made
// idle queries re-pay the full ~3.4s matrix load after every quiet minute.
const vecCacheTTL = 5 * time.Minute

// ensureVecCacheLocked loads (or TTL-refreshes) the in-memory vector matrix.
// Caller holds s.mu. A failed load leaves the previous matrix in place.
func (s *VectorStore) ensureVecCacheLocked(ctx context.Context) error {
	// Test seam: fires on EVERY ensure (including TTL hits) so a single hook
	// invocation per Warm()/query covers both cold and warm paths deterministically.
	if s.warmHook != nil {
		s.warmHook()
	}
	s.vecMu.RLock()
	fresh := s.vecCache != nil && time.Since(s.vecLoadedAt) < vecCacheTTL
	s.vecMu.RUnlock()
	if fresh {
		s.vecCacheHits.Add(1)
		return nil
	}
	s.vecCacheMisses.Add(1)
	rows, err := s.db.QueryContext(ctx, `
		SELECT v.id, v.embedding, l.memory_type, l.memory_kind, l.category, l.importance
		FROM vec_l2_vault v JOIN l2_vault l ON l.id = v.id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	m := make(map[string]vecCacheEntry, 32768)
	for rows.Next() {
		var id, mType, kind, category string
		var blob []byte
		var importance float64
		if err := rows.Scan(&id, &blob, &mType, &kind, &category, &importance); err != nil {
			return err
		}
		vec := decodeVec(blob, len(blob)/4)
		var n float64
		for _, x := range vec {
			n += float64(x) * float64(x)
		}
		m[id] = vecCacheEntry{vec: vec, norm: math.Sqrt(n), mType: mType, kind: kind, category: category, importance: importance}
	}
	s.vecMu.Lock()
	s.vecCache = m
	s.vecLoadedAt = time.Now()
	s.vecMu.Unlock()
	s.vecCacheLoads.Add(1)
	return nil
}

// vecCacheDelete drops one id from the matrix (no-op before first load).
func (s *VectorStore) vecCacheDelete(id string) {
	s.vecMu.Lock()
	defer s.vecMu.Unlock()
	delete(s.vecCache, id)
}

// vecCacheRefresh re-reads one row into the matrix after a write.
func (s *VectorStore) vecCacheRefresh(ctx context.Context, id string) {
	s.vecMu.RLock()
	loaded := s.vecCache != nil
	s.vecMu.RUnlock()
	if !loaded {
		return
	}
	var blob []byte
	var mType, kind, category string
	var importance float64
	err := s.db.QueryRowContext(ctx, `
		SELECT v.embedding, l.memory_type, l.memory_kind, l.category, l.importance
		FROM vec_l2_vault v JOIN l2_vault l ON l.id = v.id WHERE v.id = ?`, id).Scan(&blob, &mType, &kind, &category, &importance)
	if err != nil {
		s.vecCacheDelete(id)
		return
	}
	vec := decodeVec(blob, len(blob)/4)
	var n float64
	for _, x := range vec {
		n += float64(x) * float64(x)
	}
	s.vecMu.Lock()
	s.vecCache[id] = vecCacheEntry{vec: vec, norm: math.Sqrt(n), mType: mType, kind: kind, category: category, importance: importance}
	s.vecMu.Unlock()
}

// cacheTopIDs scores the query against the in-memory matrix and returns the
// ids clearing the same boosted-similarity threshold the SQL path applies.
// restrict, when non-nil, bounds scoring to that id set (FTS hybrid path).
func (s *VectorStore) cacheTopIDs(ctx context.Context, queryVec []float32, filterKind, filterCategory string, restrict map[string]bool, cap int) ([]string, bool) {
	if err := s.ensureVecCacheLocked(ctx); err != nil {
		return nil, false
	}
	var qn float64
	for _, x := range queryVec {
		qn += float64(x) * float64(x)
	}
	qn = math.Sqrt(qn)
	if qn == 0 {
		return nil, false
	}
	type hit struct {
		id    string
		score float64
	}
	var hits []hit
	s.vecMu.RLock()
	for id, e := range s.vecCache {
		if restrict != nil && !restrict[id] {
			continue
		}
		if filterKind != "" && e.kind != filterKind {
			continue
		}
		if filterCategory != "" && e.category != filterCategory {
			continue
		}
		if e.norm == 0 || len(e.vec) != len(queryVec) {
			continue
		}
		var dot float64
		for i, x := range queryVec {
			dot += float64(x) * float64(e.vec[i])
		}
		sim := dot / (qn * e.norm)
		boosted := sim * (0.8 + 0.2*e.importance)
		if e.mType == "archive" {
			boosted *= archiveRankPenalty
		}
		if boosted >= 0.3 {
			hits = append(hits, hit{id, boosted})
		}
	}
	s.vecMu.RUnlock()
	sort.Slice(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	if len(hits) > cap {
		hits = hits[:cap]
	}
	ids := make([]string, len(hits))
	for i, h := range hits {
		ids[i] = h.id
	}
	return ids, true
}

// VecCacheStats reports readiness and size of the in-memory L2 vector matrix.
func (s *VectorStore) VecCacheStats() (loaded bool, count int, loadedAt time.Time) {
	s.vecMu.RLock()
	defer s.vecMu.RUnlock()
	if s.vecCache == nil {
		return false, 0, time.Time{}
	}
	return true, len(s.vecCache), s.vecLoadedAt
}

// VecCacheTelemetry returns full readiness, row count, and cumulative hit/miss/load counters.
func (s *VectorStore) VecCacheTelemetry() map[string]any {
	loaded, count, loadedAt := s.VecCacheStats()
	out := map[string]any{
		"loaded": loaded,
		"rows":   count,
		"hits":   s.vecCacheHits.Load(),
		"misses": s.vecCacheMisses.Load(),
		"loads":  s.vecCacheLoads.Load(),
	}
	// storeRows = embedded rows on disk (vec_l2_vault); vaultRows = total L2
	// records. The honest counterparts to "rows" (matrix rows in memory): the
	// 2026-12-07 diagnosis found "rows: 0" displayed next to 39,855 stored
	// vectors — cache state must never masquerade as store size.
	var storeRows, vaultRows int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM vec_l2_vault`).Scan(&storeRows); err != nil {
		storeRows = -1 // unknown — honest, never a fake zero
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM l2_vault`).Scan(&vaultRows); err != nil {
		vaultRows = -1
	}
	out["storeRows"] = storeRows
	out["vaultRows"] = vaultRows
	if loaded && !loadedAt.IsZero() {
		out["loadedAt"] = loadedAt.UTC().Format(time.RFC3339)
	}
	return out
}

// Warm pre-loads the in-memory vector matrix so the first user query after
// boot does not pay the multi-second lazy load (2026-12-07: the first semantic
// query loaded 39k+ rows and tripped the addon's ~8s timeout — "HTTP 0 ...
// Retry"). Holds the store mutex the loader's contract requires (see
// ensureVecCacheLocked: "caller holds s.mu"); safe alongside live queries.
func (s *VectorStore) Warm(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ensureVecCacheLocked(ctx)
}

func (s *VectorStore) SemanticSearch(ctx context.Context, query string, limit int) ([]controlplane.L2VaultRecord, error) {
	// Pre-embed plain-text queries BEFORE taking the store mutex: ONNX
	// inference under s.mu serialized every concurrent search/write behind
	// it. localEmbed caches by text, so the locked path below re-embeds as
	// a cache hit. Structured/vector payloads skip this (parsed inside).
	trimmed := strings.TrimSpace(query)
	if trimmed != "" && !strings.HasPrefix(trimmed, "{") && !strings.HasPrefix(trimmed, "[") {
		embedCtx, cancel := context.WithTimeout(ctx, searchEmbedTimeout)
		_ = localEmbed(embedCtx, query)
		cancel()
	}
	s.mu.Lock()
	results, heatIDs, err := s.semanticSearchLocked(ctx, query, limit)
	s.mu.Unlock()
	// Batch heat increments AFTER releasing s.mu so read queries never hold
	// the store mutex across SQLite write transactions.
	if err == nil && len(heatIDs) > 0 {
		s.incrementHeatBatch(ctx, heatIDs)
	}
	return results, err
}

// ListVault returns L2 vault records directly from SQLite without touching the
// embed mutex or Ollama. Used by GetMemories/GetAll so that memory listing stays
// responsive even when an embedding request has wedged the vector-search lock.
func (s *VectorStore) ListVault(ctx context.Context, limit int) ([]controlplane.L2VaultRecord, error) {
	if s.db == nil {
		return nil, fmt.Errorf("vector store db uninitialized")
	}
	if limit <= 0 {
		limit = 1000
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, session_id, memory_type, memory_kind, category, tags, source_url, content, importance, heat_score, last_accessed_at, created_at
		FROM l2_vault
		WHERE memory_type != 'archive'
		ORDER BY created_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("memorystore list vault: %w", err)
	}
	defer rows.Close()

	var out []controlplane.L2VaultRecord
	for rows.Next() {
		var r controlplane.L2VaultRecord
		var mType string
		if err := rows.Scan(&r.ID, &r.SessionID, &mType, &r.Kind, &r.Category, &r.Tags, &r.SourceURL, &r.Content, &r.Importance, &r.HeatScore, &r.LastAccessedAt, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Type = controlplane.MemoryType(mType)
		out = append(out, r)
	}
	return out, rows.Err()
}

// boostWithRelationsLocked expands top candidates with GraphRAG neighbors.
// Neighbors of high-scoring hits get a modest score bump so related facts surface.
func (s *VectorStore) boostWithRelationsLocked(ctx context.Context, candidates []scored, maxCandidates int) []scored {
	if len(candidates) == 0 {
		return candidates
	}
	seen := map[string]int{}
	for i, c := range candidates {
		seen[c.record.ID] = i
	}

	// Look at top hits and their one-hop neighbors
	seedCount := len(candidates)
	if seedCount > 5 {
		seedCount = 5
	}
	for i := 0; i < seedCount; i++ {
		seedID := candidates[i].record.ID
		seedScore := candidates[i].score
		rows, err := s.db.QueryContext(ctx, `
			SELECT source_id, target_id, relation_type, weight
			FROM l2_relations
			WHERE source_id = ? OR target_id = ?
			LIMIT 12
		`, seedID, seedID)
		if err != nil {
			continue
		}
		for rows.Next() {
			var src, tgt, relType string
			var weight float64
			if rows.Scan(&src, &tgt, &relType, &weight) != nil {
				continue
			}
			neighbor := tgt
			if neighbor == seedID {
				neighbor = src
			}
			if neighbor == seedID {
				continue
			}
			// Reward strong semantic edges more than co-occurrence
			edgeBoost := 0.08 * weight
			switch {
			case strings.HasPrefix(relType, "depends_on") || strings.HasPrefix(relType, "implements"):
				edgeBoost += 0.05
			case strings.HasPrefix(relType, "supersedes"):
				edgeBoost *= 0.25 // don't elevate superseded material
			case strings.HasPrefix(relType, "co_occurs"):
				edgeBoost *= 0.5
			}

			if idx, ok := seen[neighbor]; ok {
				candidates[idx].score += edgeBoost
				continue
			}
			if len(candidates) >= maxCandidates {
				continue
			}
			// Load neighbor record
			var r controlplane.L2VaultRecord
			var mType string
			err := s.db.QueryRowContext(ctx, `
				SELECT id, session_id, memory_type, memory_kind, category, tags, source_url, content, importance, heat_score, last_accessed_at, created_at
				FROM l2_vault WHERE id = ?
			`, neighbor).Scan(&r.ID, &r.SessionID, &mType, &r.Kind, &r.Category, &r.Tags, &r.SourceURL, &r.Content, &r.Importance, &r.HeatScore, &r.LastAccessedAt, &r.CreatedAt)
			if err != nil {
				continue
			}
			r.Type = controlplane.MemoryType(mType)
			neighborScore := seedScore*0.45 + edgeBoost
			if neighborScore < 0.15 {
				continue
			}
			seen[neighbor] = len(candidates)
			candidates = append(candidates, scored{record: r, score: neighborScore})
		}
		rows.Close()
	}
	return candidates
}

// isTurnEchoTags reports whether a record is a harvested conversation turn or
// tool result (the context harvester tags them system:turn / system:tool_result).
func isTurnEchoTags(tags string) bool {
	return strings.Contains(tags, "system:turn") || strings.Contains(tags, "system:tool_result")
}

func (s *VectorStore) semanticSearchLocked(ctx context.Context, query string, limit int) ([]controlplane.L2VaultRecord, []string, error) {

	// Try parsing structured query payload or direct JSON float array
	var queryPayload QueryPayload
	isStructured := false
	trimmedQuery := strings.TrimSpace(query)

	if strings.HasPrefix(trimmedQuery, "{") {
		if err := json.Unmarshal([]byte(query), &queryPayload); err == nil {
			isStructured = true
		}
	}

	var queryVec []float32
	var queryText string
	var filterKind string
	var filterCategory string

	if isStructured {
		queryVec = queryPayload.QueryVec
		queryText = queryPayload.QueryText
		filterKind = queryPayload.Kind
		filterCategory = queryPayload.Category
	} else if strings.HasPrefix(trimmedQuery, "[") {
		if err := json.Unmarshal([]byte(query), &queryVec); err == nil && len(queryVec) > 0 {
			// successfully parsed vector directly
		}
	} else {
		queryText = query
	}

	isVectorSearch := len(queryVec) > 0

	// If we have text but no vector, try to get a real embedding from Ollama.
	// Bound the embed: this runs under the store mutex, so a hung Ollama would
	// stall every concurrent search behind it. 2s is enough for a local embed
	// and small enough that hash-fallback keeps search responsive.
	if !isVectorSearch && queryText != "" {
		embedCtx, cancel := context.WithTimeout(ctx, searchEmbedTimeout)
		vec := localEmbed(embedCtx, queryText)
		cancel()
		if vec != nil {
			queryVec = vec
			isVectorSearch = true
		}
	}

	if isVectorSearch {
		// Vector search with optional metadata filters
		var args []interface{}
		// Include all memory types (archive too) for full recall; archived records
		// are rank-penalized in scoring so active memories surface first.
		sqlQuery := `
			SELECT v.id, v.embedding, l.session_id, l.memory_type, l.memory_kind, l.category, l.tags, l.source_url, l.content, l.importance, l.heat_score, l.last_accessed_at, l.created_at
			FROM vec_l2_vault v
			JOIN l2_vault l ON l.id = v.id
			WHERE 1=1
		`
		// Hybrid: bound the scan to FTS-retrieved candidates when we have query
		// text. Avoids loading + cosine-ing every row (slow under load). Falls back
		// to a full scan when FTS returns too few (pure-semantic matches).
		var restrict map[string]bool
		if queryText != "" {
			if ids := s.ftsCandidateIDs(ctx, queryText, hybridCandidateCap); len(ids) >= hybridMinCandidates {
				restrict = make(map[string]bool, len(ids))
				for _, id := range ids {
					restrict[id] = true
				}
			}
		}
		// In-memory matrix pre-score: hydrate only the top 200 ids from SQL
		// instead of scanning every embedding blob. On matrix failure the
		// unrestricted SQL scan below remains the fallback.
		if topIDs, ok := s.cacheTopIDs(ctx, queryVec, filterKind, filterCategory, restrict, 200); ok && len(topIDs) > 0 {
			ph := strings.TrimSuffix(strings.Repeat("?,", len(topIDs)), ",")
			sqlQuery += " AND v.id IN (" + ph + ")"
			for _, id := range topIDs {
				args = append(args, id)
			}
		} else if restrict != nil {
			ph := strings.TrimSuffix(strings.Repeat("?,", len(restrict)), ",")
			sqlQuery += " AND v.id IN (" + ph + ")"
			for id := range restrict {
				args = append(args, id)
			}
		}
		if filterKind != "" {
			sqlQuery += " AND l.memory_kind = ?"
			args = append(args, filterKind)
		}
		if filterCategory != "" {
			sqlQuery += " AND l.category = ?"
			args = append(args, filterCategory)
		}

		rows, err := s.db.QueryContext(ctx, sqlQuery, args...)
		if err != nil {
			return nil, nil, fmt.Errorf("memorystore vector search: %w", err)
		}
		defer rows.Close()

		var candidates []scored

		for rows.Next() {
			var r controlplane.L2VaultRecord
			var blob []byte
			var mType string
			if err := rows.Scan(&r.ID, &blob, &r.SessionID, &mType, &r.Kind, &r.Category, &r.Tags, &r.SourceURL, &r.Content, &r.Importance, &r.HeatScore, &r.LastAccessedAt, &r.CreatedAt); err != nil {
				return nil, nil, err
			}
			r.Type = controlplane.MemoryType(mType)

			vec := decodeVec(blob, len(blob)/4)
			sim := cosineSim(queryVec, vec)

			// Boost score slightly using importance
			boostedSim := sim * (0.8 + 0.2*r.Importance)
			// Archived memories are included for full recall but ranked below
			// active (working/long_term) ones at equal relevance.
			if mType == "archive" {
				boostedSim *= archiveRankPenalty
			}
			// Harvested turns/tool-results are conversation echoes; rank them
			// below curated memories so facts and decisions surface first.
			if isTurnEchoTags(r.Tags) {
				boostedSim *= turnEchoRankPenalty
			}
			if boostedSim >= 0.3 {
				candidates = append(candidates, scored{record: r, score: boostedSim})
			}
		}

		// GraphRAG boost: pull in related memories via l2_relations edges
		candidates = s.boostWithRelationsLocked(ctx, candidates, limit*2)

		sort.Slice(candidates, func(i, j int) bool {
			return candidates[i].score > candidates[j].score
		})

		if len(candidates) > limit {
			candidates = candidates[:limit]
		}

		results := make([]controlplane.L2VaultRecord, len(candidates))
		heatIDs := make([]string, len(candidates))
		for i, c := range candidates {
			results[i] = c.record
			heatIDs[i] = c.record.ID
		}

		if len(results) > 0 {
			results, err = s.fallbackL3Search(ctx, results, queryText, limit)
			return results, heatIDs, err
		}
		// Vector search returned 0 results — fall through to keyword search below
		// This handles dimension mismatches (old 384-dim vs new 768-dim embeddings)
	}

	// Check L1 cache first for manual / working memory queries (supporting text filter)
	if queryText != "" {
		var l1Results []controlplane.L2VaultRecord
		for _, e := range s.l1Cache {
			match := strings.Contains(strings.ToLower(e.value.Content), strings.ToLower(queryText))
			if filterKind != "" && e.value.Kind != filterKind {
				match = false
			}
			if filterCategory != "" && e.value.Category != filterCategory {
				match = false
			}
			if match && e.value.Type != controlplane.MemoryArchive {
				e.heat += 1.0
				e.lastAccess = time.Now()
				l1Results = append(l1Results, e.value)
			}
		}
		if len(l1Results) > 0 {
			sort.Slice(l1Results, func(i, j int) bool {
				// Harvested turns/tool-results rank below curated memories at
				// equal relevance (same demotion as the vector/FTS paths).
				echoI, echoJ := isTurnEchoTags(l1Results[i].Tags), isTurnEchoTags(l1Results[j].Tags)
				if echoI != echoJ {
					return !echoI
				}
				return l1Results[i].Importance > l1Results[j].Importance
			})
			if len(l1Results) > limit {
				l1Results = l1Results[:limit]
			}
			return l1Results, nil, nil
		}
	}

	// Fall back to keyword search (using FTS5 with LIKE fallback)
	var args []interface{}
	sqlQuery := `
		SELECT id, session_id, memory_type, memory_kind, category, tags, source_url, content, importance, heat_score, last_accessed_at, created_at
		FROM l2_vault
		WHERE 1=1
	`
	useFTS := false
	if queryText != "" {
		cleanExpr := NormalizeFTS5Query(queryText)
		if cleanExpr != "" {
			runVaultFTS := func(expr string) ([]controlplane.L2VaultRecord, []string, error) {
				ftsQuery := sqlQuery + " AND id IN (SELECT id FROM l2_vault_fts WHERE content MATCH ?)"
				var ftsArgs []interface{}
				ftsArgs = append(ftsArgs, expr)
				if filterKind != "" {
					ftsQuery += " AND memory_kind = ?"
					ftsArgs = append(ftsArgs, filterKind)
				}
				if filterCategory != "" {
					ftsQuery += " AND category = ?"
					ftsArgs = append(ftsArgs, filterCategory)
				}
				ftsQuery += " ORDER BY (memory_type = 'archive') ASC, (tags LIKE '%system:turn%' OR tags LIKE '%system:tool_result%') ASC, importance DESC, heat_score DESC, created_at DESC LIMIT ?"
				ftsArgs = append(ftsArgs, limit)

				rows, qErr := s.db.QueryContext(ctx, ftsQuery, ftsArgs...)
				if qErr != nil {
					return nil, nil, qErr
				}
				defer rows.Close()
				var res []controlplane.L2VaultRecord
				var hIDs []string
				for rows.Next() {
					var r controlplane.L2VaultRecord
					var mType string
					if sErr := rows.Scan(&r.ID, &r.SessionID, &mType, &r.Kind, &r.Category, &r.Tags, &r.SourceURL, &r.Content, &r.Importance, &r.HeatScore, &r.LastAccessedAt, &r.CreatedAt); sErr != nil {
						return nil, nil, sErr
					}
					r.Type = controlplane.MemoryType(mType)
					res = append(res, r)
					hIDs = append(hIDs, r.ID)
				}
				if rErr := rows.Err(); rErr != nil {
					return nil, nil, rErr
				}
				return res, hIDs, nil
			}

			results, heatIDs, ftsErr := runVaultFTS(cleanExpr)
			if ftsErr != nil {
				if quoted := safeQuoteAllTokens(queryText); quoted != "" && quoted != cleanExpr {
					results, heatIDs, ftsErr = runVaultFTS(quoted)
				}
			}
			if ftsErr == nil && len(results) == 0 {
				if orExpr := buildORFallbackFTS5Query(queryText); orExpr != "" && orExpr != cleanExpr {
					if orRes, orHeat, orErr := runVaultFTS(orExpr); orErr == nil {
						results, heatIDs = orRes, orHeat
					}
				}
			}
			if ftsErr == nil {
				useFTS = true
				if len(results) == 0 {
					l3Res, l3Err := s.fallbackL3Search(ctx, results, queryText, limit)
					return l3Res, nil, l3Err
				}
				return results, heatIDs, nil
			}
		}
	}

	// Fallback to LIKE query if FTS wasn't used
	if !useFTS {
		if queryText != "" {
			sqlQuery += " AND content LIKE ?"
			args = append(args, "%"+queryText+"%")
		}
		if filterKind != "" {
			sqlQuery += " AND memory_kind = ?"
			args = append(args, filterKind)
		}
		if filterCategory != "" {
			sqlQuery += " AND category = ?"
			args = append(args, filterCategory)
		}
		sqlQuery += " ORDER BY (memory_type = 'archive') ASC, importance DESC, heat_score DESC, created_at DESC LIMIT ?"
		args = append(args, limit)

		rows, err := s.db.QueryContext(ctx, sqlQuery, args...)
		if err != nil {
			return nil, nil, fmt.Errorf("memorystore search: %w", err)
		}
		defer rows.Close()

		var results []controlplane.L2VaultRecord
		var heatIDs []string
		for rows.Next() {
			var r controlplane.L2VaultRecord
			var mType string
			if err := rows.Scan(&r.ID, &r.SessionID, &mType, &r.Kind, &r.Category, &r.Tags, &r.SourceURL, &r.Content, &r.Importance, &r.HeatScore, &r.LastAccessedAt, &r.CreatedAt); err != nil {
				return nil, nil, err
			}
			r.Type = controlplane.MemoryType(mType)
			results = append(results, r)
			heatIDs = append(heatIDs, r.ID)
		}

		results, err = s.fallbackL3Search(ctx, results, queryText, limit)
		return results, heatIDs, err
	}

	results, err := s.fallbackL3Search(ctx, nil, queryText, limit)
	return results, nil, err
}

func (s *VectorStore) fallbackL3Search(ctx context.Context, results []controlplane.L2VaultRecord, queryText string, limit int) ([]controlplane.L2VaultRecord, error) {
	if len(results) > 0 || queryText == "" || s.coldArchive == nil {
		return results, nil
	}
	s.mu.Unlock()
	defer s.mu.Lock()
	coldResults, err := s.coldArchive.SearchCold(ctx, queryText, limit)
	if err != nil {
		return results, nil
	}
	for _, r := range coldResults {
		promoted, err := s.coldArchive.Promote(ctx, r.ID)
		if err == nil && promoted != nil {
			errCommit := s.Commit(ctx, *promoted)
			if errCommit != nil {
				fmt.Printf("Warning: fallbackL3Search: failed to promote memory %s back to L2: %v\n", promoted.ID, errCommit)
			}
			results = append(results, *promoted)
		}
	}
	return results, nil
}

func (s *VectorStore) ReinforceMemory(ctx context.Context, id string, success bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var heatScore, importance float64
	err := s.db.QueryRowContext(ctx, "SELECT heat_score, importance FROM l2_vault WHERE id = ?", id).Scan(&heatScore, &importance)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return err
	}

	if success {
		heatScore = math.Min(100.0, heatScore+15.0)
		importance = math.Min(1.0, importance+0.1)
	} else {
		heatScore = math.Max(0.0, heatScore-20.0)
		importance = math.Max(0.0, importance-0.2)
	}

	_, err = s.db.ExecContext(ctx, "UPDATE l2_vault SET heat_score = ?, importance = ?, last_accessed_at = CURRENT_TIMESTAMP WHERE id = ?", heatScore, importance, id)
	return err
}

func (s *VectorStore) GetVaultRecordCount(ctx context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM l2_vault").Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("GetVaultRecordCount: %w", err)
	}
	return count, nil
}

// incrementHeatBatch updates heat_score and last_accessed_at in a single SQL
// statement outside s.mu. Combined with column-scoped FTS AFTER UPDATE triggers
// (which do not fire on heat_score/last_accessed_at changes), this eliminates
// N-per-search write transactions and FTS5 re-tokenization on recall queries.
func (s *VectorStore) incrementHeatBatch(ctx context.Context, ids []string) {
	if len(ids) == 0 || s.db == nil {
		return
	}
	const chunkSize = 400
	for start := 0; start < len(ids); start += chunkSize {
		end := start + chunkSize
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]
		ph := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		_, _ = s.db.ExecContext(ctx, `
			UPDATE l2_vault
			SET heat_score = MIN(100.0, heat_score + 10.0),
			    last_accessed_at = CURRENT_TIMESTAMP
			WHERE id IN (`+ph+`)
		`, args...)
	}
}

func (s *VectorStore) ApplyDecay(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// heat_score = heat_score * exp(-0.0288 * hours_since_access)
	_, err := s.db.ExecContext(ctx, `
		UPDATE l2_vault
		SET heat_score = heat_score * exp(-0.0288 * (julianday('now') - julianday(last_accessed_at)) * 24.0)
		WHERE memory_type != 'archive'
	`)
	if err != nil {
		return fmt.Errorf("apply decay: %w", err)
	}

	// Promote: Working memories with a heat > 80 move to long_term
	_, err = s.db.ExecContext(ctx, `
		UPDATE l2_vault
		SET memory_type = 'long_term'
		WHERE heat_score > 80.0 AND memory_type = 'working'
	`)
	if err != nil {
		return fmt.Errorf("promotion: %w", err)
	}

	// Demote: long_term memories with a heat < 20 move to the archive (L3)
	_, err = s.db.ExecContext(ctx, `
		UPDATE l2_vault
		SET memory_type = 'archive'
		WHERE heat_score < 20.0 AND memory_type = 'long_term'
	`)

	return err
}

func (s *VectorStore) GetAllVaultRecords(ctx context.Context, limit int) ([]controlplane.L2VaultRecord, error) {
	if s.db == nil {
		return nil, fmt.Errorf("vector store db uninitialized")
	}
	if limit <= 0 {
		limit = 1000
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, session_id, memory_type, memory_kind, category, tags, source_url, content, importance, heat_score, last_accessed_at, created_at
		FROM l2_vault
		ORDER BY created_at DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("GetAllVaultRecords: %w", err)
	}
	defer rows.Close()

	var results []controlplane.L2VaultRecord
	for rows.Next() {
		var r controlplane.L2VaultRecord
		var mType string
		if err := rows.Scan(&r.ID, &r.SessionID, &mType, &r.Kind, &r.Category, &r.Tags, &r.SourceURL, &r.Content, &r.Importance, &r.HeatScore, &r.LastAccessedAt, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Type = controlplane.MemoryType(mType)
		results = append(results, r)
	}

	return results, rows.Err()
}

// Helpers for Vector Encoding and Cosine Similarity

// DerivedVecBlob renders content's deterministic fallback embedding in
// vec_l2_vault's BLOB format. The portability importer calls it to rebuild
// derived rows SYNCHRONOUSLY (spec §6.6: no silent unembedded gaps — the
// 369-row gap class); the live write path later upgrades real semantic
// vectors through the embed queue. Exported so import never duplicates the
// encoder (one encodeVec path, per the combine-redundant-paths rule).
func DerivedVecBlob(content string) []byte {
	return encodeVec(simpleEmbed(content, fallbackDim))
}

func encodeVec(v []float32) []byte {
	buf := make([]byte, len(v)*4)
	for i, f := range v {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(f))
	}
	return buf
}

func decodeVec(buf []byte, dim int) []float32 {
	if len(buf) < dim*4 {
		dim = len(buf) / 4
	}
	v := make([]float32, dim)
	for i := 0; i < dim; i++ {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(buf[i*4:]))
	}
	return v
}

func cosineSim(a, b []float32) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot, nA, nB float64
	for i := range a {
		af := float64(a[i])
		bf := float64(b[i])
		dot += af * bf
		nA += af * af
		nB += bf * bf
	}
	if nA == 0 || nB == 0 {
		return 0
	}
	return dot / (math.Sqrt(nA) * math.Sqrt(nB))
}

// AddRelation creates or updates a relational edge between two L2 memories (GraphRAG relation mapping).
// Also dual-writes to RelationStore (memory_relations) so both tables stay in sync.
func (s *VectorStore) AddRelation(ctx context.Context, sourceID, targetID, relType string, weight float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO l2_relations (source_id, target_id, relation_type, weight)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(source_id, target_id, relation_type) DO UPDATE SET weight = excluded.weight
	`, sourceID, targetID, relType, weight)
	if err != nil {
		return err
	}

	// Dual-write to memory_relations (RelationStore) when available
	if s.relationStore != nil {
		_, _ = s.db.ExecContext(ctx, `
			INSERT INTO memory_relations (source_id, target_id, rel_type, weight, metadata)
			VALUES (?, ?, ?, ?, '{}')
			ON CONFLICT(source_id, target_id, rel_type) DO UPDATE SET weight = excluded.weight
		`, sourceID, targetID, relType, weight)
	}
	return nil
}

// RemoveRelation deletes a relational edge from both tables (the exact
// inverse of AddRelation's dual-write, so neither table can leak an edge the
// other has forgotten). Mirrors AddRelation's field-name alias contract.
func (s *VectorStore) RemoveRelation(ctx context.Context, sourceID, targetID, relType string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.db.ExecContext(ctx, `
		DELETE FROM l2_relations
		WHERE source_id = ? AND target_id = ? AND relation_type = ?
	`, sourceID, targetID, relType); err != nil {
		return err
	}
	// Keep the RelationStore mirror in sync; its schema names rel_type.
	if s.relationStore != nil {
		_, _ = s.db.ExecContext(ctx, `
			DELETE FROM memory_relations
			WHERE source_id = ? AND target_id = ? AND rel_type = ?
		`, sourceID, targetID, relType)
	}
	return nil
}

// GetRelations returns all incoming and outgoing relations for a specific memory ID.
func (s *VectorStore) GetRelations(ctx context.Context, id string) ([]controlplane.L2Relation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.QueryContext(ctx, `
		SELECT source_id, target_id, relation_type, weight
		FROM l2_relations
		WHERE source_id = ? OR target_id = ?
	`, id, id)
	if err != nil {
		return nil, fmt.Errorf("GetRelations: %w", err)
	}
	defer rows.Close()

	var rels []controlplane.L2Relation
	for rows.Next() {
		var r controlplane.L2Relation
		if err := rows.Scan(&r.SourceID, &r.TargetID, &r.RelationType, &r.Weight); err != nil {
			return nil, err
		}
		rels = append(rels, r)
	}
	return rels, nil
}

// ForgettingCurveDecay applies Ebbinghaus biomimetic decay to the heat score of all non-archived memories
// based on the hours elapsed since last_accessed_at: Heat = Heat * exp(-0.0288 * hours_since_access).
//
// Lock discipline: s.mu is held only for short snapshot queries and for
// individual batch UPDATEs (<=500 ids). It is released between batches so
// Commit() writers interleave instead of blocking for the whole pass.
// The decay statement recomputes 'now' per execution and is NOT idempotent,
// so the candidate id set is snapshotted once up front and each id is
// updated exactly once, in a single batch.
func (s *VectorStore) ForgettingCurveDecay(ctx context.Context) error {
	// Phase 1: snapshot decay candidate ids under a short lock.
	s.mu.Lock()
	var decayIDs []string
	idRows, err := s.db.QueryContext(ctx, `
		SELECT id FROM l2_vault WHERE memory_type != 'archive' ORDER BY id
	`)
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("ForgettingCurveDecay: %w", err)
	}
	for idRows.Next() {
		var id string
		if err := idRows.Scan(&id); err != nil {
			idRows.Close()
			s.mu.Unlock()
			return fmt.Errorf("ForgettingCurveDecay: %w", err)
		}
		decayIDs = append(decayIDs, id)
	}
	idRows.Close()
	s.mu.Unlock()

	// Phase 2: apply the heat decay per id batch, releasing s.mu between
	// batches. The memory_type condition is re-checked per batch so a row
	// whose state changed mid-pass keeps the original statement's semantics.
	const decayBatchSize = 500
	for start := 0; start < len(decayIDs); start += decayBatchSize {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := start + decayBatchSize
		if end > len(decayIDs) {
			end = len(decayIDs)
		}
		batch := decayIDs[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(batch)), ",")
		args := make([]any, len(batch))
		for i, id := range batch {
			args[i] = id
		}
		s.mu.Lock()
		_, err := s.db.ExecContext(ctx, `
			UPDATE l2_vault
			SET heat_score = heat_score * exp(-0.0288 * (julianday('now') - julianday(last_accessed_at)) * 24.0)
			WHERE memory_type != 'archive' AND id IN (`+placeholders+`)
		`, args...)
		s.mu.Unlock()
		if err != nil {
			return fmt.Errorf("ForgettingCurveDecay: %w", err)
		}
		runtime.Gosched()
		time.Sleep(time.Millisecond)
	}

	// Archive demotion: long_term memories with a heat score < 20.0 move to
	// archive. Same snapshot-then-batch pattern (post-decay heat values).
	s.mu.Lock()
	var demoteIDs []string
	dRows, err := s.db.QueryContext(ctx, `
		SELECT id FROM l2_vault WHERE heat_score < 20.0 AND memory_type = 'long_term' ORDER BY id
	`)
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("ForgettingCurveDecay archive promotion: %w", err)
	}
	for dRows.Next() {
		var id string
		if err := dRows.Scan(&id); err != nil {
			dRows.Close()
			s.mu.Unlock()
			return fmt.Errorf("ForgettingCurveDecay archive promotion: %w", err)
		}
		demoteIDs = append(demoteIDs, id)
	}
	dRows.Close()
	s.mu.Unlock()

	for start := 0; start < len(demoteIDs); start += decayBatchSize {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := start + decayBatchSize
		if end > len(demoteIDs) {
			end = len(demoteIDs)
		}
		batch := demoteIDs[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(batch)), ",")
		args := make([]any, len(batch))
		for i, id := range batch {
			args[i] = id
		}
		s.mu.Lock()
		_, err := s.db.ExecContext(ctx, `
			UPDATE l2_vault
			SET memory_type = 'archive'
			WHERE heat_score < 20.0 AND memory_type = 'long_term' AND id IN (`+placeholders+`)
		`, args...)
		s.mu.Unlock()
		if err != nil {
			return fmt.Errorf("ForgettingCurveDecay archive promotion: %w", err)
		}
		runtime.Gosched()
		time.Sleep(time.Millisecond)
	}

	// Archive demotion to L3 Cold Archive: memories with heat score < 10.0
	// move to L3. Processed in snapshot batches of 100: the cold-archive
	// writes happen outside s.mu; the L2 deletes for a batch take s.mu once.
	if s.coldArchive != nil {
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			s.mu.Lock()
			rows, err := s.db.QueryContext(ctx, `
				SELECT id, session_id, memory_type, memory_kind, category, tags, source_url, content, importance, heat_score, last_accessed_at, created_at
				FROM l2_vault
				WHERE heat_score < 10.0 AND memory_type != 'archive'
				ORDER BY id LIMIT 100
			`)
			if err != nil {
				s.mu.Unlock()
				break
			}
			var records []controlplane.L2VaultRecord
			for rows.Next() {
				var r controlplane.L2VaultRecord
				var mType string
				if err := rows.Scan(&r.ID, &r.SessionID, &mType, &r.Kind, &r.Category, &r.Tags, &r.SourceURL, &r.Content, &r.Importance, &r.HeatScore, &r.LastAccessedAt, &r.CreatedAt); err == nil {
					r.Type = controlplane.MemoryType(mType)
					records = append(records, r)
				}
			}
			rows.Close()
			s.mu.Unlock()

			if len(records) == 0 {
				break
			}

			var archivedIDs []string
			for _, r := range records {
				if errArchive := s.coldArchive.Archive(ctx, r); errArchive == nil {
					archivedIDs = append(archivedIDs, r.ID)
				}
			}
			if len(archivedIDs) == 0 {
				// No progress (every Archive call failed): stop rather than
				// re-snapshotting the same batch forever. Matches the original
				// behavior of leaving un-archivable records in L2.
				break
			}
			s.mu.Lock()
			for _, id := range archivedIDs {
				_, _ = s.db.ExecContext(ctx, `DELETE FROM l2_vault WHERE id = ?`, id)
				_, _ = s.db.ExecContext(ctx, `DELETE FROM vec_l2_vault WHERE id = ?`, id)
				_, _ = s.db.ExecContext(ctx, `DELETE FROM l2_vault_fts WHERE id = ?`, id)
				delete(s.l1Cache, id)
			}
			s.mu.Unlock()
			runtime.Gosched()
			time.Sleep(time.Millisecond)
		}
	}

	return nil
}

// ConsolidateMemories performs semantic consolidation. It finds pairs of memories with similar content (using Jaccard similarity threshold > 0.8) and merges them.
//
// Lock discipline: s.mu is held only for the initial snapshot and for apply
// batches of <=50 merges. The O(n^2) pairwise Jaccard scan runs entirely in
// memory with no lock held, so Commit() writers are no longer starved for
// the duration of the pass. Each planned merge is re-validated against the
// live rows before it is applied — if either row changed or vanished since
// the snapshot, the pair is skipped and the concurrent writer wins.
func (s *VectorStore) ConsolidateMemories(ctx context.Context) error {
	type rawRecord struct {
		ID         string
		Content    string
		HeatScore  float64
		Importance float64
		Kind       string
		Category   string
	}

	// Phase 1: snapshot candidate rows under a short lock, then release.
	s.mu.Lock()
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, content, COALESCE(heat_score, 0.0), COALESCE(importance, 0.0), memory_kind, category
		FROM l2_vault
		WHERE memory_type != 'archive'
	`)
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("ConsolidateMemories fetch: %w", err)
	}
	var recs []rawRecord
	for rows.Next() {
		var r rawRecord
		if err := rows.Scan(&r.ID, &r.Content, &r.HeatScore, &r.Importance, &r.Kind, &r.Category); err != nil {
			rows.Close()
			s.mu.Unlock()
			return err
		}
		recs = append(recs, r)
	}
	rows.Close()
	s.mu.Unlock()

	// Phase 2: compute the merge plan in memory (no lock held). The pairwise
	// Jaccard logic and thresholds are unchanged from the original pass.
	jaccardSim := func(s1, s2 string) float64 {
		w1 := strings.Fields(strings.ToLower(s1))
		w2 := strings.Fields(strings.ToLower(s2))
		set1 := make(map[string]bool)
		set2 := make(map[string]bool)
		for _, w := range w1 {
			set1[w] = true
		}
		for _, w := range w2 {
			set2[w] = true
		}
		intersect := 0
		for w := range set1 {
			if set2[w] {
				intersect++
			}
		}
		union := len(set1) + len(set2) - intersect
		if union == 0 {
			return 0
		}
		return float64(intersect) / float64(union)
	}

	type mergePlan struct {
		SurvivorID           string
		MergedID             string
		ExpectedSurvivorText string // survivor content before this merge (snapshot or prior plan step)
		ExpectedMergedText   string // merged row content at snapshot time
		NewContent           string
		NewHeat              float64
		NewImportance        float64
	}
	var plan []mergePlan
	merged := make(map[string]bool)

	for i := 0; i < len(recs); i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if merged[recs[i].ID] {
			continue
		}
		for j := i + 1; j < len(recs); j++ {
			if merged[recs[j].ID] {
				continue
			}

			sim := jaccardSim(recs[i].Content, recs[j].Content)
			if sim > 0.8 {
				// Merge j into i
				// Combine content, boost heat/importance
				newContent := recs[i].Content
				if len(recs[j].Content) > len(recs[i].Content) {
					newContent = recs[j].Content
				}
				newHeat := math.Min(100.0, recs[i].HeatScore+recs[j].HeatScore*0.5)
				newImportance := math.Min(1.0, recs[i].Importance+0.1)

				plan = append(plan, mergePlan{
					SurvivorID:           recs[i].ID,
					MergedID:             recs[j].ID,
					ExpectedSurvivorText: recs[i].Content,
					ExpectedMergedText:   recs[j].Content,
					NewContent:           newContent,
					NewHeat:              newHeat,
					NewImportance:        newImportance,
				})

				merged[recs[j].ID] = true
				recs[i].Content = newContent
				recs[i].HeatScore = newHeat
				recs[i].Importance = newImportance
			}
		}
	}

	// Phase 3: apply the plan in batches of <=50 merges. Each batch takes
	// s.mu, re-validates both rows against the snapshot, applies the same
	// update/relation/delete statements as the original pass, then releases
	// s.mu and yields so queued writers interleave between batches.
	const mergeBatchSize = 50
	for start := 0; start < len(plan); start += mergeBatchSize {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := start + mergeBatchSize
		if end > len(plan) {
			end = len(plan)
		}
		batch := plan[start:end]

		s.mu.Lock()
		for _, m := range batch {
			// Re-validate: both rows must still exist with the content the
			// plan was computed from. A concurrent write wins; skip the pair.
			var survivorText, mergedText string
			errSurvivor := s.db.QueryRowContext(ctx, `SELECT content FROM l2_vault WHERE id = ?`, m.SurvivorID).Scan(&survivorText)
			errMerged := s.db.QueryRowContext(ctx, `SELECT content FROM l2_vault WHERE id = ?`, m.MergedID).Scan(&mergedText)
			if errSurvivor != nil || errMerged != nil {
				continue
			}
			if survivorText != m.ExpectedSurvivorText || mergedText != m.ExpectedMergedText {
				continue
			}

			_, err = s.db.ExecContext(ctx, `
				UPDATE l2_vault
				SET content = ?, heat_score = ?, importance = ?, last_accessed_at = CURRENT_TIMESTAMP
				WHERE id = ?
			`, m.NewContent, m.NewHeat, m.NewImportance, m.SurvivorID)
			if err != nil {
				s.mu.Unlock()
				return fmt.Errorf("ConsolidateMemories update: %w", err)
			}

			// Copy relations of the merged row to the survivor, then delete it
			_, err = s.db.ExecContext(ctx, `
				UPDATE l2_relations
				SET source_id = ?
				WHERE source_id = ?
			`, m.SurvivorID, m.MergedID)
			if err != nil {
				s.mu.Unlock()
				return err
			}
			_, err = s.db.ExecContext(ctx, `
				UPDATE l2_relations
				SET target_id = ?
				WHERE target_id = ?
			`, m.SurvivorID, m.MergedID)
			if err != nil {
				s.mu.Unlock()
				return err
			}

			_, err = s.db.ExecContext(ctx, "DELETE FROM l2_vault WHERE id = ?", m.MergedID)
			if err != nil {
				s.mu.Unlock()
				return err
			}
			_, err = s.db.ExecContext(ctx, "DELETE FROM vec_l2_vault WHERE id = ?", m.MergedID)
			if err != nil {
				s.mu.Unlock()
				return err
			}
		}
		s.mu.Unlock()

		runtime.Gosched()
		time.Sleep(time.Millisecond)
	}

	return nil
}

// MentalModelReflection synthesizes recent experiences into generalized rules/facts
func (s *VectorStore) MentalModelReflection(ctx context.Context) error {
	s.mu.Lock()
	// Fetch recent non-reflection memories
	rows, err := s.db.QueryContext(ctx, `
		SELECT content FROM l2_vault
		WHERE memory_kind != 'reflection' AND memory_type != 'archive'
		ORDER BY last_accessed_at DESC LIMIT 20
	`)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	defer rows.Close()

	var memories []string
	for rows.Next() {
		var content string
		if err := rows.Scan(&content); err == nil {
			memories = append(memories, content)
		}
	}

	if len(memories) == 0 {
		return nil
	}

	// Prepare LLM prompt
	prompt := "You are a mental model synthesizer. Review the following recent experiences and facts from the project:\n\n"
	for _, m := range memories {
		prompt += fmt.Sprintf("- %s\n", m)
	}
	prompt += "\nSynthesize them into 1-3 generalized facts, project rules, or mental model guidelines. Return ONLY the new synthesized items, one per line, starting with 'Fact:' or 'Guideline:'. Do not write any preamble, explanation, or markdown formatting."

	// Call LLM
	messages := []ai.Message{
		{Role: "user", Content: prompt},
	}
	resp, err := ai.AutoRoute(ctx, messages)
	if err != nil {
		return fmt.Errorf("MentalModelReflection: AutoRoute failed: %w", err)
	}

	lines := strings.Split(resp.Content, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "Fact:") || strings.HasPrefix(line, "Guideline:") {
			// Commit the reflection back to database
			entry := controlplane.L2VaultRecord{
				ID:         fmt.Sprintf("reflect-%d", time.Now().UnixNano()),
				SessionID:  "system",
				Type:       controlplane.MemoryLongTerm,
				Kind:       "reflection",
				Category:   "synthesized",
				Content:    line,
				Importance: 0.8,
				HeatScore:  80.0,
				CreatedAt:  controlplane.Now(),
			}
			_ = s.Commit(ctx, entry)
		}
	}

	return nil
}

func (s *VectorStore) RelationStore() *RelationStore {
	return s.relationStore
}

// MigrateScratchpadToL2 reads all scratchpad entries and commits them as L2 vault records.
// This promotes ephemeral scratchpad knowledge into the semantic search index.
func (s *VectorStore) MigrateScratchpadToL2(ctx context.Context) (int, error) {
	entries, err := s.GetScratchpadMap(ctx)
	if err != nil {
		return 0, fmt.Errorf("MigrateScratchpadToL2: %w", err)
	}

	migrated := 0
	for key, value := range entries {
		if strings.TrimSpace(value) == "" {
			continue
		}
		entry := controlplane.L2VaultRecord{
			ID:         fmt.Sprintf("scratchpad-%s", key),
			SessionID:  "system",
			Type:       controlplane.MemoryLongTerm,
			Kind:       "fact",
			Category:   "scratchpad",
			Tags:       fmt.Sprintf("scratchpad,%s", key),
			Content:    fmt.Sprintf("[%s] %s", key, value),
			Importance: 0.7,
			HeatScore:  60.0,
			CreatedAt:  controlplane.Now(),
		}
		if err := s.Commit(ctx, entry); err != nil {
			fmt.Printf("Warning: MigrateScratchpadToL2: failed to commit key %s: %v\n", key, err)
			continue
		}
		migrated++
	}
	return migrated, nil
}

// ReEmbedAll re-embeds all L2 vault records using the bundled local embedder.
// Intended for one-time migration from hash-based to semantic embeddings.
// Returns (updated, skipped, errors) counts.
func (s *VectorStore) ReEmbedAll(ctx context.Context) (int, int, int) {
	s.mu.Lock()
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.id, l.content, COALESCE(LENGTH(v.embedding), 0) as emb_len
		FROM l2_vault l
		LEFT JOIN vec_l2_vault v ON v.id = l.id
		WHERE l.content != ''
	`)
	s.mu.Unlock()
	if err != nil {
		fmt.Printf("ReEmbedAll: query error: %v\n", err)
		return 0, 0, 1
	}
	defer rows.Close()

	type reEmbedTarget struct {
		ID      string
		Content string
		EmbLen  int
	}
	var targets []reEmbedTarget
	for rows.Next() {
		var t reEmbedTarget
		if err := rows.Scan(&t.ID, &t.Content, &t.EmbLen); err == nil {
			targets = append(targets, t)
		}
	}

	updated, skipped, errs := 0, 0, 0
	for _, t := range targets {
		// 384-dim means already embedded with the local model (post-migration).
		if t.EmbLen == localEmbedDim*4 {
			skipped++
			continue
		}

		vec := localEmbed(ctx, t.Content)
		if vec == nil {
			skipped++ // local model unavailable for this one
			continue
		}

		s.mu.Lock()
		_, err := s.db.ExecContext(ctx, `
			INSERT OR REPLACE INTO vec_l2_vault (embedding, id) VALUES (?, ?)
		`, encodeVec(vec), t.ID)
		s.mu.Unlock()

		if err != nil {
			fmt.Printf("ReEmbedAll: update error for %s: %v\n", t.ID, err)
			errs++
		} else {
			updated++
			// Keep the in-process matrix current per-row — the same contract the
			// commit path honours via vecCacheRefresh. Without this, re-indexed
			// vectors stayed invisible to search until the next full cache reload
			// (the pre-2026-12-07 behaviour).
			s.vecCacheRefresh(ctx, t.ID)
		}
	}

	return updated, skipped, errs
}

// simpleEmbed generates a deterministic hash-based embedding vector from text.
// Uses SimHash: each word hashes to a dimension, accumulating +/- contributions.
// Not semantically meaningful, but enables cosine similarity for dedup/conflict detection.
func simpleEmbed(text string, dim int) []float32 {
	vec := make([]float32, dim)
	words := strings.Fields(strings.ToLower(text))
	for _, word := range words {
		// Simple hash: FNV-1a-like
		h := uint32(2166136261)
		for _, c := range word {
			h ^= uint32(c)
			h *= 16777619
		}
		idx := int(h % uint32(dim))
		if idx < 0 {
			idx = -idx
		}
		// Alternate +/- based on second hash bit
		if h&2 == 0 {
			vec[idx] += 1.0
		} else {
			vec[idx] -= 1.0
		}
	}
	// L2 normalize
	var norm float64
	for _, v := range vec {
		norm += float64(v) * float64(v)
	}
	if norm > 0 {
		norm = math.Sqrt(norm)
		for i := range vec {
			vec[i] = float32(float64(vec[i]) / norm)
		}
	}
	return vec
}

// --- Phase 1 step 4: WAL checkpointing + embedding durability -------------

const embedRetrySchemaSQL = `
CREATE TABLE IF NOT EXISTS embed_retry_queue (
	id TEXT PRIMARY KEY,
	content TEXT NOT NULL,
	attempts INTEGER NOT NULL DEFAULT 0,
	last_error TEXT NOT NULL DEFAULT '',
	queued_at TEXT NOT NULL DEFAULT ''
);
`

// embedRetryMaxAttempts bounds the drain: a row that keeps failing after
// this many drain attempts is dropped and counted as a dead letter.
const embedRetryMaxAttempts = 10

// enqueueEmbedRetry records a failed embedding insert for later draining.
// If the enqueue itself fails the vector is truly lost — count it as a dead
// letter instead of dropping it silently.
func (s *VectorStore) enqueueEmbedRetry(id, content string, cause error) {
	_, err := s.db.Exec(`
		INSERT INTO embed_retry_queue (id, content, attempts, last_error, queued_at)
		VALUES (?, ?, 1, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			attempts = embed_retry_queue.attempts + 1,
			last_error = excluded.last_error,
			queued_at = excluded.queued_at
	`, id, content, cause.Error(), time.Now().UTC().Format("2006-01-02 15:04:05"))
	if err != nil {
		s.embedDeadLetter.Add(1)
	}
}

// EmbedRetryStats reports (queued retries, dead letters) for hub status.
func (s *VectorStore) EmbedRetryStats(ctx context.Context) (int, uint64) {
	var pending int
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM embed_retry_queue`).Scan(&pending)
	return pending, s.embedDeadLetter.Load()
}

// DrainEmbedRetries retries up to limit queued embedding inserts, oldest
// first. Successful rows are deleted; failures bump attempts, and rows
// that exhaust embedRetryMaxAttempts are dropped into the dead-letter
// counter. Returns (drained, stillFailing).
func (s *VectorStore) DrainEmbedRetries(ctx context.Context, limit int) (int, int) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, content, attempts FROM embed_retry_queue ORDER BY queued_at ASC LIMIT ?`, limit)
	if err != nil {
		return 0, 0
	}
	type retryItem struct {
		id, content string
		attempts    int
	}
	var items []retryItem
	for rows.Next() {
		var it retryItem
		if rows.Scan(&it.id, &it.content, &it.attempts) == nil {
			items = append(items, it)
		}
	}
	rows.Close()
	if rows.Err() != nil {
		return 0, 0
	}
	drained, failing := 0, 0
	for _, it := range items {
		vec := localEmbed(ctx, it.content)
		if err := s.insertVec(it.id, vec, it.content); err != nil {
			failing++
			if it.attempts+1 >= embedRetryMaxAttempts {
				_, _ = s.db.ExecContext(ctx, `DELETE FROM embed_retry_queue WHERE id = ?`, it.id)
				s.embedDeadLetter.Add(1)
			} else {
				_, _ = s.db.ExecContext(ctx, `UPDATE embed_retry_queue SET attempts = attempts + 1, last_error = ? WHERE id = ?`, err.Error(), it.id)
			}
			continue
		}
		_, _ = s.db.ExecContext(ctx, `DELETE FROM embed_retry_queue WHERE id = ?`, it.id)
		s.vecCacheRefresh(ctx, it.id)
		drained++
	}
	return drained, failing
}

// WALBytes returns the current size of the WAL sidecar file (0 when the
// store is in-memory or no WAL exists yet).
func (s *VectorStore) WALBytes() int64 {
	if s.dbPath == "" || s.dbPath == ":memory:" {
		return 0
	}
	fi, err := os.Stat(s.dbPath + "-wal")
	if err != nil {
		return 0
	}
	return fi.Size()
}

// CheckpointWAL issues PRAGMA wal_checkpoint(TRUNCATE): committed frames
// are folded back into the main DB and the WAL file is truncated. Returns
// the number of checkpointed pages. A busy result (a reader holds the WAL)
// is partial progress, not an error — the error is non-nil only when the
// pragma itself fails.
func (s *VectorStore) CheckpointWAL(ctx context.Context) (int, error) {
	if s.dbPath == ":memory:" {
		return 0, nil
	}
	var busy, logPages, checkpointed int
	err := s.db.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &logPages, &checkpointed)
	if err != nil {
		return 0, fmt.Errorf("wal_checkpoint: %w", err)
	}
	return checkpointed, nil
}
