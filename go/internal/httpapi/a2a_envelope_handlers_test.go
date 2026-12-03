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
	"net/url"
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

// --- K3: hierarchical observation (Gate 2/4 negative tests, A2A_INTEROP.md §3)
// Reads are identity-proven (K4): the viewer/agent id is self-declared without
// a signature over "a2a-<resource>|<id>|<ts>" by the agent key or a paired
// device key. ---

func a2aReadSig(agent a2aTestAgent, resource, id string, ts int64) string {
	payload := []byte(strings.Join([]string{"a2a-" + resource, id, a2aDecimal(ts)}, "|"))
	return base64.StdEncoding.EncodeToString(ed25519.Sign(agent.priv, payload))
}

func a2aObserveAs(t *testing.T, srv *Server, viewer a2aTestAgent, channel string) *httptest.ResponseRecorder {
	t.Helper()
	ts := time.Now().UnixMilli()
	rec := httptest.NewRecorder()
	url := "/api/a2a/observe?viewer=" + viewer.id + "&channel=" + channel +
		"&ts=" + a2aDecimal(ts) + "&sig=" + queryEscape(a2aReadSig(viewer, "observe", viewer.id, ts))
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
	return rec
}

func TestA2AObservationRules(t *testing.T) {
	srv := a2aTestServer(t)
	globalA2APolicy = &a2aPolicyStore{channels: map[string]a2aChannel{}, rules: map[string]a2aFlowRule{}}
	globalA2AMessages = &a2aMessageStore{messages: map[string][]a2aMessage{}, dmLogs: map[string][]a2aMessage{}}

	// Topology: boss (coordinator, t1) -> lead (coordinator, t1) -> alice (agent, t1).
	boss := newA2ATestAgent(t, "boss")
	lead := newA2ATestAgent(t, "lead")
	alice := newA2ATestAgent(t, "alice")
	outsider := newA2ATestAgent(t, "outsider")
	foreign := newA2ATestAgent(t, "foreign-boss")
	a2aRegister(t, srv, boss, "t1")
	a2aRegister(t, srv, lead, "t1")
	a2aRegister(t, srv, alice, "t1")
	a2aRegister(t, srv, outsider, "t1")
	a2aRegister(t, srv, foreign, "t2")
	setCoordinator := func(a a2aTestAgent, coord, role string) {
		body, _ := json.Marshal(map[string]any{
			"id": a.id, "platform": "test", "machine": "laptop", "role": role,
			"publicKeyPem": a.pem, "tenant": "t1", "coordinatorId": coord,
		})
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/a2a/register", bytes.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("set coordinator %s: %d %s", a.id, rec.Code, rec.Body.String())
		}
	}
	setCoordinator(alice, "lead", "agent")
	setCoordinator(lead, "boss", "coordinator")
	setCoordinator(boss, "", "coordinator")

	a2aCreateChannel(t, srv, map[string]any{
		"id": "team", "topic": "general", "visibility": "tenant-visible",
		"members": []string{"alice"}, "tenant": "t1",
	})

	env := a2aEnvelope{Sender: "alice", ChannelID: "team", TS: time.Now().UnixMilli(), Nonce: "n-obs", Body: "standup notes"}
	env.Signature = alice.sign(env)
	if rec := a2aPostEnvelope(t, srv, env); rec.Code != 200 {
		t.Fatalf("seed message: %d %s", rec.Code, rec.Body.String())
	}

	// Rule 1: member observes.
	if rec := a2aObserveAs(t, srv, alice, "team"); rec.Code != 200 {
		t.Fatalf("member observe: want 200 got %d %s", rec.Code, rec.Body.String())
	}
	// Rule 3: ancestor coordinators observe (lead and boss, walking the chain).
	for _, v := range []a2aTestAgent{lead, boss} {
		rec := a2aObserveAs(t, srv, v, "team")
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "ancestor-coordinator") {
			t.Fatalf("ancestor %s observe: want 200 ancestor-coordinator, got %d %s", v.id, rec.Code, rec.Body.String())
		}
	}
	// Negative: unrelated agent 403.
	if rec := a2aObserveAs(t, srv, outsider, "team"); rec.Code != 403 {
		t.Fatalf("outsider observe: want 403 got %d", rec.Code)
	}
	// Gate 2: cross-tenant coordinator 403 even though it IS a coordinator.
	if rec := a2aObserveAs(t, srv, foreign, "team"); rec.Code != 403 {
		t.Fatalf("cross-tenant observe: want 403 got %d", rec.Code)
	}
	// K4 hole closed: claiming viewer=boss WITHOUT boss's signature is 403 —
	// authorization never runs on an unproven identity.
	{
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/a2a/observe?viewer=boss&channel=team", nil))
		if rec.Code != 403 || !strings.Contains(rec.Body.String(), "unproven") {
			t.Fatalf("unproven viewer: want 403 unproven, got %d %s", rec.Code, rec.Body.String())
		}
	}
	// Gate 4: coordinator cannot forge a descendant's message.
	forged := a2aEnvelope{Sender: "alice", ChannelID: "team", TS: time.Now().UnixMilli(), Nonce: "n-forge", Body: "malicious as boss"}
	forged.Signature = boss.sign(forged)
	if rec := a2aPostEnvelope(t, srv, forged); rec.Code != 403 {
		t.Fatalf("coordinator forging descendant: want 403 got %d", rec.Code)
	}
}

func TestA2ACoordinatorChainCycleSafe(t *testing.T) {
	srv := a2aTestServer(t)
	globalA2APolicy = &a2aPolicyStore{channels: map[string]a2aChannel{}, rules: map[string]a2aFlowRule{}}
	globalA2AMessages = &a2aMessageStore{messages: map[string][]a2aMessage{}, dmLogs: map[string][]a2aMessage{}}

	// Broken chain: xx -> yy -> xx (cycle). Observer zz is a coordinator but
	// NOT in the cycle — the walk must terminate and deny, never hang or grant.
	xx := newA2ATestAgent(t, "xx")
	yy := newA2ATestAgent(t, "yy")
	zz := newA2ATestAgent(t, "zz")
	reg := func(a a2aTestAgent, coord, role string) {
		body, _ := json.Marshal(map[string]any{"id": a.id, "role": role, "publicKeyPem": a.pem, "tenant": "t1", "coordinatorId": coord})
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/a2a/register", bytes.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("reg %s: %d", a.id, rec.Code)
		}
	}
	reg(xx, "yy", "agent")
	reg(yy, "xx", "agent")
	reg(zz, "", "coordinator")
	a2aCreateChannel(t, srv, map[string]any{"id": "cycle", "topic": "general", "visibility": "tenant-visible", "members": []string{"xx"}, "tenant": "t1"})

	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- a2aObserveAs(t, srv, zz, "cycle") }()
	select {
	case rec := <-done:
		if rec.Code != 403 {
			t.Fatalf("cycle-chain observe: want 403 got %d", rec.Code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("canObserve hung on a coordinatorId cycle")
	}
}

func TestA2AInboxDeliversOnlyRecipientDMs(t *testing.T) {
	srv := a2aTestServer(t)
	globalA2APolicy = &a2aPolicyStore{channels: map[string]a2aChannel{}, rules: map[string]a2aFlowRule{}}
	globalA2AMessages = &a2aMessageStore{messages: map[string][]a2aMessage{}, dmLogs: map[string][]a2aMessage{}}

	alice, bob, carol := newA2ATestAgent(t, "alice"), newA2ATestAgent(t, "bob"), newA2ATestAgent(t, "carol")
	a2aRegister(t, srv, alice, "t1")
	a2aRegister(t, srv, bob, "t1")
	a2aRegister(t, srv, carol, "t1")

	env := a2aEnvelope{Sender: "alice", To: "bob", TS: time.Now().UnixMilli(), Nonce: "n-dm", Body: "for bob only"}
	env.Signature = alice.sign(env)
	if rec := a2aPostEnvelope(t, srv, env); rec.Code != 200 {
		t.Fatalf("dm send: %d %s", rec.Code, rec.Body.String())
	}

	get := func(agent a2aTestAgent) *httptest.ResponseRecorder {
		ts := time.Now().UnixMilli()
		rec := httptest.NewRecorder()
		url := "/api/a2a/inbox?agent=" + agent.id + "&ts=" + a2aDecimal(ts) +
			"&sig=" + queryEscape(a2aReadSig(agent, "inbox", agent.id, ts))
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
		return rec
	}
	if rec := get(bob); rec.Code != 200 || !strings.Contains(rec.Body.String(), "for bob only") {
		t.Fatalf("bob inbox: want the DM, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := get(carol); rec.Code != 200 || strings.Contains(rec.Body.String(), "for bob only") {
		t.Fatalf("carol inbox must not contain bob's DM: %d %s", rec.Code, rec.Body.String())
	}
	// Fail closed: an unsigned inbox read is rejected outright.
	{
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/a2a/inbox?agent=bob", nil))
		if rec.Code != 403 {
			t.Fatalf("unsigned inbox read: want 403 got %d", rec.Code)
		}
	}
}

// queryEscape keeps test URLs well-formed when signatures contain +/= bytes.
func queryEscape(s string) string {
	return url.QueryEscape(s)
}

// --- K4: pairing — mutual fingerprint confirmation, expiry, revocation ---

type a2aPairingAPI struct {
	srv *Server
	t   *testing.T
}

func (p a2aPairingAPI) post(path string, body map[string]any) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	p.srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw)))
	return rec
}

func TestA2APairingMutualFingerprintHappyPath(t *testing.T) {
	srv := a2aTestServer(t)
	globalA2APairings = &a2aPairingStore{pairings: map[string]a2aPairing{}}
	api := a2aPairingAPI{srv: srv, t: t}

	agent := newA2ATestAgent(t, "alice")
	a2aRegister(t, srv, agent, "t1")
	device := newA2ATestAgent(t, "phone-ext")

	// start (agent side): code + agent fingerprint for out-of-band echo.
	start := api.post("/api/a2a/pairing/start", map[string]any{"agent": "alice", "deviceId": "phone-ext"})
	if start.Code != 200 {
		t.Fatalf("start: %d %s", start.Code, start.Body.String())
	}
	var startOut struct {
		Data struct {
			PairingID        string `json:"pairingId"`
			Code             string `json:"code"`
			AgentFingerprint string `json:"agentFingerprint"`
		} `json:"data"`
	}
	_ = json.Unmarshal(start.Body.Bytes(), &startOut)

	// accept (device side): the device echoes the agent fingerprint it saw.
	acc := api.post("/api/a2a/pairing/accept", map[string]any{
		"code": startOut.Data.Code, "deviceId": "phone-ext", "deviceKeyPem": device.pem,
		"agentFingerprint": startOut.Data.AgentFingerprint,
	})
	if acc.Code != 200 {
		t.Fatalf("accept: %d %s", acc.Code, acc.Body.String())
	}
	var accOut struct {
		Data struct {
			DeviceFingerprint string `json:"deviceFingerprint"`
		} `json:"data"`
	}
	_ = json.Unmarshal(acc.Body.Bytes(), &accOut)

	// confirm (agent side): the agent echoes the device fingerprint.
	conf := api.post("/api/a2a/pairing/confirm", map[string]any{
		"pairingId": startOut.Data.PairingID, "deviceFingerprint": accOut.Data.DeviceFingerprint,
	})
	if conf.Code != 200 {
		t.Fatalf("confirm: %d %s", conf.Code, conf.Body.String())
	}

	// The paired device key can now sign inbox reads FOR alice.
	ts := time.Now().UnixMilli()
	rec := httptest.NewRecorder()
	url := "/api/a2a/inbox?agent=alice&ts=" + a2aDecimal(ts) +
		"&sig=" + queryEscape(a2aReadSig(device, "inbox", "alice", ts))
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "paired-device") {
		t.Fatalf("paired device inbox read: want 200 paired-device, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestA2APairingBareCodeInsufficient(t *testing.T) {
	srv := a2aTestServer(t)
	globalA2APairings = &a2aPairingStore{pairings: map[string]a2aPairing{}}
	api := a2aPairingAPI{srv: srv, t: t}

	agent := newA2ATestAgent(t, "alice")
	a2aRegister(t, srv, agent, "t1")
	device := newA2ATestAgent(t, "phone-ext")

	start := api.post("/api/a2a/pairing/start", map[string]any{"agent": "alice", "deviceId": "phone-ext"})
	var startOut struct {
		Data struct {
			PairingID string `json:"pairingId"`
			Code      string `json:"code"`
		} `json:"data"`
	}
	_ = json.Unmarshal(start.Body.Bytes(), &startOut)

	// Knowing the CODE is not enough: a wrong fingerprint echo is a MITM
	// tripwire — 403 and the attempt is BURNED (single-use).
	acc := api.post("/api/a2a/pairing/accept", map[string]any{
		"code": startOut.Data.Code, "deviceId": "phone-ext", "deviceKeyPem": device.pem,
		"agentFingerprint": "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef",
	})
	if acc.Code != 403 || !strings.Contains(acc.Body.String(), "MITM") {
		t.Fatalf("wrong fingerprint echo: want 403 MITM, got %d %s", acc.Code, acc.Body.String())
	}
	// The burned code cannot be retried even with the right fingerprint now.
	acc2 := api.post("/api/a2a/pairing/accept", map[string]any{
		"code": startOut.Data.Code, "deviceId": "phone-ext", "deviceKeyPem": device.pem,
		"agentFingerprint": "any",
	})
	if acc2.Code != 404 {
		t.Fatalf("burned code retry: want 404, got %d %s", acc2.Code, acc2.Body.String())
	}
}

func TestA2APairingExpiredAndRevoked(t *testing.T) {
	srv := a2aTestServer(t)
	globalA2APairings = &a2aPairingStore{pairings: map[string]a2aPairing{}}
	api := a2aPairingAPI{srv: srv, t: t}

	agent := newA2ATestAgent(t, "alice")
	a2aRegister(t, srv, agent, "t1")
	device := newA2ATestAgent(t, "phone-ext")

	// Expiry: an old pending attempt is dead on arrival.
	start := api.post("/api/a2a/pairing/start", map[string]any{"agent": "alice", "deviceId": "phone-ext"})
	var startOut struct {
		Data struct {
			PairingID        string `json:"pairingId"`
			Code             string `json:"code"`
			AgentFingerprint string `json:"agentFingerprint"`
		} `json:"data"`
	}
	_ = json.Unmarshal(start.Body.Bytes(), &startOut)
	globalA2APairings.mu.Lock()
	pr := globalA2APairings.pairings[startOut.Data.PairingID]
	pr.ExpiresAt = time.Now().Add(-time.Minute).UnixMilli()
	globalA2APairings.pairings[pr.ID] = pr
	globalA2APairings.mu.Unlock()
	acc := api.post("/api/a2a/pairing/accept", map[string]any{
		"code": startOut.Data.Code, "deviceId": "phone-ext", "deviceKeyPem": device.pem,
		"agentFingerprint": startOut.Data.AgentFingerprint,
	})
	if acc.Code != 404 {
		t.Fatalf("expired attempt: want 404, got %d %s", acc.Code, acc.Body.String())
	}

	// Revocation: a PAIRED device loses authority immediately.
	start2 := api.post("/api/a2a/pairing/start", map[string]any{"agent": "alice", "deviceId": "phone-ext"})
	_ = json.Unmarshal(start2.Body.Bytes(), &startOut)
	acc2 := api.post("/api/a2a/pairing/accept", map[string]any{
		"code": startOut.Data.Code, "deviceId": "phone-ext", "deviceKeyPem": device.pem,
		"agentFingerprint": startOut.Data.AgentFingerprint,
	})
	var accOut struct {
		Data struct {
			DeviceFingerprint string `json:"deviceFingerprint"`
		} `json:"data"`
	}
	_ = json.Unmarshal(acc2.Body.Bytes(), &accOut)
	if conf := api.post("/api/a2a/pairing/confirm", map[string]any{
		"pairingId": startOut.Data.PairingID, "deviceFingerprint": accOut.Data.DeviceFingerprint,
	}); conf.Code != 200 {
		t.Fatalf("confirm: %d %s", conf.Code, conf.Body.String())
	}
	if rev := api.post("/api/a2a/pairing/revoke", map[string]any{"pairingId": startOut.Data.PairingID, "by": "alice"}); rev.Code != 200 {
		t.Fatalf("revoke: %d %s", rev.Code, rev.Body.String())
	}
	ts := time.Now().UnixMilli()
	rec := httptest.NewRecorder()
	url := "/api/a2a/inbox?agent=alice&ts=" + a2aDecimal(ts) +
		"&sig=" + queryEscape(a2aReadSig(device, "inbox", "alice", ts))
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
	if rec.Code != 403 {
		t.Fatalf("revoked device read: want 403, got %d %s", rec.Code, rec.Body.String())
	}
}

// --- K5: delivery semantics — forward-only vocabulary, server clocks,
// recipient-only advancement (consensus failure modes 4 + 7). ---

func a2aAdvance(t *testing.T, srv *Server, messageID, to string, by a2aTestAgent, forAgent string, ts int64) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"messageId": messageID, "to": to, "by": by.id, "ts": ts,
		"sig": a2aReadSig(by, "delivery", forAgent, ts),
	})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/a2a/delivery/advance", bytes.NewReader(body)))
	return rec
}

func TestA2ADeliveryHappyPathTransitionLog(t *testing.T) {
	srv := a2aTestServer(t)
	globalA2APolicy = &a2aPolicyStore{channels: map[string]a2aChannel{}, rules: map[string]a2aFlowRule{}}
	globalA2AMessages = &a2aMessageStore{messages: map[string][]a2aMessage{}, dmLogs: map[string][]a2aMessage{}}
	globalA2ADelivery = &a2aDeliveryStore{states: map[string]a2aDeliveryState{}}

	alice, bob := newA2ATestAgent(t, "alice"), newA2ATestAgent(t, "bob")
	a2aRegister(t, srv, alice, "t1")
	a2aRegister(t, srv, bob, "t1")

	env := a2aEnvelope{Sender: "alice", To: "bob", TS: time.Now().UnixMilli(), Nonce: "n-dl", Body: "please approve"}
	env.Signature = alice.sign(env)
	rec := a2aPostEnvelope(t, srv, env)
	if rec.Code != 200 {
		t.Fatalf("send: %d %s", rec.Code, rec.Body.String())
	}
	var sent struct {
		Data a2aEnvelope `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &sent)

	// Ingress seeds the record at 'delivered' (submitted -> delivered by the
	// kernel with server-clock timestamps).
	get := httptest.NewRecorder()
	srv.Handler().ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/api/a2a/delivery?messageId="+sent.Data.ID, nil))
	if get.Code != 200 || !strings.Contains(get.Body.String(), "\"state\":\"delivered\"") {
		t.Fatalf("seed state: want delivered, got %d %s", get.Code, get.Body.String())
	}

	// The RECIPIENT walks the vocabulary forward: received -> acknowledged -> executed.
	ts := time.Now().UnixMilli()
	if rec := a2aAdvance(t, srv, sent.Data.ID, "received", bob, "bob", ts); rec.Code != 200 {
		t.Fatalf("delivered->received: %d %s", rec.Code, rec.Body.String())
	}
	ts = time.Now().UnixMilli()
	if rec := a2aAdvance(t, srv, sent.Data.ID, "acknowledged", bob, "bob", ts); rec.Code != 200 {
		t.Fatalf("received->acknowledged: %d %s", rec.Code, rec.Body.String())
	}
	ts = time.Now().UnixMilli()
	if rec := a2aAdvance(t, srv, sent.Data.ID, "executed", bob, "bob", ts); rec.Code != 200 {
		t.Fatalf("acknowledged->executed: %d %s", rec.Code, rec.Body.String())
	}

	get2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(get2, httptest.NewRequest(http.MethodGet, "/api/a2a/delivery?messageId="+sent.Data.ID, nil))
	body := get2.Body.String()
	for _, needle := range []string{"\"state\":\"executed\"", "\"to\":\"received\"", "\"to\":\"acknowledged\"", "\"to\":\"executed\""} {
		if !strings.Contains(body, needle) {
			t.Fatalf("transition log missing %s: %s", needle, body)
		}
	}

	// Terminal: executed refuses further advancement.
	ts = time.Now().UnixMilli()
	if rec := a2aAdvance(t, srv, sent.Data.ID, "received", bob, "bob", ts); rec.Code != 409 {
		t.Fatalf("post-executed advance: want 409, got %d", rec.Code)
	}
}

func TestA2ADeliveryForwardOnlyAndRecipientOnly(t *testing.T) {
	srv := a2aTestServer(t)
	globalA2APolicy = &a2aPolicyStore{channels: map[string]a2aChannel{}, rules: map[string]a2aFlowRule{}}
	globalA2AMessages = &a2aMessageStore{messages: map[string][]a2aMessage{}, dmLogs: map[string][]a2aMessage{}}
	globalA2ADelivery = &a2aDeliveryStore{states: map[string]a2aDeliveryState{}}

	alice, bob, carol := newA2ATestAgent(t, "alice"), newA2ATestAgent(t, "bob"), newA2ATestAgent(t, "carol")
	a2aRegister(t, srv, alice, "t1")
	a2aRegister(t, srv, bob, "t1")
	a2aRegister(t, srv, carol, "t1")

	env := a2aEnvelope{Sender: "alice", To: "bob", TS: time.Now().UnixMilli(), Nonce: "n-fwd", Body: "task"}
	env.Signature = alice.sign(env)
	rec := a2aPostEnvelope(t, srv, env)
	var sent struct {
		Data a2aEnvelope `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &sent)
	ts := time.Now().UnixMilli()

	// Skip: delivered -> executed is not in the vocabulary (409).
	if r := a2aAdvance(t, srv, sent.Data.ID, "executed", bob, "bob", ts); r.Code != 409 {
		t.Fatalf("skip to executed: want 409, got %d", r.Code)
	}
	// Backward: delivered -> signed is not allowed (409).
	if r := a2aAdvance(t, srv, sent.Data.ID, "signed", bob, "bob", ts); r.Code != 409 {
		t.Fatalf("backward transition: want 409, got %d", r.Code)
	}
	// The SENDER cannot ack their own message.
	if r := a2aAdvance(t, srv, sent.Data.ID, "received", alice, "alice", ts); r.Code != 403 {
		t.Fatalf("sender advancing own message: want 403, got %d", r.Code)
	}
	// A STRANGER cannot advance it either.
	if r := a2aAdvance(t, srv, sent.Data.ID, "received", carol, "carol", ts); r.Code != 403 {
		t.Fatalf("stranger advancing: want 403, got %d", r.Code)
	}
	// Clock skew (failure mode 7): a stale ts fails the identity proof.
	stale := time.Now().Add(-30 * time.Minute).UnixMilli()
	if r := a2aAdvance(t, srv, sent.Data.ID, "received", bob, "bob", stale); r.Code != 403 {
		t.Fatalf("stale-ts advance: want 403, got %d", r.Code)
	}
}

func TestA2ADeliveryExpiredRefusesAdvancement(t *testing.T) {
	srv := a2aTestServer(t)
	globalA2APolicy = &a2aPolicyStore{channels: map[string]a2aChannel{}, rules: map[string]a2aFlowRule{}}
	globalA2AMessages = &a2aMessageStore{messages: map[string][]a2aMessage{}, dmLogs: map[string][]a2aMessage{}}
	globalA2ADelivery = &a2aDeliveryStore{states: map[string]a2aDeliveryState{}}

	alice, bob := newA2ATestAgent(t, "alice"), newA2ATestAgent(t, "bob")
	a2aRegister(t, srv, alice, "t1")
	a2aRegister(t, srv, bob, "t1")

	env := a2aEnvelope{Sender: "alice", To: "bob", TS: time.Now().UnixMilli(), Nonce: "n-exp", Body: "stale approval request"}
	env.Signature = alice.sign(env)
	rec := a2aPostEnvelope(t, srv, env)
	var sent struct {
		Data a2aEnvelope `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &sent)

	// Age the record past its expiry window.
	globalA2ADelivery.mu.Lock()
	st := globalA2ADelivery.states[sent.Data.ID]
	st.ExpiresAt = time.Now().Add(-time.Hour).UnixMilli()
	globalA2ADelivery.states[st.MessageID] = st
	globalA2ADelivery.mu.Unlock()

	ts := time.Now().UnixMilli()
	r := a2aAdvance(t, srv, sent.Data.ID, "received", bob, "bob", ts)
	if r.Code != 409 || !strings.Contains(r.Body.String(), "expired") {
		t.Fatalf("expired advancement: want 409 expired, got %d %s", r.Code, r.Body.String())
	}
	// A stale approval request must never execute late — fail closed, visible.
	get := httptest.NewRecorder()
	srv.Handler().ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/api/a2a/delivery?messageId="+sent.Data.ID, nil))
	if !strings.Contains(get.Body.String(), "\"state\":\"expired\"") {
		t.Fatalf("record should be expired: %s", get.Body.String())
	}
}

// --- K6: least-privilege manifests + wake-race fail-closed telemetry
// (consensus failure modes 5 and 6). ---

func a2aAdapterPost(t *testing.T, srv *Server, path string, body map[string]any) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw)))
	return rec
}

func TestA2AManifestLeastPrivilege(t *testing.T) {
	srv := a2aTestServer(t)
	globalA2AAdapters = &a2aAdapterStore{adapters: map[string]a2aAdapter{}, operations: map[string]a2aOperation{}}
	globalA2APolicy = &a2aPolicyStore{channels: map[string]a2aChannel{}, rules: map[string]a2aFlowRule{}}

	// Failure mode 5: whole-browser grants are REFUSED, visibly.
	for _, overbroad := range [][]string{
		{"<all_urls>"},
		{"*://*/*"},
		{"https://*/*"},
		{"http://*/*"},
		{"*"},
	} {
		rec := a2aAdapterPost(t, srv, "/api/a2a/adapter", map[string]any{
			"id": "greedy", "platform": "muse.ai", "hosts": overbroad, "transport": "dom",
		})
		if rec.Code != 403 || !strings.Contains(rec.Body.String(), "manifest refused") {
			t.Fatalf("over-broad manifest %v: want 403 refused, got %d %s", overbroad, rec.Code, rec.Body.String())
		}
	}

	// Least privilege passes: explicit per-site hosts.
	rec := a2aAdapterPost(t, srv, "/api/a2a/adapter", map[string]any{
		"id": "muse-adapter", "platform": "muse.ai",
		"hosts": []string{"https://muse.ai/*", "https://www.muse.ai/*"}, "transport": "dom",
	})
	if rec.Code != 200 {
		t.Fatalf("explicit manifest: want 200, got %d %s", rec.Code, rec.Body.String())
	}

	// The refusal is on the visible audit trail (never silent).
	audit := httptest.NewRecorder()
	srv.Handler().ServeHTTP(audit, httptest.NewRequest(http.MethodGet, "/api/a2a/audit", nil))
	if !strings.Contains(audit.Body.String(), "manifest refused") {
		t.Fatalf("audit trail missing manifest refusals: %s", audit.Body.String())
	}
}

func TestA2AWakeRaceFailsClosed(t *testing.T) {
	srv := a2aTestServer(t)
	globalA2AAdapters = &a2aAdapterStore{adapters: map[string]a2aAdapter{}, operations: map[string]a2aOperation{}}
	globalA2APolicy = &a2aPolicyStore{channels: map[string]a2aChannel{}, rules: map[string]a2aFlowRule{}}

	a2aAdapterPost(t, srv, "/api/a2a/adapter/heartbeat", map[string]any{
		"adapterId": "muse-adapter", "operationId": "op-1", "phase": "started",
	})

	// Simulate the browser killing the worker mid-operation: age the
	// operation past the heartbeat window, then any sweep must fail it closed.
	globalA2AAdapters.mu.Lock()
	op := globalA2AAdapters.operations["op-1"]
	op.StartedAt = time.Now().Add(-10 * time.Minute).UnixMilli()
	globalA2AAdapters.operations["op-1"] = op
	globalA2AAdapters.mu.Unlock()

	// Telemetry sweeps: the interrupted operation is caught as a wake race.
	tel := httptest.NewRecorder()
	srv.Handler().ServeHTTP(tel, httptest.NewRequest(http.MethodGet, "/api/a2a/adapter/telemetry", nil))
	body := tel.Body.String()
	if tel.Code != 200 || !strings.Contains(body, "failed-wake-race") || !strings.Contains(body, "\"wakeRacesTotal\":1") {
		t.Fatalf("wake race not caught: %d %s", tel.Code, body)
	}

	// A wake-raced operation can never be completed afterwards (fail closed —
	// interrupted work is never reported done).
	done := a2aAdapterPost(t, srv, "/api/a2a/adapter/heartbeat", map[string]any{
		"adapterId": "muse-adapter", "operationId": "op-1", "phase": "completed",
	})
	if done.Code != 409 {
		t.Fatalf("completing a wake-raced op: want 409, got %d %s", done.Code, done.Body.String())
	}
}

func TestA2AAbandonIsVisibleFailClosed(t *testing.T) {
	srv := a2aTestServer(t)
	globalA2AAdapters = &a2aAdapterStore{adapters: map[string]a2aAdapter{}, operations: map[string]a2aOperation{}}
	globalA2APolicy = &a2aPolicyStore{channels: map[string]a2aChannel{}, rules: map[string]a2aFlowRule{}}

	a2aAdapterPost(t, srv, "/api/a2a/adapter/heartbeat", map[string]any{
		"adapterId": "muse-adapter", "operationId": "op-2", "phase": "started",
	})
	ab := a2aAdapterPost(t, srv, "/api/a2a/adapter/abandon", map[string]any{
		"operationId": "op-2", "reason": "tab closed mid-submit",
	})
	if ab.Code != 200 || !strings.Contains(ab.Body.String(), "\"phase\":\"abandoned\"") {
		t.Fatalf("abandon: want 200 abandoned, got %d %s", ab.Code, ab.Body.String())
	}
	audit := httptest.NewRecorder()
	srv.Handler().ServeHTTP(audit, httptest.NewRequest(http.MethodGet, "/api/a2a/audit", nil))
	if !strings.Contains(audit.Body.String(), "operation abandoned") {
		t.Fatalf("audit trail missing abandon entry: %s", audit.Body.String())
	}
}
