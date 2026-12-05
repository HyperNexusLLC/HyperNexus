package httpapi

// Session Observatory tests — observe/peek/message/stop across local
// supervised sessions, session-bus workers, and peer machines.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
)

func newObservatoryServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.ConfigDir = t.TempDir()
	cfg.MainConfigDir = t.TempDir()
	server := New(cfg, stubDetector{})
	t.Cleanup(func() { server.Close() })
	return server
}

func observatoryDo(t *testing.T, server *Server, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)
	return rec
}

func createObservatorySession(t *testing.T, server *Server, id string) {
	t.Helper()
	wd := filepath.ToSlash(t.TempDir())
	rec := observatoryDo(t, server, http.MethodPost, "/api/sessions/supervisor/create",
		`{"id":"`+id+`","name":"obs-`+id+`","cliType":"test-cli","workingDirectory":"`+wd+`","command":"echo","args":["hi"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("create %s failed: %d %s", id, rec.Code, rec.Body.String())
	}
}

func TestObservatoryListMergesLocalSupervisorAndBusSessions(t *testing.T) {
	server := newObservatoryServer(t)
	createObservatorySession(t, server, "obs-local-1")

	if rec := observatoryDo(t, server, http.MethodPost, "/api/sessions/bus/register",
		`{"id":"obs-worker-1","harness":"pi-cli","model":"m1","role":"worker"}`); rec.Code != http.StatusOK {
		t.Fatalf("bus register failed: %d %s", rec.Code, rec.Body.String())
	}

	rec := observatoryDo(t, server, http.MethodGet, "/api/sessions/observatory?peers=0", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("observatory list failed: %d %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Success bool `json:"success"`
		Data    struct {
			Machine  string                  `json:"machine"`
			Platform string                  `json:"platform"`
			Local    []observatorySession    `json:"local"`
			Peers    []observatoryPeerStatus `json:"peers"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal: %v (%s)", err, rec.Body.String())
	}
	if !payload.Success {
		t.Fatalf("success=false: %s", rec.Body.String())
	}
	if payload.Data.Machine == "" || payload.Data.Platform == "" {
		t.Fatalf("machine/platform must be labeled, got %q/%q", payload.Data.Machine, payload.Data.Platform)
	}
	if len(payload.Data.Peers) != 0 {
		t.Fatalf("peers=0 must skip fan-out, got %d peers", len(payload.Data.Peers))
	}

	byID := map[string]observatorySession{}
	for _, s := range payload.Data.Local {
		byID[s.ID] = s
	}
	local, ok := byID["obs-local-1"]
	if !ok || local.Source != "local-supervisor" {
		t.Fatalf("expected local-supervisor session, got %+v", byID["obs-local-1"])
	}
	bus, ok := byID["obs-worker-1"]
	if !ok || bus.Source != "session-bus" || bus.Harness != "pi-cli" {
		t.Fatalf("expected session-bus worker with harness, got %+v", byID["obs-worker-1"])
	}
}

func TestObservatoryStateAndHistoryPeek(t *testing.T) {
	server := newObservatoryServer(t)
	createObservatorySession(t, server, "obs-local-2")
	if rec := observatoryDo(t, server, http.MethodPost, "/api/sessions/bus/register",
		`{"id":"obs-worker-2","harness":"codex-gui"}`); rec.Code != http.StatusOK {
		t.Fatalf("bus register failed: %d", rec.Code)
	}

	// State: supervised session.
	rec := observatoryDo(t, server, http.MethodGet, "/api/sessions/observatory/state?id=obs-local-2", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"source":"local-supervisor"`) {
		t.Fatalf("state (supervised) failed: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"session"`) {
		t.Fatalf("state must include the session record: %s", rec.Body.String())
	}

	// State: bus worker.
	rec = observatoryDo(t, server, http.MethodGet, "/api/sessions/observatory/state?id=obs-worker-2", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"source":"session-bus"`) {
		t.Fatalf("state (bus) failed: %d %s", rec.Code, rec.Body.String())
	}

	// History: supervised session returns an honest entries array (created
	// sessions have no logs yet — empty, not missing).
	rec = observatoryDo(t, server, http.MethodGet, "/api/sessions/observatory/history?id=obs-local-2", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"entries"`) {
		t.Fatalf("history (supervised) failed: %d %s", rec.Code, rec.Body.String())
	}

	// History: bus worker surfaces its message history.
	if rec := observatoryDo(t, server, http.MethodPost, "/api/sessions/observatory/message",
		`{"from":"obs-leader","to":"obs-worker-2","text":"status please"}`); rec.Code != http.StatusOK {
		t.Fatalf("message failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = observatoryDo(t, server, http.MethodGet, "/api/sessions/observatory/history?id=obs-worker-2", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "status please") {
		t.Fatalf("history (bus) must contain the delivered message: %d %s", rec.Code, rec.Body.String())
	}

	// Honest failures: unknown session, missing id.
	if rec := observatoryDo(t, server, http.MethodGet, "/api/sessions/observatory/state?id=nope", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown session state must 404, got %d", rec.Code)
	}
	if rec := observatoryDo(t, server, http.MethodGet, "/api/sessions/observatory/history?id=nope", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown session history must 404, got %d", rec.Code)
	}
	if rec := observatoryDo(t, server, http.MethodGet, "/api/sessions/observatory/state", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing id must 400, got %d", rec.Code)
	}
}

func TestObservatoryStopSemanticsAreHonest(t *testing.T) {
	server := newObservatoryServer(t)
	createObservatorySession(t, server, "obs-local-3")

	// Local supervised session stops directly.
	rec := observatoryDo(t, server, http.MethodPost, "/api/sessions/observatory/stop", `{"id":"obs-local-3"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"stopped"`) {
		t.Fatalf("local stop must report stopped: %d %s", rec.Code, rec.Body.String())
	}

	// Bus worker: a REQUEST, honestly labeled "requested" (202) — the
	// owning harness executes the stop.
	if rec := observatoryDo(t, server, http.MethodPost, "/api/sessions/bus/register",
		`{"id":"obs-worker-3","harness":"freebuff"}`); rec.Code != http.StatusOK {
		t.Fatalf("bus register failed: %d", rec.Code)
	}
	rec = observatoryDo(t, server, http.MethodPost, "/api/sessions/observatory/stop", `{"id":"obs-worker-3"}`)
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"requested"`) {
		t.Fatalf("bus stop must report requested (202): %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"session-control"`) && !strings.Contains(rec.Body.String(), `"control"`) {
		t.Fatalf("bus stop must deliver a control message: %s", rec.Body.String())
	}

	// Honest failures.
	if rec := observatoryDo(t, server, http.MethodPost, "/api/sessions/observatory/stop", `{"id":"ghost"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown stop must 404, got %d", rec.Code)
	}
	if rec := observatoryDo(t, server, http.MethodPost, "/api/sessions/observatory/stop", `{"force":true}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing id stop must 400, got %d", rec.Code)
	}
}

func TestObservatoryPeerFanOutObservesOtherMachines(t *testing.T) {
	server := newObservatoryServer(t)

	// Peer kernel emulator: answers the observatory list with one session.
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/sessions/observatory") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"data": map[string]any{
				"machine":  "peer-host-1",
				"platform": "linux/amd64",
				"local": []map[string]any{
					{"id": "peer-sess-1", "source": "local-supervisor", "status": "running", "machine": "peer-host-1", "platform": "linux/amd64"},
				},
			},
		})
	}))
	defer peer.Close()

	if err := busPut(context.Background(), "fed:peer:peer-test", federationPeer{Name: "peer-test", BaseURL: peer.URL}); err != nil {
		t.Fatalf("seed peer: %v", err)
	}
	// A dead peer must be reported honestly, never dropped.
	if err := busPut(context.Background(), "fed:peer:peer-dead", federationPeer{Name: "peer-dead", BaseURL: "http://127.0.0.1:1"}); err != nil {
		t.Fatalf("seed dead peer: %v", err)
	}

	rec := observatoryDo(t, server, http.MethodGet, "/api/sessions/observatory", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("observatory list failed: %d %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Success bool `json:"success"`
		Data    struct {
			Peers []observatoryPeerStatus `json:"peers"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal: %v (%s)", err, rec.Body.String())
	}

	var seenLive, seenDead bool
	for _, p := range payload.Data.Peers {
		if p.Name == "peer-test" {
			seenLive = true
			if !p.Reachable || len(p.Sessions) != 1 || p.Sessions[0].ID != "peer-sess-1" {
				t.Fatalf("peer-test must be reachable with 1 session, got %+v", p)
			}
			if p.Sessions[0].Machine != "peer-host-1" {
				t.Fatalf("peer session must carry its machine label, got %q", p.Sessions[0].Machine)
			}
			if p.Sessions[0].Source != "peer" {
				t.Fatalf("peer session source must be 'peer', got %q", p.Sessions[0].Source)
			}
		}
		if p.Name == "peer-dead" {
			seenDead = true
			if p.Reachable || p.Error == "" {
				t.Fatalf("peer-dead must be unreachable with an error, got %+v", p)
			}
		}
	}
	if !seenLive || !seenDead {
		t.Fatalf("both peers must be reported (live=%v dead=%v)", seenLive, seenDead)
	}
}

func TestObservatoryResolveSplitsFederationAddressing(t *testing.T) {
	cases := []struct {
		in       string
		localID  string
		peerName string
	}{
		{"plain-id", "plain-id", ""},
		{"sess-1@peer-a", "sess-1", "peer-a"},
		{"@peer", "@peer", ""},
		{"sess@", "sess@", ""},
	}
	for _, c := range cases {
		localID, peerName := observatoryResolve(c.in)
		if localID != c.localID || peerName != c.peerName {
			t.Fatalf("observatoryResolve(%q) = (%q,%q), want (%q,%q)", c.in, localID, peerName, c.localID, c.peerName)
		}
	}
}
