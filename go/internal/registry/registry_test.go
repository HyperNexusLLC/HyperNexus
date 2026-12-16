package registry

import (
	"path/filepath"
	"testing"
	"time"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	s, err := New(filepath.Join(t.TempDir(), "registry.db"), nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestRegisterHeartbeatExpire(t *testing.T) {
	s := newTestService(t)
	rec, err := s.Register(RegisterRequest{Kind: "session", Name: "tab-1", NodeID: "hypernexus-go-test", TTLSec: 1})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if rec.ID == "" || rec.Status != "active" {
		t.Fatalf("unexpected record: %+v", rec)
	}
	if _, err := s.Heartbeat(rec.ID); err != nil {
		t.Fatalf("Heartbeat: %v", err)
	}
	// Force expiry: age the heartbeat beyond the TTL, then sweep.
	s.mu.Lock()
	_, _ = s.db.Exec(`UPDATE registrations SET last_heartbeat = ? WHERE id = ?`, time.Now().Unix()-10, rec.ID)
	s.mu.Unlock()
	n, err := s.SweepExpired()
	if err != nil || n != 1 {
		t.Fatalf("SweepExpired: n=%d err=%v", n, err)
	}
	got, err := s.Get(rec.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != "stale" {
		t.Fatalf("expected stale, got %s", got.Status)
	}
	// A heartbeat revives a stale record (spec: expiry is a mark, not a delete).
	if _, err := s.Heartbeat(rec.ID); err != nil {
		t.Fatalf("Heartbeat revive: %v", err)
	}
	got, _ = s.Get(rec.ID)
	if got.Status != "active" {
		t.Fatalf("expected active after revive, got %s", got.Status)
	}
	// Deregister is terminal for heartbeats.
	if _, err := s.Deregister(rec.ID); err != nil {
		t.Fatalf("Deregister: %v", err)
	}
	if _, err := s.Heartbeat(rec.ID); err != ErrNotFound {
		t.Fatalf("heartbeat after deregister: err=%v", err)
	}
}

func TestRegisterValidationAndList(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Register(RegisterRequest{Kind: "session"}); err == nil {
		t.Fatal("expected validation error for missing name/nodeId")
	}
	a, _ := s.Register(RegisterRequest{Kind: "session", Name: "a", NodeID: "n1"})
	_, _ = s.Register(RegisterRequest{Kind: "node", Name: "b", NodeID: "n1"})
	_ = a
	all, err := s.List("", "")
	if err != nil || len(all) != 2 {
		t.Fatalf("List all: n=%d err=%v", len(all), err)
	}
	sessions, err := s.List("session", "")
	if err != nil || len(sessions) != 1 {
		t.Fatalf("List sessions: n=%d err=%v", len(sessions), err)
	}
	if _, err := s.Get("nope"); err != ErrNotFound {
		t.Fatalf("Get missing: err=%v", err)
	}
}
