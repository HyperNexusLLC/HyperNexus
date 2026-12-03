package httpapi

/**
 * @file a2a_envelope_handlers.go
 * @module go/internal/httpapi
 *
 * WHAT: K1 of the A2A universal-extension kernel contract (consensus record:
 * docs/ai/planning/A2A_EXTENSION_CONSENSUS_2026-12.md). Signed-envelope ingress
 * speaking the CANONICAL A2A interop format from AngelAgent/docs/A2A_INTEROP.md
 * §2 — deliberately NOT the kernel's older federation envelope, which is a
 * parallel protocol the consensus forbids extending.
 *
 * WHY: the browser extension's service worker signs envelopes with an
 * Ed25519 keypair that never leaves the device; the KERNEL is the enforcement
 * point. The extension is untrusted by construction (profiles, tabs, and
 * tampered local state defeat client-side checks), so every validation below
 * runs server-side and FAILS CLOSED: a replayed or tampered envelope is
 * rejected before any side effect (A2A_INTEROP.md §2.2).
 *
 * CONTRACT (A2A_INTEROP.md §2.1 — exact):
 *   canonical = sender | to | channelId | ts | nonce | body   (ASCII '|')
 *   signature = Ed25519_sign(privateKey, UTF8(canonical)) -> base64
 *   ts is Unix milliseconds rendered in decimal; body is verbatim UTF-8.
 *
 * CHECK ORDER (§2.2, errors are the spec's):
 *   1 sender registered            403
 *   2 body non-empty string        400
 *   3 exactly one of to/channelId  400
 *   4 to registered/channel exists 404
 *   5 channel membership           403
 *   6 ts within ±5 minutes         400
 *   7 nonce unseen per sender      409 (replay)
 *   8 signature verifies           403 (forge)
 *   9 same-tenant routing          403 (cross-tenant send denied)
 * Checks 10 (flow-rule topic policy) is K2's deliveredVia gate.
 */

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/hex"
	"encoding/pem"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// a2aAgent is the registry record (A2A_INTEROP.md §1). transportId is a
// bridge key, not identity — the public key IS the identity.
type a2aAgent struct {
	ID          string   `json:"id"`
	Platform    string   `json:"platform"`
	Machine     string   `json:"machine"`
	Role        string   `json:"role"`
	Capabilities []string `json:"capabilities,omitempty"`
	Coordinator string   `json:"coordinatorId,omitempty"`
	PublicKeyPem string  `json:"publicKeyPem"`
	TransportID string   `json:"transportId,omitempty"`
	Tenant      string   `json:"tenant,omitempty"`
	RegisteredAt int64   `json:"registeredAt"`
	LastSeen    int64    `json:"lastSeen"`
}

// a2aEnvelope is the signed unit on the wire (§2). ID/at/recipients/
// deliveredVia are assigned by the receiving store — NOT trusted from the wire.
type a2aEnvelope struct {
	ID        string   `json:"id"`
	Sender    string   `json:"sender"`
	To        string   `json:"to"`
	ChannelID string   `json:"channelId"`
	TS        int64    `json:"ts"`
	Nonce     string   `json:"nonce"`
	Body      string   `json:"body"`
	Signature string   `json:"signature"`
	Recipients []string `json:"recipients,omitempty"`
	DeliveredVia []string `json:"deliveredVia,omitempty"`
	At        int64    `json:"at,omitempty"`
}

// a2aCanonical renders the EXACT signed byte sequence (§2.1): no JSON
// canonicalization, no trimming, no line-ending normalization.
func a2aCanonical(env a2aEnvelope) []byte {
	return []byte(strings.Join([]string{
		env.Sender, env.To, env.ChannelID, a2aDecimal(env.TS), env.Nonce, env.Body,
	}, "|"))
}

// a2aDecimal renders int64 in plain decimal (the signed form of ts).
func a2aDecimal(v int64) string {
	// strconv would also work; kept local to keep this file self-contained
	// about the one number format that matters for signatures.
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var b [24]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// a2aStore holds the registry and the per-sender nonce set. In-memory with
// file persistence (.hypernexus/a2a-registry.json + a2a-nonces.json) because
// the nonce policy (§4: "unique per (sender) forever") must survive restarts —
// losing nonces would reopen a replay window.
type a2aStore struct {
	mu        sync.Mutex
	agents    map[string]a2aAgent
	nonces    map[string]map[string]int64 // sender -> nonce -> seenAt
	nonceTTL  time.Duration
	pathReg   string
	pathNonce string
	loaded    bool
}

var globalA2AStore = &a2aStore{
	agents:   map[string]a2aAgent{},
	nonces:   map[string]map[string]int64{},
	nonceTTL: 24 * time.Hour, // replay window is ±5min on ts; 24h is a generous belt
}

// ensureLoaded hydrates the store from disk once. File errors are logged, not
// fatal: an empty registry is a truthful state (nothing registered yet).
func (s *a2aStore) ensureLoaded(root string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loaded {
		return
	}
	s.pathReg = filepath.Join(root, ".hypernexus", "a2a-registry.json")
	s.pathNonce = filepath.Join(root, ".hypernexus", "a2a-nonces.json")
	if raw, err := os.ReadFile(s.pathReg); err == nil {
		var list []a2aAgent
		if json.Unmarshal(raw, &list) == nil {
			for _, a := range list {
				s.agents[a.ID] = a
			}
		}
	}
	if raw, err := os.ReadFile(s.pathNonce); err == nil {
		var n map[string]map[string]int64
		if json.Unmarshal(raw, &n) == nil {
			s.nonces = n
		}
	}
	s.loaded = true
}

func (s *a2aStore) persistLocked() {
	if s.pathReg == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(s.pathReg), 0o755)
	if list, err := json.Marshal(listAgents(s.agents)); err == nil {
		_ = os.WriteFile(s.pathReg, list, 0o644)
	}
	// Prune expired nonces before writing (bounded growth).
	cutoff := time.Now().Add(-s.nonceTTL).UnixMilli()
	for sender, set := range s.nonces {
		for n, at := range set {
			if at < cutoff {
				delete(set, n)
			}
		}
		if len(set) == 0 {
			delete(s.nonces, sender)
		}
	}
	if raw, err := json.Marshal(s.nonces); err == nil {
		_ = os.WriteFile(s.pathNonce, raw, 0o644)
	}
}

// a2aIDPattern is the interop's agent-id grammar (§1).
var a2aIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-_.]{1,80}$`)

// parseA2APublicKey accepts SPKI DER PEM (PKIX) for an Ed25519 public key.
func parseA2APublicKey(pemStr string) (ed25519.PublicKey, error) {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, errA2ANoPEM
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	ed, ok := key.(ed25519.PublicKey)
	if !ok {
		return nil, errA2ANotEd25519
	}
	return ed, nil
}

var (
	errA2ANoPEM       = errors.New("no PEM block found")
	errA2ANotEd25519 = errors.New("public key is not Ed25519")
)

// newA2AID assigns the receiving-store UUID (§2.3: id is NOT trusted from the
// wire). Random 128-bit hex is sufficient: collisions are a non-issue at this
// scale and the id is local bookkeeping, not identity.
func newA2AID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand failing is a broken-system state; fall back to a
		// timestamp id rather than returning an empty identifier.
		return "a2a-" + a2aDecimal(time.Now().UnixNano())
	}
	return "a2a-" + hex.EncodeToString(b[:])
}

func listAgents(m map[string]a2aAgent) []a2aAgent {
	out := make([]a2aAgent, 0, len(m))
	for _, a := range m {
		out = append(out, a)
	}
	return out
}

// handleA2ARegister: POST /api/a2a/register — extension/agent enrollment.
// The public key is the identity; an ID re-registration ROTATES the key
// (last writer wins) because device key rotation is legitimate, but every
// rotation is auditable through the registry's RegisteredAt/LastSeen record.
func (s *Server) handleA2ARegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	var agent a2aAgent
	if err := json.NewDecoder(r.Body).Decode(&agent); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
		return
	}
	agent.ID = strings.TrimSpace(strings.ToLower(agent.ID))
	if !a2aIDPattern.MatchString(agent.ID) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid agent id (want ^[a-z0-9][a-z0-9-_.]{1,80}$)"})
		return
	}
	if _, err := parseA2APublicKey(agent.PublicKeyPem); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid publicKeyPem: " + err.Error()})
		return
	}
	globalA2AStore.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2AStore.mu.Lock()
	now := time.Now().UnixMilli()
	if prev, ok := globalA2AStore.agents[agent.ID]; ok {
		agent.RegisteredAt = prev.RegisteredAt
	} else {
		agent.RegisteredAt = now
	}
	agent.LastSeen = now
	globalA2AStore.agents[agent.ID] = agent
	globalA2AStore.persistLocked()
	globalA2AStore.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{"id": agent.ID, "registeredAt": agent.RegisteredAt}})
}

// handleA2ARegistry: GET /api/a2a/registry — registry listing (public keys
// are public by design; private keys never reach the server).
func (s *Server) handleA2ARegistry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	globalA2AStore.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2AStore.mu.Lock()
	list := listAgents(globalA2AStore.agents)
	globalA2AStore.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": list, "count": len(list)})
}

// handleA2AEnvelope: POST /api/a2a/envelope — the signed-envelope ingress.
// Validation order is the spec's (§2.2); every rejection happens BEFORE any
// side effect (no nonce recorded, nothing persisted, nothing forwarded).
func (s *Server) handleA2AEnvelope(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	var env a2aEnvelope
	if err := json.NewDecoder(r.Body).Decode(&env); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
		return
	}
	globalA2AStore.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2AStore.mu.Lock()
	defer globalA2AStore.mu.Unlock()

	reject := func(code int, reason string) {
		writeJSON(w, code, map[string]any{"success": false, "error": reason, "check": reason})
	}

	// Check 1 — sender registered (403).
	sender, ok := globalA2AStore.agents[strings.TrimSpace(strings.ToLower(env.Sender))]
	if !ok {
		reject(http.StatusForbidden, "sender is not registered")
		return
	}

	// Check 2 — body non-empty string (400).
	if strings.TrimSpace(env.Body) == "" {
		reject(http.StatusBadRequest, "body must be a non-empty string")
		return
	}

	// Check 3 — exactly one of to / channelId (400).
	hasTo := strings.TrimSpace(env.To) != ""
	hasCh := strings.TrimSpace(env.ChannelID) != ""
	if hasTo == hasCh {
		reject(http.StatusBadRequest, "exactly one of to / channelId is required")
		return
	}

	// Check 4 — to registered / channelId exists (404).
	if hasTo {
		if _, ok := globalA2AStore.agents[strings.TrimSpace(strings.ToLower(env.To))]; !ok {
			reject(http.StatusNotFound, "recipient is not registered")
			return
		}
	}
	// Channel registry carries the SERVER-SIDE topic that check 10 keys on —
	// a message's self-declared topic is attacker-controlled and never used.
	var channel a2aChannel
	if hasCh {
		globalA2APolicy.ensureLoaded(s.cfg.WorkspaceRoot)
		globalA2APolicy.mu.Lock()
		ch, ok := globalA2APolicy.channels[strings.TrimSpace(strings.ToLower(env.ChannelID))]
		globalA2APolicy.mu.Unlock()
		if !ok {
			reject(http.StatusNotFound, "channel does not exist on this node")
			return
		}
		channel = ch

		// Check 5 — channel send: sender is a channel member (403).
		member := false
		for _, m := range channel.Members {
			if strings.EqualFold(strings.TrimSpace(m), sender.ID) {
				member = true
				break
			}
		}
		if !member {
			globalA2APolicy.auditReject(sender.ID, channel.ID, "sender is not a channel member")
			reject(http.StatusForbidden, "sender is not a channel member")
			return
		}

		// Check 9 (channel variant) — same-tenant routing (403).
		if channel.Tenant != "" && sender.Tenant != "" && channel.Tenant != sender.Tenant {
			globalA2APolicy.auditReject(sender.ID, channel.ID, "cross-tenant send denied")
			reject(http.StatusForbidden, "cross-tenant send denied")
			return
		}
	}

	// Check 6 — ts within ±5 minutes (400). Checked before the signature so
	// clock-skewed garbage never reaches crypto; order among 5-8 is not
	// observable to callers beyond the error code.
	skew := time.Since(time.UnixMilli(env.TS))
	if skew < 0 {
		skew = -skew
	}
	if skew > 5*time.Minute {
		reject(http.StatusBadRequest, "ts outside ±5 minute window")
		return
	}

	// Check 7 — nonce unseen from this sender (409 replay).
	set := globalA2AStore.nonces[sender.ID]
	if set == nil {
		set = map[string]int64{}
		globalA2AStore.nonces[sender.ID] = set
	}
	if strings.TrimSpace(env.Nonce) == "" {
		reject(http.StatusBadRequest, "nonce is required")
		return
	}
	if _, seen := set[env.Nonce]; seen {
		reject(http.StatusConflict, "replayed nonce")
		return
	}

	// Check 8 — Ed25519 signature verifies against the registered key (403).
	pub, err := parseA2APublicKey(sender.PublicKeyPem)
	if err != nil {
		reject(http.StatusForbidden, "sender registered key is unusable")
		return
	}
	sig, err := base64.StdEncoding.DecodeString(env.Signature)
	if err != nil || !ed25519.Verify(pub, a2aCanonical(env), sig) {
		reject(http.StatusForbidden, "signature verification failed (forge)")
		return
	}

	// Check 9 — same-tenant routing (403). Tenant IDs in signed messages are
	// NOT authorization (consensus: enforcement at the identity boundary);
	// here the boundary is the registry record's tenant vs the recipient's.
	if hasTo {
		recipient := globalA2AStore.agents[strings.TrimSpace(strings.ToLower(env.To))]
		if sender.Tenant != "" && recipient.Tenant != "" && sender.Tenant != recipient.Tenant {
			reject(http.StatusForbidden, "cross-tenant send denied")
			return
		}
	}

	// Check 10 — flow-rule policy on the channel's server-side topic: gated
	// topics refuse DOM-tier hops. Default-deny for gated topics with no
	// explicit rule. Rejections are VISIBLE (403 + audit entry), never
	// silently dropped and never silently routed (interop §5 Gate 3).
	if hasCh {
		globalA2APolicy.mu.Lock()
		rule := flowRuleFor(globalA2APolicy.rules, channel.Topic, channel.Visibility)
		globalA2APolicy.mu.Unlock()
		if domTierHop(env.DeliveredVia) && strings.EqualFold(rule.DomTier, "refuse") {
			reason := "flow-rule violation: topic \"" + channel.Topic + "\" is " + channel.Visibility + " (" + rule.Note + "): DOM-tier content may not carry it"
			globalA2APolicy.auditReject(sender.ID, channel.ID, reason)
			reject(http.StatusForbidden, reason)
			return
		}
	}

	// Only now — after every check — record the nonce and persist the
	// received envelope (§2.3: id and at are assigned by the receiving store).
	set[env.Nonce] = time.Now().UnixMilli()
	globalA2AStore.persistLocked()
	sender.LastSeen = time.Now().UnixMilli()
	globalA2AStore.agents[sender.ID] = sender

	received := env
	received.ID = newA2AID()
	received.At = time.Now().UnixMilli()
	received.DeliveredVia = append(append([]string{}, env.DeliveredVia...), "hypernexus-kernel")
	if hasCh {
		for _, m := range channel.Members {
			if !strings.EqualFold(strings.TrimSpace(m), sender.ID) {
				received.Recipients = append(received.Recipients, m)
			}
		}
	}
	// Persist only after every check passed (§2.2: no side effects before).
	s.a2aRecordAccepted(received, channel, hasCh)
	// K5: seed the delivery record (submitted -> delivered on server-clock
	// timestamps); recipients advance it from there.
	recipient := strings.TrimSpace(strings.ToLower(env.To))
	if hasCh {
		recipient = strings.TrimSpace(strings.ToLower(env.ChannelID))
	}
	s.a2aRecordSubmitted(a2aMessage{a2aEnvelope: received}, recipient)

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    received,
		"note":    "accepted; observable via /api/a2a/observe (channels) or /api/a2a/inbox (direct)",
	})
}
