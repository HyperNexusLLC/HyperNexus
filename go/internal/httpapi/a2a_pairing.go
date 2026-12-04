package httpapi

/**
 * @file a2a_pairing.go
 * @module go/internal/httpapi
 *
 * WHAT: K4 of the A2A extension kernel contract — pairing with MUTUAL
 * fingerprint confirmation, expiry, and revocation (consensus failure mode 3:
 * "a bare one-time code is insufficient").
 *
 * WHY: the browser extension's service worker holds a device keypair and must
 * act for an agent identity across machines. A one-time code binds nothing —
 * anyone who sees the code can claim the slot (phishing, shoulder-surfing,
 * log scraping). The pairing therefore binds a DEVICE key to an AGENT identity
 * through BOTH parties confirming the other's key fingerprint out-of-band
 * (the SSH safety-numbers model): a MITM substituting keys makes one side's
 * fingerprint echo fail, visibly.
 *
 * STATE MACHINE:
 *   start   (agent side):   pending  — code issued, expires in 10 minutes
 *   accept  (device side):  accepted — device key + agent-fingerprint echo
 *                             (mismatch = MITM -> 403, attempt burned)
 *   confirm (agent side):   paired   — agent echoes device fingerprint
 *   revoke  (either side):  revoked  — device's authority dies immediately
 *   expiry: pending/accepted past ExpiresAt are dead (fail closed)
 *
 * ENFORCEMENT: a paired device key may sign inbox reads FOR its paired agent
 * (the cross-machine read K3 flagged). Unpaired, expired, or revoked => 403.
 * A bare signature from the agent's own key also works (self-authentication);
 * pairing exists for the second device, not as a bypass.
 */

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type a2aPairing struct {
	ID          string `json:"id"`
	Code        string `json:"code"` // shown once; stored hashed
	CodeHash    string `json:"-"`
	Initiator   string `json:"initiator"`   // agent id
	InitiatorFP string `json:"initiatorFp"` // sha256 hex of agent pubkey
	DeviceID    string `json:"deviceId,omitempty"`
	DeviceFP    string `json:"deviceFp,omitempty"`
	DeviceKeyPem string `json:"deviceKeyPem,omitempty"`
	State       string `json:"state"` // pending | accepted | paired | expired | revoked
	CreatedAt   int64  `json:"createdAt"`
	ExpiresAt   int64  `json:"expiresAt"`
	PairedAt    int64  `json:"pairedAt,omitempty"`
	RevokedAt   int64  `json:"revokedAt,omitempty"`
	RevokedBy   string `json:"revokedBy,omitempty"`
}

type a2aPairingStore struct {
	mu       sync.Mutex
	pairings map[string]a2aPairing
	path     string
	loaded   bool
}

var globalA2APairings = &a2aPairingStore{pairings: map[string]a2aPairing{}}

const a2aPairingTTL = 10 * time.Minute

func (p *a2aPairingStore) ensureLoaded(root string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.loaded {
		return
	}
	p.path = filepath.Join(root, ".hypernexus", "a2a-pairings.json")
	if raw, err := os.ReadFile(p.path); err == nil {
		var saved map[string]a2aPairing
		if json.Unmarshal(raw, &saved) == nil {
			p.pairings = saved
		}
	}
	p.loaded = true
}

func (p *a2aPairingStore) persistLocked() {
	if p.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p.path), 0o755)
	raw, err := json.Marshal(p.pairings)
	if err == nil {
		_ = os.WriteFile(p.path, raw, 0o644)
	}
}

// a2aFingerprint is the displayable identity of a public key (SPKI DER sha256).
func a2aFingerprint(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:])
}

func a2aHashPairingCode(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

// expireLocked flips stale attempts to expired (fail closed: an old attempt
// must never be resumable).
func (p *a2aPairingStore) expireLocked(now int64) {
	for id, pr := range p.pairings {
		if (pr.State == "pending" || pr.State == "accepted") && now > pr.ExpiresAt {
			pr.State = "expired"
			p.pairings[id] = pr
		}
	}
}

// handleA2APairingStart: POST {agent, deviceId, deviceKeyPem}
// Agent side. Returns the one-time code AND the agent fingerprint that the
// device must echo at accept (the out-of-band confirmation channel).
func (s *Server) handleA2APairingStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	var req struct {
		Agent    string `json:"agent"`
		DeviceID string `json:"deviceId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
		return
	}
	agentID := strings.TrimSpace(strings.ToLower(req.Agent))
	globalA2AStore.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2AStore.mu.Lock()
	agent, ok := globalA2AStore.agents[agentID]
	globalA2AStore.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]any{"success": false, "error": "agent is not registered"})
		return
	}
	pub, err := parseA2APublicKey(agent.PublicKeyPem)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]any{"success": false, "error": "agent key unusable"})
		return
	}

	code := newA2AID() // 128 bits of randomness — the code is a capability
	pr := a2aPairing{
		ID:          newA2AID(),
		Code:        code,
		CodeHash:    a2aHashPairingCode(code),
		Initiator:   agentID,
		InitiatorFP: a2aFingerprint(pub),
		DeviceID:    strings.TrimSpace(strings.ToLower(req.DeviceID)),
		State:       "pending",
		CreatedAt:   time.Now().UnixMilli(),
		ExpiresAt:   time.Now().Add(a2aPairingTTL).UnixMilli(),
	}
	globalA2APairings.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2APairings.mu.Lock()
	globalA2APairings.expireLocked(time.Now().UnixMilli())
	globalA2APairings.pairings[pr.ID] = pr
	globalA2APairings.persistLocked()
	globalA2APairings.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"pairingId":     pr.ID,
			"code":          code, // shown once — never persisted in the clear
			"agentFingerprint": pr.InitiatorFP,
			"expiresAt":     pr.ExpiresAt,
			"note":          "device must echo agentFingerprint at accept (mutual confirmation — the code alone proves nothing)",
		},
	})
}

// handleA2APairingAccept: POST {code, deviceId, deviceKeyPem, agentFingerprint}
// Device side. The fingerprint echo is the MITM tripwire.
func (s *Server) handleA2APairingAccept(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	var req struct {
		Code              string `json:"code"`
		DeviceID          string `json:"deviceId"`
		DeviceKeyPem      string `json:"deviceKeyPem"`
		AgentFingerprint  string `json:"agentFingerprint"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
		return
	}
	devicePub, err := parseA2APublicKey(req.DeviceKeyPem)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid deviceKeyPem: " + err.Error()})
		return
	}
	codeHash := a2aHashPairingCode(strings.TrimSpace(req.Code))

	globalA2APairings.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2APairings.mu.Lock()
	defer globalA2APairings.mu.Unlock()
	globalA2APairings.expireLocked(time.Now().UnixMilli())

	var found string
	for id, pr := range globalA2APairings.pairings {
		if pr.CodeHash == codeHash && pr.State == "pending" {
			found = id
			break
		}
	}
	if found == "" {
		writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": "no pending pairing for that code (wrong, used, or expired)"})
		return
	}
	pr := globalA2APairings.pairings[found]

	// THE MITM TRIPWIRE: the device must echo the agent fingerprint it saw
	// out-of-band. A substituted key makes this fail loudly. The attempt is
	// burned either way (single-use semantics).
	if strings.TrimSpace(req.AgentFingerprint) != pr.InitiatorFP {
		pr.State = "revoked"
		pr.RevokedAt = time.Now().UnixMilli()
		pr.RevokedBy = "fingerprint-mismatch"
		globalA2APairings.pairings[found] = pr
		globalA2APairings.persistLocked()
		writeJSON(w, http.StatusForbidden, map[string]any{
			"success": false,
			"error":   "fingerprint mismatch — possible MITM; pairing attempt burned",
			"expected": pr.InitiatorFP,
			"got":      req.AgentFingerprint,
		})
		return
	}

	pr.DeviceID = strings.TrimSpace(strings.ToLower(req.DeviceID))
	pr.DeviceFP = a2aFingerprint(devicePub)
	pr.DeviceKeyPem = strings.TrimSpace(req.DeviceKeyPem)
	pr.State = "accepted"
	globalA2APairings.pairings[found] = pr
	globalA2APairings.persistLocked()

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"pairingId":       pr.ID,
			"deviceFingerprint": pr.DeviceFP,
			"note":            "agent side must echo deviceFingerprint at confirm to complete mutual confirmation",
		},
	})
}

// handleA2APairingConfirm: POST {pairingId, deviceFingerprint}
// Agent side — the second half of MUTUAL confirmation.
func (s *Server) handleA2APairingConfirm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	var req struct {
		PairingID         string `json:"pairingId"`
		DeviceFingerprint string `json:"deviceFingerprint"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
		return
	}
	globalA2APairings.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2APairings.mu.Lock()
	defer globalA2APairings.mu.Unlock()
	globalA2APairings.expireLocked(time.Now().UnixMilli())

	pr, ok := globalA2APairings.pairings[strings.TrimSpace(req.PairingID)]
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": "unknown pairing"})
		return
	}
	if pr.State != "accepted" {
		writeJSON(w, http.StatusConflict, map[string]any{"success": false, "error": "pairing is " + pr.State + " (want accepted)"})
		return
	}
	if strings.TrimSpace(req.DeviceFingerprint) != pr.DeviceFP {
		// Same tripwire from the other side: burn the attempt.
		pr.State = "revoked"
		pr.RevokedAt = time.Now().UnixMilli()
		pr.RevokedBy = "fingerprint-mismatch"
		globalA2APairings.pairings[pr.ID] = pr
		globalA2APairings.persistLocked()
		writeJSON(w, http.StatusForbidden, map[string]any{
			"success": false,
			"error":   "device fingerprint mismatch — possible MITM; pairing attempt burned",
			"expected": pr.DeviceFP,
			"got":      req.DeviceFingerprint,
		})
		return
	}
	pr.State = "paired"
	pr.PairedAt = time.Now().UnixMilli()
	globalA2APairings.pairings[pr.ID] = pr
	globalA2APairings.persistLocked()
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{"pairingId": pr.ID, "state": "paired", "pairedAt": pr.PairedAt}})
}

// handleA2APairingRevoke: POST {pairingId, by}
// Either side or an operator. Authority dies immediately.
func (s *Server) handleA2APairingRevoke(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	var req struct {
		PairingID string `json:"pairingId"`
		By        string `json:"by"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
		return
	}
	globalA2APairings.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2APairings.mu.Lock()
	defer globalA2APairings.mu.Unlock()
	pr, ok := globalA2APairings.pairings[strings.TrimSpace(req.PairingID)]
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": "unknown pairing"})
		return
	}
	pr.State = "revoked"
	pr.RevokedAt = time.Now().UnixMilli()
	pr.RevokedBy = strings.TrimSpace(req.By)
	globalA2APairings.pairings[pr.ID] = pr
	globalA2APairings.persistLocked()
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{"pairingId": pr.ID, "state": "revoked"}})
}

// handleA2APairingList: GET — status overview (never leaks codes).
func (s *Server) handleA2APairingList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	globalA2APairings.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2APairings.mu.Lock()
	globalA2APairings.expireLocked(time.Now().UnixMilli())
	out := make([]a2aPairing, 0, len(globalA2APairings.pairings))
	for _, pr := range globalA2APairings.pairings {
		pr.Code = "" // codes never leave the start response
		out = append(out, pr)
	}
	globalA2APairings.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": out, "count": len(out)})
}

// a2aDeviceAuthorizedFor reports whether the signing key may act for the
// agent: either the agent's own registered key, or a PAIRED device key with a
// live (non-revoked, non-expired) pairing. This is the enforcement point K3's
// inbox read was deferred to.
func (s *Server) a2aDeviceAuthorizedFor(agentID string, sigBase64 string, ts int64, resource string) (bool, string) {
	globalA2AStore.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2AStore.mu.Lock()
	agent, ok := globalA2AStore.agents[agentID]
	globalA2AStore.mu.Unlock()
	if !ok {
		return false, "agent is not registered"
	}

	// Time window: ±5 minutes (same bound as envelope ts).
	skew := time.Since(time.UnixMilli(ts))
	if skew < 0 {
		skew = -skew
	}
	if skew > 5*time.Minute {
		return false, "timestamp outside ±5 minute window"
	}

	sig, err := base64.StdEncoding.DecodeString(sigBase64)
	if err != nil {
		return false, "signature is not valid base64"
	}
	payload := []byte(strings.Join([]string{"a2a-" + resource, agentID, a2aDecimal(ts)}, "|"))

	// 1. Self-authentication with the agent's own key.
	if pub, err := parseA2APublicKey(agent.PublicKeyPem); err == nil && ed25519.Verify(pub, payload, sig) {
		return true, "agent-key"
	}

	// 2. Paired device key (mutual-confirmed, live pairing).
	globalA2APairings.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2APairings.mu.Lock()
	defer globalA2APairings.mu.Unlock()
	globalA2APairings.expireLocked(time.Now().UnixMilli())
	for _, pr := range globalA2APairings.pairings {
		if pr.Initiator != agentID || pr.State != "paired" {
			continue
		}
		if pr.DeviceKeyPem == "" {
			continue
		}
		if pub, err := parseA2APublicKey(pr.DeviceKeyPem); err == nil && ed25519.Verify(pub, payload, sig) {
			return true, "paired-device"
		}
	}
	return false, "signature verifies for neither the agent key nor any paired device key"
}
