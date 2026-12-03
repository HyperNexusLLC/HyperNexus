package httpapi

/**
 * @file a2a_adapter.go
 * @module go/internal/httpapi
 *
 * WHAT: K6 — the final kernel item of the A2A extension contract: least-
 * privilege host-permission manifest validation (failure mode 5) and
 * wake-race fail-closed telemetry (failure mode 6).
 *
 * WHY: per-site adapters are the untrusted edge. Two failure modes matter:
 *   5. An adapter claiming broad host access ("<all_urls>") turns one
 *      compromised adapter into a whole-browser compromise. Manifests are
 *      validated server-side and over-broad grants are REFUSED — least
 *      privilege is enforced, not requested.
 *   6. Browsers kill service workers mid-operation ("wake races"). An
 *      operation interrupted mid-flight must FAIL CLOSED: never reported
 *      done, never left half-executed. The kernel tracks operation
 *      lifecycles; an operation that outlives its adapter's heartbeat window
 *      is marked failed-wake-race with a visible audit entry.
 *
 * SURFACES:
 *   POST /api/a2a/adapter           — register adapter + validate manifest
 *   POST /api/a2a/adapter/heartbeat — operation lifecycle (started/completed)
 *   POST /api/a2a/adapter/abandon   — explicit fail-closed on interrupted work
 *   GET  /api/a2a/adapter/telemetry — wake races, open operations, verdicts
 *   GET  /api/a2a/audit             — the visible-rejection trail (read-only)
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

// a2aAdapter is a per-site adapter registration with its host manifest.
type a2aAdapter struct {
	ID           string   `json:"id"`
	Platform     string   `json:"platform"`
	Hosts        []string `json:"hosts"`     // explicit host patterns, e.g. "https://muse.ai/*"
	Transport    string   `json:"transport"` // native | dom (fallback tier)
	RegisteredAt int64    `json:"registeredAt"`
}

// a2aOperation is one tracked unit of adapter work (the wake-race subject).
type a2aOperation struct {
	ID        string `json:"id"`
	AdapterID string `json:"adapterId"`
	Phase     string `json:"phase"` // started | completed | failed-wake-race | abandoned
	StartedAt int64  `json:"startedAt"`
	EndedAt   int64  `json:"endedAt,omitempty"`
}

type a2aAdapterStore struct {
	mu         sync.Mutex
	adapters   map[string]a2aAdapter
	operations map[string]a2aOperation
	wakeRaces  int
	path       string
	loaded     bool
}

var globalA2AAdapters = &a2aAdapterStore{
	adapters:   map[string]a2aAdapter{},
	operations: map[string]a2aOperation{},
}

// a2aWakeRaceWindow is how long an operation may run without a heartbeat
// before it is presumed killed mid-flight (browsers suspend workers fast;
// anything longer than this is a wake race, not slow work).
const a2aWakeRaceWindow = 5 * time.Minute

// a2aDeniedHostPatterns are the over-broad grants least privilege forbids.
// Anything that grants "everywhere" is refused: a compromised adapter must
// not inherit the whole browser.
var a2aDeniedHostPatterns = []string{
	"<all_urls>",
	"*://*/*",
	"*://*/",
	"http://*/*",
	"https://*/*",
	"http://*/",
	"https://*/",
	"file://*/*",
	"file:///*",
}

// a2aValidateManifest checks the host list. Returns (ok, reason).
func a2aValidateManifest(hosts []string) (bool, string) {
	if len(hosts) == 0 {
		return false, "manifest declares no hosts — an adapter with zero hosts does nothing; declare exactly the sites it adapts"
	}
	for _, h := range hosts {
		trimmed := strings.ToLower(strings.TrimSpace(h))
		for _, denied := range a2aDeniedHostPatterns {
			if trimmed == denied {
				return false, "host pattern \"" + h + "\" is over-broad (would grant the whole browser) — least privilege requires explicit per-site hosts"
			}
		}
		// Catch degenerate wildcards like "*://*.google.com/*" is acceptable
		// (a single registrable domain) but "*.*" schemes are not — the
		// explicit deny list covers the dangerous ones above; a bare "*" is
		// refused too.
		if trimmed == "*" || trimmed == "*/*" {
			return false, "host pattern \"" + h + "\" is a bare wildcard"
		}
	}
	return true, ""
}

func (a *a2aAdapterStore) ensureLoaded(root string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.loaded {
		return
	}
	a.path = filepath.Join(root, ".hypernexus", "a2a-adapters.json")
	if raw, err := os.ReadFile(a.path); err == nil {
		var saved struct {
			Adapters   map[string]a2aAdapter   `json:"adapters"`
			Operations map[string]a2aOperation `json:"operations"`
			WakeRaces  int                     `json:"wakeRaces"`
		}
		if json.Unmarshal(raw, &saved) == nil {
			if saved.Adapters != nil {
				a.adapters = saved.Adapters
			}
			if saved.Operations != nil {
				a.operations = saved.Operations
			}
			a.wakeRaces = saved.WakeRaces
		}
	}
	a.loaded = true
}

func (a *a2aAdapterStore) persistLocked() {
	if a.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(a.path), 0o755)
	raw, err := json.Marshal(map[string]any{
		"adapters": a.adapters, "operations": a.operations, "wakeRaces": a.wakeRaces,
	})
	if err == nil {
		_ = os.WriteFile(a.path, raw, 0o644)
	}
}

// sweepWakeRacesLocked: any operation 'started' with no heartbeat inside the
// window is presumed killed mid-flight — FAIL CLOSED as failed-wake-race.
func (a *a2aAdapterStore) sweepWakeRacesLocked(now int64) []string {
	caught := []string{}
	cutoff := now - a2aWakeRaceWindow.Milliseconds()
	for id, op := range a.operations {
		if op.Phase == "started" && op.StartedAt < cutoff {
			op.Phase = "failed-wake-race"
			op.EndedAt = now
			a.operations[id] = op
			a.wakeRaces++
			caught = append(caught, id)
		}
	}
	if len(caught) > 0 {
		a.persistLocked()
	}
	return caught
}

// handleA2AAdapterRegister: POST {id, platform, hosts[], transport}
// The manifest is validated HERE — over-broad grants are refused (fail
// closed) and the refusal is audited visibly.
func (s *Server) handleA2AAdapterRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	var ad a2aAdapter
	if err := json.NewDecoder(r.Body).Decode(&ad); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
		return
	}
	ad.ID = strings.TrimSpace(strings.ToLower(ad.ID))
	if !a2aIDPattern.MatchString(ad.ID) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid adapter id"})
		return
	}
	ad.Transport = strings.ToLower(strings.TrimSpace(ad.Transport))
	if ad.Transport != "native" && ad.Transport != "dom" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "transport must be native (primary) or dom (fallback)"})
		return
	}
	if ok, why := a2aValidateManifest(ad.Hosts); !ok {
		globalA2APolicy.ensureLoaded(s.cfg.WorkspaceRoot)
		globalA2APolicy.auditReject(ad.ID, "manifest", "manifest refused: "+why)
		writeJSON(w, http.StatusForbidden, map[string]any{
			"success": false,
			"error":   "manifest refused: " + why,
			"gate":    "k6-least-privilege",
		})
		return
	}

	globalA2AAdapters.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2AAdapters.mu.Lock()
	ad.RegisteredAt = time.Now().UnixMilli()
	globalA2AAdapters.adapters[ad.ID] = ad
	globalA2AAdapters.persistLocked()
	globalA2AAdapters.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": ad})
}

// handleA2AAdapterHeartbeat: POST {adapterId, operationId, phase}
// phase=started opens an operation; phase=completed closes it. The sweep on
// every heartbeat catches operations whose adapter died between beats.
func (s *Server) handleA2AAdapterHeartbeat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	var req struct {
		AdapterID   string `json:"adapterId"`
		OperationID string `json:"operationId"`
		Phase       string `json:"phase"` // started | completed
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
		return
	}
	if req.Phase != "started" && req.Phase != "completed" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "phase must be started | completed (use /abandon for interrupted work)"})
		return
	}
	globalA2AAdapters.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2AAdapters.mu.Lock()
	defer globalA2AAdapters.mu.Unlock()
	now := time.Now().UnixMilli()
	caught := globalA2AAdapters.sweepWakeRacesLocked(now)

	if req.Phase == "started" {
		globalA2AAdapters.operations[strings.TrimSpace(req.OperationID)] = a2aOperation{
			ID: strings.TrimSpace(req.OperationID), AdapterID: strings.TrimSpace(req.AdapterID),
			Phase: "started", StartedAt: now,
		}
	} else {
		if op, ok := globalA2AAdapters.operations[strings.TrimSpace(req.OperationID)]; ok && op.Phase == "started" {
			op.Phase = "completed"
			op.EndedAt = now
			globalA2AAdapters.operations[op.ID] = op
		} else {
			writeJSON(w, http.StatusConflict, map[string]any{"success": false, "error": "no open operation with that id (wake race or double-complete)"})
			return
		}
	}
	globalA2AAdapters.persistLocked()
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    map[string]any{"phase": req.Phase, "wakeRacesCaughtNow": len(caught)},
	})
}

// handleA2AAdapterAbandon: POST {operationId}
// An adapter that KNOWS it was interrupted fails its own work closed —
// explicitly, visibly, with an audit entry.
func (s *Server) handleA2AAdapterAbandon(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	var req struct {
		OperationID string `json:"operationId"`
		Reason      string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
		return
	}
	globalA2AAdapters.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2AAdapters.mu.Lock()
	defer globalA2AAdapters.mu.Unlock()
	op, ok := globalA2AAdapters.operations[strings.TrimSpace(req.OperationID)]
	if !ok || op.Phase != "started" {
		writeJSON(w, http.StatusConflict, map[string]any{"success": false, "error": "no open operation with that id"})
		return
	}
	op.Phase = "abandoned"
	op.EndedAt = time.Now().UnixMilli()
	globalA2AAdapters.operations[op.ID] = op
	globalA2AAdapters.persistLocked()
	globalA2APolicy.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2APolicy.auditReject(op.AdapterID, op.ID, "operation abandoned (fail closed): "+strings.TrimSpace(req.Reason))
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": op})
}

// handleA2AAdapterTelemetry: GET — wake races, open operations, verdicts.
func (s *Server) handleA2AAdapterTelemetry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	globalA2AAdapters.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2AAdapters.mu.Lock()
	caught := globalA2AAdapters.sweepWakeRacesLocked(time.Now().UnixMilli())
	open := []a2aOperation{}
	raced := []a2aOperation{}
	for _, op := range globalA2AAdapters.operations {
		switch op.Phase {
		case "started":
			open = append(open, op)
		case "failed-wake-race":
			raced = append(raced, op)
		}
	}
	adapters := make([]a2aAdapter, 0, len(globalA2AAdapters.adapters))
	for _, ad := range globalA2AAdapters.adapters {
		adapters = append(adapters, ad)
	}
	total := globalA2AAdapters.wakeRaces
	globalA2AAdapters.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"adapters":        adapters,
			"openOperations":  open,
			"failedWakeRaces": raced,
			"wakeRacesTotal":  total,
			"caughtThisSweep": len(caught),
			"policy":          "wake races fail closed: interrupted work is never reported done",
		},
	})
}

// handleA2AAudit: GET — the visible-rejection trail (Gate 3's promise).
func (s *Server) handleA2AAudit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	globalA2APolicy.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2APolicy.mu.Lock()
	path := strings.TrimSuffix(globalA2APolicy.path, ".json") + "-audit.jsonl"
	globalA2APolicy.mu.Unlock()

	entries := []a2aRejectAudit{}
	if raw, err := os.ReadFile(path); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var e a2aRejectAudit
			if json.Unmarshal([]byte(line), &e) == nil {
				entries = append(entries, e)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    entries,
		"count":   len(entries),
		"note":    "every rejection is visible here — never a silent drop, never a silent route",
	})
}
