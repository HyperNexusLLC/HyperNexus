package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
)

func TestStartupStatusStaleWhileRevalidateAndFastSessionContext(t *testing.T) {
	t.Setenv("HYPERNEXUS_TRPC_UPSTREAM", "")
	t.Setenv("HYPERNEXUS_PREDICT_LLM_URL", "")
	t.Setenv("HYPERNEXUS_DISABLE_BG", "1")

	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.ConfigDir = t.TempDir()
	cfg.MainConfigDir = t.TempDir()
	server := New(cfg, stubDetector{})
	defer server.Close()

	// Seed only the stale startup entry so cachedOrFreshStartupStatus exercises SWR path.
	server.cacheService.SetTTL("startup:status:stale", StartupStatus{
		Status:  "running",
		Ready:   true,
		Summary: "SWR cached status",
		Checks:  map[string]any{"config": map[string]any{"workspaceRootAvailable": true}},
	}, 60000)

	// SWR semantics are proven by CONTENT, not by a stopwatch: a stale-while-
	// revalidate handler serves the STALE value synchronously. If it blocked on
	// the refresh, the response would carry fresh data (or an error), not the
	// stale marker. The wall-clock bound is kept only as a generous hang
	// detector (single-shot 100ms bounds are load-flake generators).
	start := time.Now()
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/sessions/context?activeGoal=optimize+session+context", nil))
	elapsed := time.Since(start)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/sessions/context, got %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "SWR cached status") {
		t.Fatalf("SWR must serve the stale marker synchronously, got: %s", rec.Body.String())
	}
	if elapsed > 2*time.Second {
		t.Fatalf("SWR path hung (%v) — not just slow", elapsed)
	}
}

func TestSessionBusPerRecipientBroadcastAckAndFilters(t *testing.T) {
	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.ConfigDir = t.TempDir()
	cfg.MainConfigDir = t.TempDir()
	server := New(cfg, stubDetector{})
	defer server.Close()
	h := server.Handler()

	postJSON := func(path string, payload map[string]any) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(payload)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw)))
		if rec.Code != http.StatusOK {
			t.Fatalf("POST %s failed (%d): %s", path, rec.Code, rec.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		return out
	}
	getJSON := func(path string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s failed (%d): %s", path, rec.Code, rec.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		return out
	}
	hasMsg := func(inbox map[string]any, msgID string) bool {
		msgs, _ := inbox["messages"].([]any)
		for _, raw := range msgs {
			m, _ := raw.(map[string]any)
			if m["msg"] == msgID {
				return true
			}
		}
		return false
	}

	sent1 := postJSON("/api/sessions/bus/send", map[string]any{
		"from": "leader-v83", "to": "*", "text": "fleet broadcast 1",
	})
	bmsg1, _ := sent1["msg"].(string)
	if bmsg1 == "" || sent1["via"] != "scratch" {
		t.Fatalf("unexpected send response: %#v", sent1)
	}

	sent2 := postJSON("/api/sessions/bus/send", map[string]any{
		"from": "worker-b-v83", "to": "worker-a-v83", "text": "direct ping",
	})
	dmsg, _ := sent2["msg"].(string)

	// Both worker-a-v83 and worker-b-v83 see broadcast bmsg1 initially; leader-v83 with excludeSelf=1 skips its own broadcast.
	if hasMsg(getJSON("/api/sessions/bus/inbox?id=leader-v83&excludeSelf=1"), bmsg1) {
		t.Fatalf("expected excludeSelf=1 to omit sender's own broadcast")
	}
	if !hasMsg(getJSON("/api/sessions/bus/inbox?id=worker-a-v83"), bmsg1) {
		t.Fatalf("expected worker-a-v83 to see bmsg1")
	}
	if !hasMsg(getJSON("/api/sessions/bus/inbox?id=worker-b-v83"), bmsg1) {
		t.Fatalf("expected worker-b-v83 to see bmsg1")
	}

	// Acking bmsg1 for worker-a-v83 hides it ONLY for worker-a-v83, NOT worker-b-v83!
	ackRes := postJSON("/api/sessions/bus/ack", map[string]any{
		"id": "worker-a-v83", "msg": bmsg1,
	})
	if ackRes["via"] != "scratch" {
		t.Fatalf("expected via=scratch on ack, got %#v", ackRes)
	}
	if hasMsg(getJSON("/api/sessions/bus/inbox?id=worker-a-v83"), bmsg1) {
		t.Fatalf("expected bmsg1 cleared for worker-a-v83 after ack")
	}
	if !hasMsg(getJSON("/api/sessions/bus/inbox?id=worker-b-v83"), bmsg1) {
		t.Fatalf("expected bmsg1 still pending for worker-b-v83 after worker-a-v83 ack")
	}

	// Replying to broadcast bmsg1 from worker-b-v83 also clears bmsg1 for worker-b-v83.
	_ = postJSON("/api/sessions/bus/reply", map[string]any{
		"from": "worker-b-v83", "to": "leader-v83", "inReplyTo": bmsg1, "status": "DONE", "text": "handled broadcast",
	})
	if hasMsg(getJSON("/api/sessions/bus/inbox?id=worker-b-v83"), bmsg1) {
		t.Fatalf("expected bmsg1 cleared for worker-b-v83 after reply")
	}

	// limit=1 on worker-a-v83 inbox returns newest 1 message and reports totalPending.
	limited := getJSON("/api/sessions/bus/inbox?id=worker-a-v83&limit=1&since=1h")
	if !hasMsg(limited, dmsg) {
		t.Fatalf("expected newest direct message %s in limited inbox: %#v", dmsg, limited)
	}
	if _, hasTotal := limited["totalPending"]; !hasTotal {
		t.Fatalf("expected totalPending when limit>0: %#v", limited)
	}

	// all=true ack clears remaining pending messages for worker-a-v83.
	_ = postJSON("/api/sessions/bus/ack", map[string]any{
		"id": "worker-a-v83", "all": true,
	})
	if hasMsg(getJSON("/api/sessions/bus/inbox?id=worker-a-v83"), dmsg) {
		t.Fatalf("expected all=true ack to clear %s", dmsg)
	}
}
