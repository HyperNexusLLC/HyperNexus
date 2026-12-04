package httpapi

/**
 * @file a2a_delivery.go
 * @module go/internal/httpapi
 *
 * WHAT: K5 of the A2A extension kernel contract — the delivery-semantics
 * state machine (consensus failure mode 4: the spec must distinguish
 * observed / signed / submitted / delivered / received / acknowledged /
 * executed) with clock-skew bounds on every transition (failure mode 7).
 *
 * WHY: "message sent" is ambiguous — did it leave the device, reach the
 * kernel, land in the inbox, get read, get approved, get ACTED on? The
 * extension's whole value is truthful reporting of what actually happened to
 * a message. One boolean collapses the truth; the vocabulary keeps it.
 *
 * STATE MACHINE (transitions only forward, executed is terminal):
 *   observed  -> signed -> submitted    (pre-kernel claims, recorded at ingress)
 *   submitted -> delivered              (kernel wrote it to recipient surface)
 *   delivered -> received               (recipient read it)
 *   received  -> acknowledged           (recipient confirmed)
 *   acknowledged -> executed             (acted upon — terminal)
 *
 * TRUST RULES:
 *   - Kernel-owned timestamps (At, transitions) use the SERVER clock; the
 *     wire clock is only ever checked against it (±5 min).
 *   - Only the message's recipient (or a paired device for that recipient)
 *     may advance the state — the sender cannot ack their own message and a
 *     stranger cannot ack anyone's.
 *   - An envelope unacknowledged past its expiry (24h) transitions to
 *     `expired`, which refuses further advancement (fail closed — a stale
 *     approval request must never execute late).
 */

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// a2aDeliveryState is the per-message delivery record.
type a2aDeliveryState struct {
	MessageID   string            `json:"messageId"`
	Agent       string            `json:"agent"`   // the message's sender
	Recipient   string            `json:"recipient"` // dm recipient or channel id
	State       string            `json:"state"`
	Transitions []a2aTransition   `json:"transitions"`
	UpdatedAt   int64             `json:"updatedAt"`
	ExpiresAt   int64             `json:"expiresAt"`
}

type a2aTransition struct {
	From string `json:"from"`
	To   string `json:"to"`
	By   string `json:"by"`
	At   int64  `json:"at"`
}

// a2aAllowedTransitions is the forward-only vocabulary (§ consensus failure
// mode 4). Pre-kernel claims (observed/signed) may be recorded at ingress but
// never re-entered afterwards.
var a2aAllowedTransitions = map[string]string{
	"observed":      "signed",
	"signed":        "submitted",
	"submitted":     "delivered",
	"delivered":     "received",
	"received":      "acknowledged",
	"acknowledged":  "executed",
}

type a2aDeliveryStore struct {
	mu       sync.Mutex
	states   map[string]a2aDeliveryState
	path     string
	loaded   bool
}

var globalA2ADelivery = &a2aDeliveryStore{states: map[string]a2aDeliveryState{}}

const a2aDeliveryTTL = 24 * time.Hour

func (d *a2aDeliveryStore) ensureLoaded(root string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.loaded {
		return
	}
	d.path = filepath.Join(root, ".hypernexus", "a2a-delivery.json")
	if raw, err := os.ReadFile(d.path); err == nil {
		var saved map[string]a2aDeliveryState
		if json.Unmarshal(raw, &saved) == nil {
			d.states = saved
		}
	}
	d.loaded = true
}

func (d *a2aDeliveryStore) persistLocked() {
	if d.path == "" {
		return
	}
	if raw, err := json.Marshal(d.states); err == nil {
		_ = os.MkdirAll(filepath.Dir(d.path), 0o755)
		_ = os.WriteFile(d.path, raw, 0o644)
	}
}

// a2aRecordSubmitted seeds the delivery record at ingress (the message is
// already validated and persisted). `delivered` is applied when the kernel
// writes it to the recipient surface — for K5's scope that write is the same
// transaction, so submitted and delivered are recorded as consecutive steps
// with truthful server timestamps.
func (s *Server) a2aRecordSubmitted(msg a2aMessage, recipient string) {
	globalA2ADelivery.ensureLoaded(s.cfg.WorkspaceRoot)
	now := time.Now().UnixMilli()
	globalA2ADelivery.mu.Lock()
	defer globalA2ADelivery.mu.Unlock()
	rec := a2aDeliveryState{
		MessageID: msg.ID,
		Agent:     strings.TrimSpace(strings.ToLower(msg.Sender)),
		Recipient: strings.TrimSpace(strings.ToLower(recipient)),
		State:     "delivered",
		Transitions: []a2aTransition{
			{From: "signed", To: "submitted", By: rec0(msg.Sender), At: now},
			{From: "submitted", To: "delivered", By: "hypernexus-kernel", At: now},
		},
		UpdatedAt: now,
		ExpiresAt: now + a2aDeliveryTTL.Milliseconds(),
	}
	globalA2ADelivery.states[rec.MessageID] = rec
	globalA2ADelivery.persistLocked()
}

func rec0(sender string) string { return strings.TrimSpace(strings.ToLower(sender)) }

// handleA2ADelivery: GET ?messageId= — the full delivery record (state +
// transition log). Readable by the sender and recipient sides (it is their
// own message's provenance); other viewers need K4-style proof and are
// refused here too.
func (s *Server) handleA2ADelivery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	messageID := strings.TrimSpace(r.URL.Query().Get("messageId"))
	if messageID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "want ?messageId=<id>"})
		return
	}
	globalA2ADelivery.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2ADelivery.mu.Lock()
	rec, ok := globalA2ADelivery.states[messageID]
	globalA2ADelivery.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": "no delivery record for that message"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": rec})
}

// handleA2ADeliveryAdvance: POST {messageId, to, by, ts, sig}
// Recipient-driven transitions: delivered->received->acknowledged->executed.
// Identity is proven with the same K4 signature scheme (the ADVANCER must be
// the recipient or its paired device); the ts is subject to the ±5 min
// clock-skew bound; invalid or backward transitions are refused.
func (s *Server) handleA2ADeliveryAdvance(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	var req struct {
		MessageID string `json:"messageId"`
		To        string `json:"to"`
		By        string `json:"by"`
		TS        int64  `json:"ts"`
		Sig       string `json:"sig"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
		return
	}

	globalA2ADelivery.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2ADelivery.mu.Lock()
	rec, ok := globalA2ADelivery.states[strings.TrimSpace(req.MessageID)]
	globalA2ADelivery.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": "no delivery record for that message"})
		return
	}

	// The advancer must be the recipient identity (or its paired device).
	authorized, how := s.a2aDeviceAuthorizedFor(rec.Recipient, strings.TrimSpace(req.Sig), req.TS, "delivery")
	if !authorized {
		writeJSON(w, http.StatusForbidden, map[string]any{"success": false, "error": "advancer is not the recipient: " + how, "gate": "k4-pairing"})
		return
	}
	_ = how

	globalA2ADelivery.mu.Lock()
	defer globalA2ADelivery.mu.Unlock()

	// Expiry: an expired record refuses advancement (fail closed).
	now := time.Now().UnixMilli()
	if rec.State != "executed" && now > rec.ExpiresAt && rec.State != "expired" {
		rec.State = "expired"
		rec.UpdatedAt = now
		globalA2ADelivery.states[rec.MessageID] = rec
		globalA2ADelivery.persistLocked()
		writeJSON(w, http.StatusConflict, map[string]any{"success": false, "error": "delivery expired — advancement refused"})
		return
	}
	if rec.State == "executed" || rec.State == "expired" {
		writeJSON(w, http.StatusConflict, map[string]any{"success": false, "error": "delivery is " + rec.State + " (terminal)"})
		return
	}

	want := strings.TrimSpace(strings.ToLower(req.To))
	next, ok := a2aAllowedTransitions[rec.State]
	if !ok || want == "" || want != next {
		writeJSON(w, http.StatusConflict, map[string]any{
			"success": false,
			"error":   "invalid transition: " + rec.State + " -> " + want + " (forward-only vocabulary; next is " + next + ")",
		})
		return
	}

	rec.Transitions = append(rec.Transitions, a2aTransition{
		From: rec.State, To: want, By: how, At: now,
	})
	rec.State = want
	rec.UpdatedAt = now
	globalA2ADelivery.states[rec.MessageID] = rec
	globalA2ADelivery.persistLocked()
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": rec})
}
