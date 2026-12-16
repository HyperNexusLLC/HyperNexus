// Package registry implements the hub's actor registry (HARNESS-STACK-SPEC
// §2.1-2.2): sessions, nodes, and services register with the kernel, send
// heartbeats, and expire to STALE at 3 missed heartbeats - marked, never
// deleted, so the audit trail keeps the corpse. The registry is kernel-owned
// state in its own SQLite file; the kernel process is the only writer.
//
// The store opens LAZILY on first use (the codebase convention for
// file-backed stores constructed in httpapi.New: an eager open leaves the
// file locked and breaks temp-dir cleanup in tests, and a failed open must
// degrade, never crash the kernel).
package registry

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/database"
)

var (
	ErrNotFound   = errors.New("registry record not found")
	ErrInvalidReq = errors.New("invalid registration")
)

// Record is one registration: {id, kind, name, machine, owner,
// capabilities[], build, registered_at, last_heartbeat, ttl} per spec §2.1,
// plus the node it registered with and its lifecycle status.
type Record struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"` // session | node | service | tool
	Name          string   `json:"name"`
	Machine       string   `json:"machine,omitempty"`
	NodeID        string   `json:"nodeId"`
	Owner         string   `json:"owner,omitempty"`
	Capabilities  []string `json:"capabilities,omitempty"`
	Build         string   `json:"build,omitempty"`
	RegisteredAt  int64    `json:"registeredAt"` // unix seconds
	LastHeartbeat int64    `json:"lastHeartbeat"`
	TTLSec        int      `json:"ttlSec"`
	Status        string   `json:"status"` // active | stale | deregistered
}

type Service struct {
	mu       sync.Mutex
	dbPath   string
	self     *RegisterRequest // optional node self-record, applied on first open
	db       *sql.DB
	openErr  error
}

// RegisterRequest is the register call's payload. ID may be empty (the
// registry mints one); a re-register with an existing ID refreshes the
// record and revives it from stale.
type RegisterRequest struct {
	ID           string   `json:"id,omitempty"`
	Kind         string   `json:"kind"`
	Name         string   `json:"name"`
	Machine      string   `json:"machine,omitempty"`
	NodeID       string   `json:"nodeId"`
	Owner        string   `json:"owner,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
	Build        string   `json:"build,omitempty"`
	TTLSec       int      `json:"ttlSec,omitempty"`
}

const defaultTTLSec = 90 // 3 missed heartbeats at the 30s cadence (spec §2.1)

// New records the store path (and an optional self-registration for the
// owning node) without opening the file yet.
func New(dbPath string, self *RegisterRequest) (*Service, error) {
	if dbPath == "" {
		return nil, fmt.Errorf("registry: empty db path")
	}
	return &Service{dbPath: dbPath, self: self}, nil
}

// ensureOpen opens and migrates the store on first use. Callers hold s.mu.
func (s *Service) ensureOpen() error {
	if s.db != nil {
		return nil
	}
	if s.openErr != nil {
		return s.openErr
	}
	db, err := database.Open("sqlite", s.dbPath)
	if err != nil {
		s.openErr = fmt.Errorf("registry: open %s: %w", s.dbPath, err)
		return s.openErr
	}
	s.db = db
	if err := s.migrate(); err != nil {
		s.openErr = err
		return s.openErr
	}
	if s.self != nil {
		self := *s.self
		s.self = nil
		if _, err := s.registerLocked(self); err != nil {
			// Self-registration failure must not break the registry itself.
			fmt.Printf("[Registry] node self-registration failed: %v\n", err)
		}
	}
	return nil
}

func (s *Service) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}

func (s *Service) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS registrations (
	id TEXT PRIMARY KEY,
	kind TEXT NOT NULL,
	name TEXT NOT NULL,
	machine TEXT,
	node_id TEXT NOT NULL,
	owner TEXT,
	capabilities TEXT,
	build TEXT,
	registered_at INTEGER NOT NULL,
	last_heartbeat INTEGER NOT NULL,
	ttl_sec INTEGER NOT NULL,
	status TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_registrations_status ON registrations(status);
CREATE INDEX IF NOT EXISTS idx_registrations_kind ON registrations(kind);
`)
	if err != nil {
		return fmt.Errorf("registry: migrate: %w", err)
	}
	return nil
}

func randomID(kind string) string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%s-%d", kind, time.Now().UnixNano())
	}
	return kind + "-" + hex.EncodeToString(b)
}

func (s *Service) Register(req RegisterRequest) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return Record{}, err
	}
	return s.registerLocked(req)
}

func (s *Service) registerLocked(req RegisterRequest) (Record, error) {
	if req.Kind == "" || req.Name == "" || req.NodeID == "" {
		return Record{}, fmt.Errorf("%w: kind, name and nodeId are required", ErrInvalidReq)
	}
	ttl := req.TTLSec
	if ttl <= 0 {
		ttl = defaultTTLSec
	}
	id := req.ID
	if id == "" {
		id = randomID(req.Kind)
	}
	caps, err := json.Marshal(normalizeStrings(req.Capabilities))
	if err != nil {
		return Record{}, err
	}
	now := time.Now().Unix()
	_, err = s.db.Exec(`
INSERT INTO registrations (id, kind, name, machine, node_id, owner, capabilities, build, registered_at, last_heartbeat, ttl_sec, status)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'active')
ON CONFLICT(id) DO UPDATE SET kind=excluded.kind, name=excluded.name, machine=excluded.machine,
	node_id=excluded.node_id, owner=excluded.owner, capabilities=excluded.capabilities, build=excluded.build,
	last_heartbeat=excluded.last_heartbeat, ttl_sec=excluded.ttl_sec, status='active'`,
		id, req.Kind, req.Name, req.Machine, req.NodeID, req.Owner, string(caps), req.Build, now, now, ttl)
	if err != nil {
		return Record{}, fmt.Errorf("registry: register: %w", err)
	}
	return s.getLocked(id)
}

func (s *Service) Heartbeat(id string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return Record{}, err
	}
	res, err := s.db.Exec(`UPDATE registrations SET last_heartbeat = ?, status = 'active' WHERE id = ? AND status != 'deregistered'`, time.Now().Unix(), id)
	if err != nil {
		return Record{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Record{}, ErrNotFound
	}
	return s.getLocked(id)
}

func (s *Service) Deregister(id string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return Record{}, err
	}
	res, err := s.db.Exec(`UPDATE registrations SET status = 'deregistered' WHERE id = ?`, id)
	if err != nil {
		return Record{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Record{}, ErrNotFound
	}
	return s.getLocked(id)
}

// SweepExpired marks active records whose heartbeat age exceeds their TTL
// as stale. Called by the kernel's sweep loop; also directly callable in
// tests. Returns how many records transitioned.
func (s *Service) SweepExpired() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return 0, err
	}
	res, err := s.db.Exec(`UPDATE registrations SET status = 'stale' WHERE status = 'active' AND (? - last_heartbeat) > ttl_sec`, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

func (s *Service) Get(id string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return Record{}, err
	}
	return s.getLocked(id)
}

func (s *Service) getLocked(id string) (Record, error) {
	row := s.db.QueryRow(`SELECT id, kind, name, machine, node_id, owner, capabilities, build, registered_at, last_heartbeat, ttl_sec, status FROM registrations WHERE id = ?`, id)
	rec, err := scanRecord(row)
	if err != nil {
		return Record{}, ErrNotFound
	}
	return rec, nil
}

// List returns records filtered by kind and/or status (empty = any),
// ordered by registration time. Stale records are included when asked for:
// the registry shows corpses, per spec.
func (s *Service) List(kind, status string) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpen(); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT id, kind, name, machine, node_id, owner, capabilities, build, registered_at, last_heartbeat, ttl_sec, status FROM registrations WHERE (? = '' OR kind = ?) AND (? = '' OR status = ?) ORDER BY registered_at, id`, kind, kind, status, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Record{}
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanRecord(sc scanner) (Record, error) {
	var rec Record
	var machine, owner, caps, build *string
	if err := sc.Scan(&rec.ID, &rec.Kind, &rec.Name, &machine, &rec.NodeID, &owner, &caps, &build, &rec.RegisteredAt, &rec.LastHeartbeat, &rec.TTLSec, &rec.Status); err != nil {
		return Record{}, err
	}
	if machine != nil {
		rec.Machine = *machine
	}
	if owner != nil {
		rec.Owner = *owner
	}
	if build != nil {
		rec.Build = *build
	}
	if caps != nil && *caps != "" {
		_ = json.Unmarshal([]byte(*caps), &rec.Capabilities)
	}
	return rec, nil
}

func normalizeStrings(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}
