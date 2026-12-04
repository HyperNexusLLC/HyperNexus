package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
)

func TestSessionBusLifecycleEndpoints(t *testing.T) {
	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.ConfigDir = t.TempDir()
	cfg.MainConfigDir = t.TempDir()
	server := New(cfg, stubDetector{})
	defer server.Close()

	postJSON := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		server.Handler().ServeHTTP(rec, req)
		return rec
	}
	getJSON := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		server.Handler().ServeHTTP(rec, req)
		return rec
	}

	reg := postJSON("/api/sessions/bus/register", `{"id":"worker-1","harness":"pi-cli"}`)
	if reg.Code != http.StatusOK {
		t.Fatalf("register failed: %d %s", reg.Code, reg.Body.String())
	}

	sessionsRec := getJSON("/api/sessions/bus/sessions")
	if sessionsRec.Code != http.StatusOK || !strings.Contains(sessionsRec.Body.String(), `"worker-1"`) {
		t.Fatalf("sessions failed: %d %s", sessionsRec.Code, sessionsRec.Body.String())
	}

	sendRec := postJSON("/api/sessions/bus/send", `{"from":"leader-1","to":"worker-1","text":"run checks"}`)
	if sendRec.Code != http.StatusOK {
		t.Fatalf("send failed: %d %s", sendRec.Code, sendRec.Body.String())
	}
	var sendResp struct {
		Msg string `json:"msg"`
	}
	_ = json.Unmarshal(sendRec.Body.Bytes(), &sendResp)
	if sendResp.Msg == "" {
		t.Fatalf("expected msg id, got %s", sendRec.Body.String())
	}

	inbox1 := getJSON("/api/sessions/bus/inbox?id=worker-1")
	if inbox1.Code != http.StatusOK || !strings.Contains(inbox1.Body.String(), sendResp.Msg) {
		t.Fatalf("expected message in inbox, got %d %s", inbox1.Code, inbox1.Body.String())
	}

	replyRec := postJSON("/api/sessions/bus/reply", `{"from":"worker-1","to":"leader-1","inReplyTo":"`+sendResp.Msg+`","status":"DONE","text":"all green"}`)
	if replyRec.Code != http.StatusOK {
		t.Fatalf("reply failed: %d %s", replyRec.Code, replyRec.Body.String())
	}

	inbox2 := getJSON("/api/sessions/bus/inbox?id=worker-1")
	if inbox2.Code != http.StatusOK || strings.Contains(inbox2.Body.String(), sendResp.Msg) {
		t.Fatalf("expected inbox cleared after reply, got %d %s", inbox2.Code, inbox2.Body.String())
	}

	threadRec := getJSON("/api/sessions/bus/thread?id=worker-1")
	if threadRec.Code != http.StatusOK || !strings.Contains(threadRec.Body.String(), `"entries":2`) {
		t.Fatalf("expected 2 thread entries, got %d %s", threadRec.Code, threadRec.Body.String())
	}
}
