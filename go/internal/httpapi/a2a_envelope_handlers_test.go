package httpapi

/**
 * Tests pinning the A2A signed-envelope ingress to A2A_INTEROP.md §2.2.
 * The checklist order and error codes ARE the contract — every one of these
 * failures must happen before any side effect (no nonce recorded, nothing
 * persisted). A regression here reopens a replay or forgery window.
 */

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
)

type a2aTestAgent struct {
	id   string
	priv ed25519.PrivateKey
	pem  string
}

func newA2ATestAgent(t *testing.T, id string) a2aTestAgent {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return a2aTestAgent{
		id:   id,
		priv: priv,
		pem:  string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})),
	}
}

func (a a2aTestAgent) sign(env a2aEnvelope) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(a.priv, a2aCanonical(env)))
}

func a2aTestServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorkspaceRoot = t.TempDir()
	cfg.MainConfigDir = t.TempDir()
	srv := New(cfg, stubDetector{})
	t.Cleanup(func() { _ = srv.Close() })
	// Isolate the package-global store between tests.
	globalA2AStore = &a2aStore{agents: map[string]a2aAgent{}, nonces: map[string]map[string]int64{}, nonceTTL: 24 * time.Hour}
	return srv
}

func a2aRegister(t *testing.T, srv *Server, agent a2aTestAgent, tenant string) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"id": agent.id, "platform": "test", "machine": "laptop",
		"role": "agent", "publicKeyPem": agent.pem, "tenant": tenant,
	})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/a2a/register", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("register %s: %d %s", agent.id, rec.Code, rec.Body.String())
	}
}

func a2aPostEnvelope(t *testing.T, srv *Server, env a2aEnvelope) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(env)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/a2a/envelope", bytes.NewReader(body)))
	return rec
}

func TestA2AEnvelopeHappyPathAssignsStoreFields(t *testing.T) {
	srv := a2aTestServer(t)
	alice, bob := newA2ATestAgent(t, "alice"), newA2ATestAgent(t, "bob")
	a2aRegister(t, srv, alice, "t1")
	a2aRegister(t, srv, bob, "t1")

	env := a2aEnvelope{Sender: "alice", To: "bob", TS: time.Now().UnixMilli(), Nonce: "n1", Body: "hello"}
	env.Signature = alice.sign(env)

	rec := a2aPostEnvelope(t, srv, env)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Data a2aEnvelope `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Data.ID == "" || out.Data.At == 0 {
		t.Fatalf("store-assigned id/at missing: %+v", out.Data)
	}
	if len(out.Data.DeliveredVia) == 0 || out.Data.DeliveredVia[len(out.Data.DeliveredVia)-1] != "hypernexus-kernel" {
		t.Fatalf("deliveredVia hop missing: %v", out.Data.DeliveredVia)
	}
}

func TestA2AEnvelopeChecklistRejections(t *testing.T) {
	srv := a2aTestServer(t)
	alice, bob := newA2ATestAgent(t, "alice"), newA2ATestAgent(t, "bob")
	a2aRegister(t, srv, alice, "t1")
	a2aRegister(t, srv, bob, "t1")

	now := time.Now().UnixMilli()
	base := a2aEnvelope{Sender: "alice", To: "bob", TS: now, Nonce: "n-base", Body: "hello"}

	cases := []struct {
		name string
		mut  func(env *a2aEnvelope)
		want int
	}{
		{"check1 unregistered sender 403", func(e *a2aEnvelope) {
			e.Sender = "mallory"
			e.Signature = alice.sign(*e)
		}, 403},
		{"check2 empty body 400", func(e *a2aEnvelope) {
			e.Body = "  "
			e.Signature = alice.sign(*e)
		}, 400},
		{"check3 both to and channelId 400", func(e *a2aEnvelope) {
			e.ChannelID = "chan"
			e.Signature = alice.sign(*e)
		}, 400},
		{"check3 neither to nor channelId 400", func(e *a2aEnvelope) {
			e.To = ""
			e.Signature = alice.sign(*e)
		}, 400},
		{"check4 unknown recipient 404", func(e *a2aEnvelope) {
			e.To = "nobody"
			e.Signature = alice.sign(*e)
		}, 404},
		{"check6 stale ts 400", func(e *a2aEnvelope) {
			e.TS = now - 10*60*1000
			e.Signature = alice.sign(*e)
		}, 400},
		{"check8 forged signature 403", func(e *a2aEnvelope) {
			e.Signature = bob.sign(*e) // signed by the WRONG key
		}, 403},
		{"check8 tampered body 403", func(e *a2aEnvelope) {
			e.Signature = alice.sign(*e)
			e.Body = "hello (tampered)"
		}, 403},
	}
	for _, tc := range cases {
		env := base
		env.Nonce = "n-" + tc.name
		env.Signature = alice.sign(env)
		tc.mut(&env)
		rec := a2aPostEnvelope(t, srv, env)
		if rec.Code != tc.want {
			t.Fatalf("%s: want %d got %d (%s)", tc.name, tc.want, rec.Code, rec.Body.String())
		}
	}

	// check7 replay: same nonce twice -> first ok, second 409.
	replay := base
	replay.Nonce = "n-replay"
	replay.Signature = alice.sign(replay)
	if rec := a2aPostEnvelope(t, srv, replay); rec.Code != 200 {
		t.Fatalf("replay first send: want 200 got %d", rec.Code)
	}
	if rec := a2aPostEnvelope(t, srv, replay); rec.Code != 409 {
		t.Fatalf("replay second send: want 409 got %d", rec.Code)
	}
}

func TestA2AEnvelopeCrossTenantDenied(t *testing.T) {
	srv := a2aTestServer(t)
	alice, bob := newA2ATestAgent(t, "alice"), newA2ATestAgent(t, "bob")
	a2aRegister(t, srv, alice, "tenant-a")
	a2aRegister(t, srv, bob, "tenant-b")

	env := a2aEnvelope{Sender: "alice", To: "bob", TS: time.Now().UnixMilli(), Nonce: "n-x", Body: "hi"}
	env.Signature = alice.sign(env)
	rec := a2aPostEnvelope(t, srv, env)
	if rec.Code != 403 || !strings.Contains(rec.Body.String(), "cross-tenant") {
		t.Fatalf("want 403 cross-tenant, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestA2ACanonicalIsExactBytes(t *testing.T) {
	// The signed bytes are sender|to|channelId|ts|nonce|body — if this shape
	// drifts, every peer implementation breaks. Pin it byte-for-byte.
	env := a2aEnvelope{Sender: "a", To: "b", ChannelID: "", TS: 1700000000000, Nonce: "nn", Body: "x|y"}
	got := string(a2aCanonical(env))
	want := "a|b||1700000000000|nn|x|y"
	if got != want {
		t.Fatalf("canonical drift:\n got %q\nwant %q", got, want)
	}
}

// --- K2: deliveredVia policy gate (check 10) + channel substrate ---

func a2aCreateChannel(t *testing.T, srv *Server, c map[string]any) {
	t.Helper()
	body, _ := json.Marshal(c)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/a2a/channels", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("create channel: %d %s", rec.Code, rec.Body.String())
	}
}

func TestA2AFlowRuleRefusesDOMTierOnGatedTopic(t *testing.T) {
	srv := a2aTestServer(t)
	globalA2APolicy = &a2aPolicyStore{channels: map[string]a2aChannel{}, rules: map[string]a2aFlowRule{}}
	alice, bob := newA2ATestAgent(t, "alice"), newA2ATestAgent(t, "bob")
	a2aRegister(t, srv, alice, "t1")
	a2aRegister(t, srv, bob, "t1")
	a2aCreateChannel(t, srv, map[string]any{
		"id": "acme", "topic": "acme-salary", "visibility": "gated",
		"members": []string{"alice", "bob"}, "tenant": "t1",
	})

	// DOM-tier hop on a gated topic -> 403 flow-rule violation (default-deny,
	// no rule needed) and a visible audit entry.
	env := a2aEnvelope{Sender: "alice", ChannelID: "acme", TS: time.Now().UnixMilli(),
		Nonce: "n-dom", Body: "payroll", DeliveredVia: []string{"dom:muse.ai"}}
	env.Signature = alice.sign(env)
	rec := a2aPostEnvelope(t, srv, env)
	if rec.Code != 403 || !strings.Contains(rec.Body.String(), "flow-rule violation") {
		t.Fatalf("want 403 flow-rule violation, got %d: %s", rec.Code, rec.Body.String())
	}

	// Same send over the native tier is fine.
	env2 := a2aEnvelope{Sender: "alice", ChannelID: "acme", TS: time.Now().UnixMilli(),
		Nonce: "n-native", Body: "payroll", DeliveredVia: []string{"hypernexus-bus"}}
	env2.Signature = alice.sign(env2)
	if rec := a2aPostEnvelope(t, srv, env2); rec.Code != 200 {
		t.Fatalf("native-tier gated send: want 200 got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestA2AFlowRuleExplicitAllowOverrides(t *testing.T) {
	srv := a2aTestServer(t)
	globalA2APolicy = &a2aPolicyStore{channels: map[string]a2aChannel{}, rules: map[string]a2aFlowRule{}}
	alice := newA2ATestAgent(t, "alice")
	a2aRegister(t, srv, alice, "t1")
	a2aCreateChannel(t, srv, map[string]any{
		"id": "publics", "topic": "release-notes", "visibility": "gated",
		"members": []string{"alice"}, "tenant": "t1",
	})

	// Operator opts the topic in for DOM-tier with an explicit allow rule.
	body, _ := json.Marshal(map[string]any{"topic": "release-notes", "domTier": "allow", "note": "public marketing topic"})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/a2a/flow-rules", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("flow rule upsert: %d %s", rec.Code, rec.Body.String())
	}

	env := a2aEnvelope{Sender: "alice", ChannelID: "publics", TS: time.Now().UnixMilli(),
		Nonce: "n-allow", Body: "v1.0.90 ships", DeliveredVia: []string{"dom:muse.ai"}}
	env.Signature = alice.sign(env)
	if rec := a2aPostEnvelope(t, srv, env); rec.Code != 200 {
		t.Fatalf("explicit-allow DOM send: want 200 got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestA2AChannelMembershipEnforced(t *testing.T) {
	srv := a2aTestServer(t)
	globalA2APolicy = &a2aPolicyStore{channels: map[string]a2aChannel{}, rules: map[string]a2aFlowRule{}}
	alice, mallory := newA2ATestAgent(t, "alice"), newA2ATestAgent(t, "mallory")
	a2aRegister(t, srv, alice, "t1")
	a2aRegister(t, srv, mallory, "t1")
	a2aCreateChannel(t, srv, map[string]any{
		"id": "inner", "topic": "general", "visibility": "tenant-visible",
		"members": []string{"alice"}, "tenant": "t1",
	})

	env := a2aEnvelope{Sender: "mallory", ChannelID: "inner", TS: time.Now().UnixMilli(),
		Nonce: "n-intrude", Body: "hi"}
	env.Signature = mallory.sign(env)
	rec := a2aPostEnvelope(t, srv, env)
	if rec.Code != 403 || !strings.Contains(rec.Body.String(), "not a channel member") {
		t.Fatalf("want 403 membership, got %d: %s", rec.Code, rec.Body.String())
	}
}
