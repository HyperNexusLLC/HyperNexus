// Package buslog is the hub's message bus rebuilt as an append-only log
// (HARNESS-STACK-SPEC §3.2, hub build H2). Every send and every reply is a
// log entry; an inbox is a VIEW over the log - entries addressed to the
// reader, after their cursor, not yet acked by them. Delivery is therefore
// structural: a reply is an ordinary entry addressed to the original
// sender, so it lands in their inbox by construction (the pre-H2 bus
// stored replies as second-class records that were never delivered).
package buslog

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/database"
)

var (
	ErrNotFound   = errors.New("bus entry not found")
	ErrInvalidReq = errors.New("invalid bus entry")
)

// Entry is one append-only log record.
type Entry struct {
	Seq       int64  `json:"seq"`
	ID        string `json:"id"`
	TS        int64  `json:"ts"` // unix milliseconds
	From      string `json:"from"`
	To        string `json:"to"` // registry actor id, or "*" for broadcast
	Kind      string `json:"kind,omitempty"`
	InReplyTo string `json:"inReplyTo,omitempty"`
	Status    string `json:"status,omitempty"`
	Text      string `json:"text"`
}

// AppendRequest is the send payload. ID may be empty (the log mints one).
type AppendRequest struct {
	ID        string `json:"id,omitempty"`
	From      string `json:"from"`
	To        string `json:"to"`
	Kind      string `json:"kind,omitempty"`
	InReplyTo string `json:"inReplyTo,omitempty"`
	Status    string `json:"status,omitempty"`
	Text      string `json:"text"`
}

type Log struct {
	mu      sync.Mutex
	dbPath  string
	db      *sql.DB
	openErr error
}

// New records the store path without opening the file (lazy-open, the
// codebase convention for stores constructed in httpapi.New).
func New(dbPath string) (*Log, error) {
	if dbPath == "" {
		return nil, fmt.Errorf("buslog: empty db path")
	}
	return &Log{dbPath: dbPath}, nil
}

func (l *Log) ensureOpen() error {
	if l.db != nil {
		return nil
	}
	if l.openErr != nil {
		return l.openErr
	}
	db, err := database.Open("sqlite", l.dbPath)
	if err != nil {
		l.openErr = fmt.Errorf("buslog: open %s: %w", l.dbPath, err)
		return l.openErr
	}
	l.db = db
	if err := l.migrate(); err != nil {
		l.openErr = err
		return l.openErr
	}
	return nil
}

func (l *Log) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.db == nil {
		return nil
	}
	err := l.db.Close()
	l.db = nil
	return err
}

func (l *Log) migrate() error {
	_, err := l.db.Exec(`
CREATE TABLE IF NOT EXISTS bus_entries (
	seq INTEGER PRIMARY KEY AUTOINCREMENT,
	id TEXT NOT NULL UNIQUE,
	ts INTEGER NOT NULL,
	from_id TEXT NOT NULL,
	to_id TEXT NOT NULL,
	kind TEXT,
	in_reply_to TEXT,
	status TEXT,
	text TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_bus_entries_to ON bus_entries(to_id, seq);
CREATE TABLE IF NOT EXISTS bus_acks (
	entry_id TEXT NOT NULL,
	actor_id TEXT NOT NULL,
	ts INTEGER NOT NULL,
	PRIMARY KEY (entry_id, actor_id)
);
`)
	if err != nil {
		return fmt.Errorf("buslog: migrate: %w", err)
	}
	return nil
}

func randomID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("msg-%d", time.Now().UnixNano())
	}
	return "msg-" + hex.EncodeToString(b)
}

// Append adds one entry to the log and returns it with its sequence number.
func (l *Log) Append(req AppendRequest) (Entry, error) {
	if req.From == "" || req.To == "" {
		return Entry{}, fmt.Errorf("%w: from and to are required", ErrInvalidReq)
	}
	id := req.ID
	if id == "" {
		id = randomID()
	}
	e := Entry{
		ID: id, TS: time.Now().UnixMilli(), From: req.From, To: req.To,
		Kind: req.Kind, InReplyTo: req.InReplyTo, Status: req.Status, Text: req.Text,
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.ensureOpen(); err != nil {
		return Entry{}, err
	}
	res, err := l.db.Exec(`INSERT INTO bus_entries (id, ts, from_id, to_id, kind, in_reply_to, status, text) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.TS, e.From, e.To, e.Kind, e.InReplyTo, e.Status, e.Text)
	if err != nil {
		return Entry{}, fmt.Errorf("buslog: append: %w", err)
	}
	e.Seq, _ = res.LastInsertId()
	return e, nil
}

// Inbox returns the entries addressed to actorID (directly or by
// broadcast) with seq > afterSeq that actorID has not acked, oldest first.
// The returned cursor is the seq of the last entry (or afterSeq when the
// inbox is empty) - poll with it to read incrementally.
func (l *Log) Inbox(actorID string, afterSeq int64, limit int) ([]Entry, int64, error) {
	if actorID == "" {
		return nil, 0, fmt.Errorf("%w: actor id is required", ErrInvalidReq)
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.ensureOpen(); err != nil {
		return nil, 0, err
	}
	rows, err := l.db.Query(`
SELECT e.seq, e.id, e.ts, e.from_id, e.to_id, e.kind, e.in_reply_to, e.status, e.text
FROM bus_entries e
WHERE (e.to_id = ? OR e.to_id = '*') AND e.seq > ?
  AND NOT EXISTS (SELECT 1 FROM bus_acks a WHERE a.entry_id = e.id AND a.actor_id = ?)
ORDER BY e.seq ASC LIMIT ?`, actorID, afterSeq, actorID, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Entry{}
	cursor := afterSeq
	for rows.Next() {
		var e Entry
		var kind, inReplyTo, status *string
		if err := rows.Scan(&e.Seq, &e.ID, &e.TS, &e.From, &e.To, &kind, &inReplyTo, &status, &e.Text); err != nil {
			return nil, 0, err
		}
		if kind != nil {
			e.Kind = *kind
		}
		if inReplyTo != nil {
			e.InReplyTo = *inReplyTo
		}
		if status != nil {
			e.Status = *status
		}
		out = append(out, e)
		cursor = e.Seq
	}
	return out, cursor, rows.Err()
}

// Ack marks one entry as consumed by actorID. Acking an unknown entry is
// ErrNotFound; acking twice is a no-op.
func (l *Log) Ack(actorID, entryID string) error {
	if actorID == "" || entryID == "" {
		return fmt.Errorf("%w: actor id and entry id are required", ErrInvalidReq)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.ensureOpen(); err != nil {
		return err
	}
	var exists int
	if err := l.db.QueryRow(`SELECT COUNT(1) FROM bus_entries WHERE id = ?`, entryID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return ErrNotFound
	}
	_, err := l.db.Exec(`INSERT OR IGNORE INTO bus_acks (entry_id, actor_id, ts) VALUES (?, ?, ?)`, entryID, actorID, time.Now().UnixMilli())
	return err
}

// Thread returns every entry in a reply chain: the root entry plus all
// entries whose in_reply_to points into the chain, oldest first.
func (l *Log) Thread(rootID string) ([]Entry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.ensureOpen(); err != nil {
		return nil, err
	}
	rows, err := l.db.Query(`SELECT seq, id, ts, from_id, to_id, kind, in_reply_to, status, text FROM bus_entries ORDER BY seq ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := []Entry{}
	for rows.Next() {
		var e Entry
		var kind, inReplyTo, status *string
		if err := rows.Scan(&e.Seq, &e.ID, &e.TS, &e.From, &e.To, &kind, &inReplyTo, &status, &e.Text); err != nil {
			return nil, err
		}
		if kind != nil {
			e.Kind = *kind
		}
		if inReplyTo != nil {
			e.InReplyTo = *inReplyTo
		}
		if status != nil {
			e.Status = *status
		}
		all = append(all, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	inChain := map[string]bool{rootID: true}
	found := false
	out := []Entry{}
	for _, e := range all {
		if e.ID == rootID {
			found = true
			out = append(out, e)
			continue
		}
		if e.InReplyTo != "" && inChain[e.InReplyTo] {
			inChain[e.ID] = true
			out = append(out, e)
		}
	}
	if !found {
		return nil, ErrNotFound
	}
	return out, nil
}
