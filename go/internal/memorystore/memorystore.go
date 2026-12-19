package memorystore

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
)

// MemoryVersion is a single historical snapshot of a memory's content.
type MemoryVersion struct {
	Version   int       `json:"version"`
	Content   string    `json:"content"`
	ChangedAt time.Time `json:"changedAt"`
	Reason    string    `json:"reason,omitempty"` // "manual-update", "conflict-supersede", "import"
}

type Manager struct {
	path     string
	vs       *VectorStore
	versions map[string][]MemoryVersion // memory ID → version history (oldest first)
	verMu    sync.RWMutex
	enc      *MemoryEncryption
}

// NewManager builds the memory Manager around the given vector store.
// The serve process (httpapi.New) constructs ONE canonical VectorStore for
// memory.db and passes it here (Phase 1 step 4): the Manager used to open
// its own second handle on the same file, and the two handles' mutexes and
// single connections contended through the SQLite file lock — the
// contention that starved /api/memory/add commits into silent loss.
//
// A nil vs keeps the legacy behaviour (open a private store on the
// memory.db next to the JSON path) for non-server callers; a failed open
// leaves the manager in the same degraded nil-store mode as before.
func NewManager(path string, vs *VectorStore) *Manager {
	if vs == nil {
		// The path here is for the JSON file, but we'll use a SQLite DB next to it
		dbPath := filepath.Join(filepath.Dir(path), "memory.db")
		vs, _ = NewVectorStore(dbPath)
	}
	m := &Manager{path: path, vs: vs, versions: map[string][]MemoryVersion{}, enc: NewMemoryEncryption()}
	m.startSleepCycleEngine()
	m.startCheckpointEngine()
	return m
}

// startCheckpointEngine owns WAL hygiene and embedding-retry draining for
// the manager's store (Phase 1 step 4). Nothing ever issued wal_checkpoint
// before, so the WAL sat pinned at its high-water mark (124 MB) for the
// life of the process. The engine runs once at startup and every 15
// minutes from this manager-lifecycle goroutine — never on a request
// path. Partial checkpoint progress under reader load is normal and only
// logged.
func (m *Manager) startCheckpointEngine() {
	if m.vs == nil {
		return
	}
	go func() {
		run := func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			if pages, err := m.vs.CheckpointWAL(ctx); err != nil {
				fmt.Printf("MemoryCheckpoint: wal_checkpoint failed: %v\n", err)
			} else if pages > 0 {
				fmt.Printf("MemoryCheckpoint: checkpointed %d pages (wal now %d bytes)\n", pages, m.vs.WALBytes())
			}
			if drained, failing := m.vs.DrainEmbedRetries(ctx, 100); drained > 0 || failing > 0 {
				fmt.Printf("MemoryCheckpoint: embed retry drain: %d drained, %d failing\n", drained, failing)
			}
		}
		run()
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			run()
		}
	}()
}

func (m *Manager) startSleepCycleEngine() {
	if m.vs == nil {
		return
	}
	go func() {
		ctx := context.Background()
		limbo, limboErr := NewLimboVault(m.vs.db)
		if limboErr != nil {
			fmt.Printf("SleepCycle: L4 limbo unavailable: %v\n", limboErr)
			limbo = nil
		}

		// Run initial cycle on boot
		_ = m.vs.ForgettingCurveDecay(ctx)
		_ = m.vs.ConsolidateMemories(ctx)
		_ = m.vs.MentalModelReflection(ctx)
		if limbo != nil {
			_ = BuryOrphanedMemories(ctx, m.vs.db, limbo)
			_ = DreamCycle(ctx, m.vs.db)
		}

		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()

		for range ticker.C {
			_ = m.vs.ForgettingCurveDecay(ctx)
			_ = m.vs.ConsolidateMemories(ctx)
			_ = m.vs.MentalModelReflection(ctx)
			if limbo != nil {
				_ = BuryOrphanedMemories(ctx, m.vs.db, limbo)
				_ = DreamCycle(ctx, m.vs.db)
				// Hard-delete limbo entries older than 90 days
				n, _ := limbo.HardDelete(ctx, 90*24*time.Hour)
				if n > 0 {
					fmt.Printf("SleepCycle: purged %d old limbo entries\n", n)
				}
			}
		}
	}()
}

func (m *Manager) TriggerSleepCycle(ctx context.Context) error {
	if m.vs == nil {
		return fmt.Errorf("vector store uninitialized")
	}
	limbo, limboErr := NewLimboVault(m.vs.db)
	if limboErr != nil {
		limbo = nil
	}

	_ = m.vs.ForgettingCurveDecay(ctx)
	_ = m.vs.ConsolidateMemories(ctx)
	_ = m.vs.MentalModelReflection(ctx)
	if limbo != nil {
		_ = BuryOrphanedMemories(ctx, m.vs.db, limbo)
		_ = DreamCycle(ctx, m.vs.db)
		_, _ = limbo.HardDelete(ctx, 90*24*time.Hour)
	}
	return nil
}

func (m *Manager) GetScratchpad(ctx context.Context) (map[string]string, error) {
	if m.vs == nil {
		return nil, fmt.Errorf("vector store uninitialized")
	}
	return m.vs.GetScratchpadMap(ctx)
}

func (m *Manager) SetScratchpad(ctx context.Context, key, value string) error {
	if m.vs == nil {
		return fmt.Errorf("vector store uninitialized")
	}
	return m.vs.SetScratchpadValue(ctx, key, value)
}

// DB exposes the underlying vault connection (nil when the vector store
// never opened) — the seam the knowledge-graph store (kg.go) rides so the
// graph lives in the same SQLite as the vault: one file, one backup story.
func (m *Manager) DB() *sql.DB {
	if m.vs == nil {
		return nil
	}
	return m.vs.DB()
}

func (m *Manager) Close() error {
	if m.vs != nil {
		return m.vs.Close()
	}
	return nil
}

func (m *Manager) GetAll() ([]map[string]interface{}, error) {
	if m.vs == nil {
		return []map[string]interface{}{}, nil
	}

	// We'll return the L2 vault entries as a generic map for compatibility.
	// Use a direct (lock-free) listing instead of SemanticSearch so a wedged
	// embed lock (hung Ollama) can never block memory listing.
	results, err := m.vs.ListVault(context.Background(), 1000)
	if err != nil {
		return nil, err
	}

	var genericResults []map[string]interface{}
	for _, r := range results {
		content := r.Content
		if m.enc != nil && IsEncrypted(content) {
			if dec, err := m.enc.Decrypt(content); err == nil {
				content = dec
			}
		}
		genericResults = append(genericResults, map[string]interface{}{
			"id":               r.ID,
			"session_id":       r.SessionID,
			"type":             string(r.Type),
			"content":          content,
			"importance":       r.Importance,
			"heat_score":       r.HeatScore,
			"last_accessed_at": r.LastAccessedAt,
			"created_at":       r.CreatedAt,
		})
	}
	return genericResults, nil
}

func (m *Manager) GetMemories() []string {
	all, _ := m.GetAll()
	var contents []string
	for _, item := range all {
		if content, ok := item["content"].(string); ok {
			contents = append(contents, content)
		}
	}
	return contents
}

// AddMemory commits one memory and returns the commit error (Phase 1
// step 4): the error used to be discarded at the Commit call below, so
// callers reported success for writes that never landed. A nil store is
// an error too — the same contract GetScratchpad/SetScratchpad already
// used.
func (m *Manager) AddMemory(mem string) error {
	if m.vs == nil {
		return fmt.Errorf("vector store uninitialized")
	}

	// Ingest tier redaction (controlplane/secretredact.go): strip credential
	// shapes BEFORE DeriveMemID below — ids must derive over redacted
	// plaintext everywhere or cross-machine merge dedupe forks one memory
	// into two ids. Runs here (not just at the HTTP edges) because the
	// harvester/sleep-cycle paths call this directly; redaction is
	// idempotent, so double coverage costs nothing.
	mem, _ = controlplane.RedactForIngest(mem)

	// Encrypt content at rest if key is configured
	content := mem
	if m.enc != nil {
		if enc, err := m.enc.Encrypt(mem); err == nil {
			content = enc
		}
	}

	entry := controlplane.L2VaultRecord{
		// Plaintext-derived: the same fact keeps the same id even across
		// at-rest key rotations (controlplane.DeriveMemID — write-side
		// idempotence, 2026-12-08: the old mem-<unixnano> mint forked a new
		// row per call).
		ID:         controlplane.DeriveMemID(mem),
		SessionID:  "manual",
		Type:       controlplane.MemoryLongTerm,
		Content:    content,
		Importance: 0.5,
		CreatedAt:  controlplane.Now(),
	}
	return m.vs.Commit(context.Background(), entry)
}

// SystemNowUnixNano is a helper to get unique IDs
func SystemNowUnixNano() int64 {
	return controlplane.Now().UnixNano()
}

// RecordVersion stores a version snapshot for a memory before it is updated.
func (m *Manager) RecordVersion(id, content, reason string) {
	m.verMu.Lock()
	defer m.verMu.Unlock()
	ver := len(m.versions[id]) + 1
	m.versions[id] = append(m.versions[id], MemoryVersion{
		Version:   ver,
		Content:   content,
		ChangedAt: time.Now().UTC(),
		Reason:    reason,
	})
}

// VersionHistory returns the version snapshots for a memory (oldest first).
func (m *Manager) VersionHistory(id string) []MemoryVersion {
	m.verMu.RLock()
	defer m.verMu.RUnlock()
	h := m.versions[id]
	out := make([]MemoryVersion, len(h))
	copy(out, h)
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out
}

// GetVersion returns a specific historical version of a memory.
func (m *Manager) GetVersion(id string, version int) (*MemoryVersion, bool) {
	m.verMu.RLock()
	defer m.verMu.RUnlock()
	for i := range m.versions[id] {
		if m.versions[id][i].Version == version {
			return &m.versions[id][i], true
		}
	}
	return nil, false
}

// VersionedMemoryIDs returns IDs that have version history.
func (m *Manager) VersionedMemoryIDs() []string {
	m.verMu.RLock()
	defer m.verMu.RUnlock()
	ids := make([]string, 0, len(m.versions))
	for id := range m.versions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
