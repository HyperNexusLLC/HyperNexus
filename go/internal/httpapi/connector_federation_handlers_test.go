package httpapi

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/enclave"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/tools"
)

func newConnectorTestServer(t *testing.T) *Server {
	t.Helper()
	// Hermetic bus: the package's fallback bus is used only when no
	// global vector store is set; other tests in this package install
	// (and close) real stores, which would leak "database is closed"
	// failures into these tests under a full-suite run.
	prevStore := tools.GlobalVectorStore
	tools.GlobalVectorStore = nil
	t.Cleanup(func() { tools.GlobalVectorStore = prevStore })
	dir, err := os.MkdirTemp("", "connector-fed-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	vault, err := enclave.New(filepath.Join(dir, "test.db"), dir)
	if err != nil {
		t.Fatal(err)
	}
	return &Server{
		cfg:          config.Config{WorkspaceRoot: dir, ConfigDir: dir},
		enclaveVault: vault,
	}
}

func postJSON(t *testing.T, handler http.HandlerFunc, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec
}

func TestConnectorRequestReplyRoundTrip(t *testing.T) {
	server := newConnectorTestServer(t)

	rec := postJSON(t, server.handleConnectorRegister, "/api/connector/register", map[string]any{
		"connectorId": "muse-web-main", "platform": "muse.ai", "label": "Bobbi main chat",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("register status = %d: %s", rec.Code, rec.Body.String())
	}

	// A CLI session sends a request to the web session over the bus.
	msg := sessionBusMessage{Msg: "bm-test-1", From: "cli-session", To: "muse-web-main", Text: "summarize this thread", TS: time.Now().UnixMilli()}
	if err := busPut(t.Context(), "bus:msg:bm-test-1", msg); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/connector/poll?connectorId=muse-web-main", nil)
	pollRec := httptest.NewRecorder()
	server.handleConnectorPoll(pollRec, req)
	if pollRec.Code != http.StatusOK || !strings.Contains(pollRec.Body.String(), "summarize this thread") {
		t.Fatalf("poll did not deliver the request: %d %s", pollRec.Code, pollRec.Body.String())
	}
	// Delivered requests are acked: a second poll is empty.
	pollRec2 := httptest.NewRecorder()
	server.handleConnectorPoll(pollRec2, httptest.NewRequest(http.MethodGet, "/api/connector/poll?connectorId=muse-web-main", nil))
	if strings.Contains(pollRec2.Body.String(), "summarize this thread") {
		t.Fatalf("request replayed after delivery: %s", pollRec2.Body.String())
	}

	report := postJSON(t, server.handleConnectorReport, "/api/connector/report", map[string]any{
		"connectorId": "muse-web-main", "requestId": "bm-test-1", "status": "DONE", "text": "done: 3 action items",
	}, nil)
	if report.Code != http.StatusOK {
		t.Fatalf("report status = %d: %s", report.Code, report.Body.String())
	}
	outs, err := busPrefix(t.Context(), "bus:out:")
	if err != nil {
		t.Fatal(err)
	}
	replies := decodeBusSlice[sessionBusReply](outs)
	if len(replies) != 1 || replies[0].To != "cli-session" || replies[0].InReplyTo != "bm-test-1" {
		t.Fatalf("reply not routed to requester: %+v", replies)
	}
}

func TestConnectorPollSkipsBroadcasts(t *testing.T) {
	server := newConnectorTestServer(t)
	broadcast := sessionBusMessage{Msg: "bm-bcast", From: "leader", To: "*", Text: "status broadcast", TS: time.Now().UnixMilli()}
	if err := busPut(t.Context(), "bus:msg:bm-bcast", broadcast); err != nil {
		t.Fatal(err)
	}
	directed := sessionBusMessage{Msg: "bm-direct", From: "cli-session", To: "web-x", Text: "direct request", TS: time.Now().UnixMilli()}
	if err := busPut(t.Context(), "bus:msg:bm-direct", directed); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	server.handleConnectorPoll(rec, httptest.NewRequest(http.MethodGet, "/api/connector/poll?connectorId=web-x", nil))
	body := rec.Body.String()
	if !strings.Contains(body, "direct request") {
		t.Fatalf("directed request missing from poll: %s", body)
	}
	if strings.Contains(body, "status broadcast") {
		t.Fatalf("broadcast leaked into connector poll (would be executed as a request): %s", body)
	}
}

// syncBuffer is a goroutine-safe http.ResponseWriter for stream tests;
// httptest.ResponseRecorder is not safe for concurrent read/write.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Header() http.Header         { return http.Header{} }
func (b *syncBuffer) WriteHeader(int)             {}
func (b *syncBuffer) Flush()                      {}
func (b *syncBuffer) Write(p []byte) (int, error) { b.mu.Lock(); defer b.mu.Unlock(); return b.buf.Write(p) }
func (b *syncBuffer) String() string              { b.mu.Lock(); defer b.mu.Unlock(); return b.buf.String() }

func TestConnectorStreamPushesDirectedRequests(t *testing.T) {
	server := newConnectorTestServer(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/connector/stream?connectorId=web-stream", nil).WithContext(ctx)
	rec := &syncBuffer{}
	done := make(chan struct{})
	go func() {
		server.handleConnectorStream(rec, req)
		close(done)
	}()

	// Give the stream a tick to start, then queue a directed request.
	time.Sleep(100 * time.Millisecond)
	msg := sessionBusMessage{Msg: "bm-stream-1", From: "cli-session", To: "web-stream", Text: "streamed hello", TS: time.Now().UnixMilli()}
	if err := busPut(t.Context(), "bus:msg:bm-stream-1", msg); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(rec.String(), "streamed hello") {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	body := rec.String()
	if !strings.Contains(body, "event: ready") {
		t.Fatalf("stream missing ready event: %q", body)
	}
	if !strings.Contains(body, "event: request") || !strings.Contains(body, "streamed hello") {
		t.Fatalf("stream did not push the directed request: %q", body)
	}
	cancel()
	<-done
}

func TestConnectorHistoryDedupes(t *testing.T) {
	server := newConnectorTestServer(t)
	body := map[string]any{
		"connectorId": "muse-web-main",
		"messages": []map[string]any{
			{"role": "user", "text": "hello"},
			{"role": "assistant", "text": "hi there"},
		},
	}
	first := postJSON(t, server.handleConnectorHistory, "/api/connector/history", body, nil)
	second := postJSON(t, server.handleConnectorHistory, "/api/connector/history", body, nil)
	if !strings.Contains(first.Body.String(), `"added":2`) {
		t.Fatalf("first ingest: %s", first.Body.String())
	}
	if !strings.Contains(second.Body.String(), `"added":0`) {
		t.Fatalf("second ingest should dedupe: %s", second.Body.String())
	}
}

func TestBusSendAutoRelaysToPeer(t *testing.T) {
	server := newConnectorTestServer(t)
	vault := server.enclaveVault
	if _, err := vault.CreateTenant("federation", "Federation peers", "core"); err != nil {
		t.Fatal(err)
	}
	if _, err := vault.PutSecret("federation", "peer:peer-b", "shared-token"); err != nil {
		t.Fatal(err)
	}

	var gotAuth string
	var gotEnv federationEnvelope
	peerServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotEnv)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"deliveredAs":"bm-remote-1"}`))
	}))
	defer peerServer.Close()
	peer := federationPeer{Name: "peer-b", BaseURL: peerServer.URL, SecretRef: "peer:peer-b", UpdatedAt: time.Now().UnixMilli()}
	if err := busPut(t.Context(), "fed:peer:peer-b", peer); err != nil {
		t.Fatal(err)
	}

	rec := postJSON(t, server.handleSessionBusSend, "/api/sessions/bus/send", map[string]any{
		"from": "cli-session", "to": "remote-session@peer-b", "text": "relayed hello",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("relay status = %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"relayed":"peer-b"`) {
		t.Fatalf("response missing relay marker: %s", rec.Body.String())
	}
	if gotAuth != "Bearer shared-token" {
		t.Fatalf("peer auth header = %q", gotAuth)
	}
	if gotEnv.To != "remote-session" || gotEnv.Text != "relayed hello" {
		t.Fatalf("envelope wrong: %+v", gotEnv)
	}
	// With an enclave identity available the envelope is Ed25519-signed;
	// otherwise it falls back to the shared-token HMAC.
	switch gotEnv.SigAlg {
	case "ed25519":
		pub, _, idErr := server.federationIdentity()
		if idErr != nil {
			t.Fatal(idErr)
		}
		sigBytes, decErr := base64.StdEncoding.DecodeString(gotEnv.Sig)
		if decErr != nil || !ed25519.Verify(pub, federationCanonical(gotEnv), sigBytes) {
			t.Fatal("ed25519 envelope signature invalid")
		}
	default:
		if gotEnv.Sig != federationSign("shared-token", gotEnv) {
			t.Fatal("hmac envelope signature invalid")
		}
	}
	// Relayed messages must not be stored as local pending mail. (The
	// fallback bus is shared across this package's tests, so scan for
	// this test's text rather than asserting an empty store.)
	if entries, _ := busPrefix(t.Context(), "bus:msg:"); entries != nil {
		for key, raw := range entries {
			if strings.Contains(raw, "relayed hello") {
				t.Fatalf("relayed message leaked into local bus at %s", key)
			}
		}
	}

	// Unknown peer suffix keeps local behavior.
	local := postJSON(t, server.handleSessionBusSend, "/api/sessions/bus/send", map[string]any{
		"from": "cli-session", "to": "someone@unknown-peer", "text": "stays local",
	}, nil)
	if local.Code != http.StatusOK || strings.Contains(local.Body.String(), "relayed") {
		t.Fatalf("unknown-peer send should store locally: %d %s", local.Code, local.Body.String())
	}
}

func TestFederationEd25519Upgrade(t *testing.T) {
	server := newConnectorTestServer(t)
	vault := server.enclaveVault
	if _, err := vault.CreateTenant("peer-b", "Peer B", "core"); err != nil {
		t.Fatal(err)
	}
	_, token, err := vault.IssueCapability("peer-b", []string{"federation"}, time.Hour, 0)
	if err != nil {
		t.Fatal(err)
	}

	// Identity is generated once and stable across calls.
	pub1, priv, err := server.federationIdentity()
	if err != nil {
		t.Fatal(err)
	}
	pub2, _, err := server.federationIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if !pub1.Equal(pub2) {
		t.Fatal("federation identity not stable")
	}

	// Registering the public key for the peer tenant upgrades the link.
	if err := busPut(t.Context(), "fed:peerpub:peer-b", map[string]any{"publicKey": base64.StdEncoding.EncodeToString(pub1)}); err != nil {
		t.Fatal(err)
	}
	headers := map[string]string{"Authorization": "Bearer " + token}

	// The old HMAC signature is no longer sufficient.
	hmacEnv := federationEnvelope{ID: "fed-ed-1", From: "remote-cli", To: "local-session", Text: "hmac attempt", TS: time.Now().UnixMilli(), Nonce: "e1", SigAlg: "hmac-sha256"}
	hmacEnv.Sig = federationSign(token, hmacEnv)
	if rec := postJSON(t, server.handleFederationReceive, "/api/federation/receive", hmacEnv, headers); rec.Code != http.StatusUnauthorized {
		t.Fatalf("HMAC after pubkey registration status = %d, want 401", rec.Code)
	}

	// A proper Ed25519 identity signature is accepted.
	edEnv := federationEnvelope{ID: "fed-ed-2", From: "remote-cli", To: "local-session", Text: "ed25519 hello", TS: time.Now().UnixMilli(), Nonce: "e2", SigAlg: "ed25519"}
	edEnv.Sig = base64.StdEncoding.EncodeToString(ed25519.Sign(priv, federationCanonical(edEnv)))
	rec := postJSON(t, server.handleFederationReceive, "/api/federation/receive", edEnv, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("ed25519 receive status = %d: %s", rec.Code, rec.Body.String())
	}

	// A signature from a different key is rejected.
	_, wrongPriv, _ := ed25519.GenerateKey(rand.Reader)
	badEnv := federationEnvelope{ID: "fed-ed-3", From: "remote-cli", To: "local-session", Text: "forged", TS: time.Now().UnixMilli(), Nonce: "e3", SigAlg: "ed25519"}
	badEnv.Sig = base64.StdEncoding.EncodeToString(ed25519.Sign(wrongPriv, federationCanonical(badEnv)))
	if rec := postJSON(t, server.handleFederationReceive, "/api/federation/receive", badEnv, headers); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong-key status = %d, want 401", rec.Code)
	}
}

func TestFederationReceiveValidatesAndMirrors(t *testing.T) {
	server := newConnectorTestServer(t)
	vault := server.enclaveVault
	// Distinct tenant: the Ed25519 test registers a pubkey for peer-b in
	// the shared fallback bus, which would (correctly) upgrade this
	// test's HMAC envelopes to required-Ed25519 and reject them.
	if _, err := vault.CreateTenant("peer-c", "Peer C", "core"); err != nil {
		t.Fatal(err)
	}
	_, token, err := vault.IssueCapability("peer-c", []string{"federation"}, time.Hour, 0)
	if err != nil {
		t.Fatal(err)
	}
	env := federationEnvelope{
		ID: "fed-test-1", From: "remote-cli", To: "local-session",
		Text: "hello from another machine", TS: time.Now().UnixMilli(), Nonce: "n-1",
	}
	env.Sig = federationSign(token, env)
	headers := map[string]string{"Authorization": "Bearer " + token}

	rec := postJSON(t, server.handleFederationReceive, "/api/federation/receive", env, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("receive status = %d: %s", rec.Code, rec.Body.String())
	}
	pending, err := server.computePendingBusMessages(t.Context(), "local-session", 0, false)
	if err != nil {
		t.Fatal(err)
	}
	// The fallback bus is shared across this package's tests; find the
	// federated message among any broadcast noise.
	found := false
	for _, m := range pending {
		if m.From == "remote-cli@peer-c" && m.Text == env.Text {
			found = true
		}
	}
	if !found {
		t.Fatalf("mirrored message missing: %+v", pending)
	}

	// Replay of the same envelope is a duplicate, not a second message.
	dup := postJSON(t, server.handleFederationReceive, "/api/federation/receive", env, headers)
	if !strings.Contains(dup.Body.String(), `"duplicate":true`) {
		t.Fatalf("replay not deduplicated: %s", dup.Body.String())
	}

	// Bad signature is rejected.
	env2 := env
	env2.ID = "fed-test-2"
	env2.Sig = "deadbeef"
	bad := postJSON(t, server.handleFederationReceive, "/api/federation/receive", env2, headers)
	if bad.Code != http.StatusUnauthorized {
		t.Fatalf("bad signature status = %d, want 401", bad.Code)
	}

	// Stale timestamp is rejected even with a valid signature.
	env3 := federationEnvelope{ID: "fed-test-3", From: "remote-cli", To: "local-session", Text: "old", TS: time.Now().Add(-time.Hour).UnixMilli(), Nonce: "n-3"}
	env3.Sig = federationSign(token, env3)
	stale := postJSON(t, server.handleFederationReceive, "/api/federation/receive", env3, headers)
	if stale.Code != http.StatusUnauthorized {
		t.Fatalf("stale envelope status = %d, want 401", stale.Code)
	}
}
