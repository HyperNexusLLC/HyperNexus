package buslog

import (
	"path/filepath"
	"testing"
)

func newTestLog(t *testing.T) *Log {
	t.Helper()
	l, err := New(filepath.Join(t.TempDir(), "bus.db"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

func TestAppendInboxAckRoundTrip(t *testing.T) {
	l := newTestLog(t)
	// A sends to B; B's inbox shows it, A's does not.
	m1, err := l.Append(AppendRequest{From: "sess-a", To: "sess-b", Text: "hello"})
	if err != nil {
		t.Fatalf("Append: %v", err)
	}
	if m1.Seq == 0 || m1.ID == "" {
		t.Fatalf("entry missing seq/id: %+v", m1)
	}
	inboxB, cursor, err := l.Inbox("sess-b", 0, 10)
	if err != nil || len(inboxB) != 1 || inboxB[0].Text != "hello" {
		t.Fatalf("B inbox: n=%d err=%v", len(inboxB), err)
	}
	if cursor != m1.Seq {
		t.Fatalf("cursor=%d want %d", cursor, m1.Seq)
	}
	inboxA, _, _ := l.Inbox("sess-a", 0, 10)
	if len(inboxA) != 0 {
		t.Fatalf("A inbox should be empty, got %d", len(inboxA))
	}
	// B replies - the reply is an ordinary entry addressed to A, so it
	// lands in A's inbox by construction (the pre-H2 defect).
	if _, err := l.Append(AppendRequest{From: "sess-b", To: "sess-a", Kind: "reply", InReplyTo: m1.ID, Text: "hi back"}); err != nil {
		t.Fatalf("Append reply: %v", err)
	}
	inboxA, _, _ = l.Inbox("sess-a", 0, 10)
	if len(inboxA) != 1 || inboxA[0].Kind != "reply" || inboxA[0].InReplyTo != m1.ID {
		t.Fatalf("A inbox after reply: %+v", inboxA)
	}
	// Ack removes from the inbox; cursor polling stays incremental.
	if err := l.Ack("sess-b", m1.ID); err != nil {
		t.Fatalf("Ack: %v", err)
	}
	inboxB, _, _ = l.Inbox("sess-b", 0, 10)
	if len(inboxB) != 0 {
		t.Fatalf("B inbox after ack: %d entries", len(inboxB))
	}
	if err := l.Ack("sess-b", "msg-nope"); err != ErrNotFound {
		t.Fatalf("Ack unknown: err=%v", err)
	}
	// Broadcast reaches everyone except entries the reader acked.
	if _, err := l.Append(AppendRequest{From: "sess-a", To: "*", Text: "all hands"}); err != nil {
		t.Fatalf("Append broadcast: %v", err)
	}
	inboxB, _, _ = l.Inbox("sess-b", 0, 10)
	if len(inboxB) != 1 || inboxB[0].Text != "all hands" {
		t.Fatalf("B broadcast inbox: %+v", inboxB)
	}
	// Thread walks the reply chain.
	thread, err := l.Thread(m1.ID)
	if err != nil || len(thread) != 2 {
		t.Fatalf("Thread: n=%d err=%v", len(thread), err)
	}
	if _, err := l.Thread("msg-nope"); err != ErrNotFound {
		t.Fatalf("Thread unknown: err=%v", err)
	}
}

func TestAppendValidation(t *testing.T) {
	l := newTestLog(t)
	if _, err := l.Append(AppendRequest{From: "a"}); err == nil {
		t.Fatal("expected validation error for missing to")
	}
	if _, _, err := l.Inbox("", 0, 10); err == nil {
		t.Fatal("expected validation error for missing actor")
	}
}
