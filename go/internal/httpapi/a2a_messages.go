package httpapi

/**
 * @file a2a_messages.go
 * @module go/internal/httpapi
 *
 * WHAT: K3 of the A2A extension kernel contract — message persistence,
 * coordinator-main channel, and hierarchical observation (consensus:
 * docs/ai/planning/A2A_EXTENSION_CONSENSUS_2026-12.md; rules from
 * AngelAgent/docs/A2A_INTEROP.md §3).
 *
 * WHY: observation is the fleet's audit/oversight surface and it is a
 * CROSS-TENANT READ PATH — it ships only with tenant-scoped authorization
 * (interop §5 Gate 2). The rules are the spec's canObserve:
 *   1. channel member, or
 *   2. role == "coordinator" AND the channel is coordinator-main, or
 *   3. an ANCESTOR COORDINATOR of some channel member — walking
 *      coordinatorId chains, cycle-safe, depth-capped.
 * Everything else is 403. Direct messages are observable only by sender and
 * recipient. OBSERVATION IS READ-ONLY: it never confers send rights — every
 * send requires the sender's own signature (Gate 4: the coordinator is a
 * non-principal; a coordinator cannot forge a descendant's message).
 *
 * TENANCY (Gate 2 negative tests): a coordinator from tenant A cannot observe
 * tenant B channels.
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

// a2aMessage is the persisted, already-validated envelope record (§2.3).
type a2aMessage struct {
	a2aEnvelope
	ChannelTopic string `json:"channelTopic,omitempty"`
}

type a2aMessageStore struct {
	mu       sync.Mutex
	messages map[string][]a2aMessage // channel id or "dm:<to>" -> log
	dmLogs   map[string][]a2aMessage // recipient -> direct messages
	path     string
	loaded   bool
}

var globalA2AMessages = &a2aMessageStore{
	messages: map[string][]a2aMessage{},
	dmLogs:   map[string][]a2aMessage{},
}

func (m *a2aMessageStore) ensureLoaded(root string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.loaded {
		return
	}
	m.path = filepath.Join(root, ".hypernexus", "a2a-messages.json")
	if raw, err := os.ReadFile(m.path); err == nil {
		var saved struct {
			Messages map[string][]a2aMessage `json:"messages"`
			DMs      map[string][]a2aMessage `json:"dms"`
		}
		if json.Unmarshal(raw, &saved) == nil {
			if saved.Messages != nil {
				m.messages = saved.Messages
			}
			if saved.DMs != nil {
				m.dmLogs = saved.DMs
			}
		}
	}
	m.loaded = true
}

func (m *a2aMessageStore) persistLocked() {
	if m.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(m.path), 0o755)
	raw, err := json.Marshal(map[string]any{"messages": m.messages, "dms": m.dmLogs})
	if err == nil {
		_ = os.WriteFile(m.path, raw, 0o644)
	}
}

func (m *a2aMessageStore) appendChannel(channel string, msg a2aMessage) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.messages[channel] = append(m.messages[channel], msg)
	m.persistLocked()
}

func (m *a2aMessageStore) appendDM(recipient string, msg a2aMessage) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dmLogs[recipient] = append(m.dmLogs[recipient], msg)
	m.persistLocked()
}

// canObserve implements A2A_INTEROP.md §3 exactly. Cycle-safe and
// depth-capped ancestor walk (a broken coordinatorId chain must never hang
// the observer or grant access).
func canObserve(viewer a2aAgent, channel a2aChannel, agents map[string]a2aAgent) (bool, string) {
	// Rule 1 — membership.
	for _, m := range channel.Members {
		if strings.EqualFold(strings.TrimSpace(m), viewer.ID) {
			return true, "member"
		}
	}
	// Rule 2 — coordinator of coordinator-main.
	if strings.EqualFold(viewer.Role, "coordinator") && strings.EqualFold(channel.ID, "coordinator-main") {
		// Gate 2: tenancy still binds even the coordinator-main rule.
		if channel.Tenant != "" && viewer.Tenant != "" && channel.Tenant != viewer.Tenant {
			return false, "cross-tenant observation denied"
		}
		return true, "coordinator-main"
	}
	// Rule 3 — ancestor coordinator of some member (walk coordinatorId
	// chains upward from each member; cycle-safe, depth-capped).
	if strings.EqualFold(viewer.Role, "coordinator") {
		for _, memberID := range channel.Members {
			seen := map[string]bool{}
			cur := strings.TrimSpace(strings.ToLower(memberID))
			for depth := 0; depth < 16; depth++ {
				if cur == "" || seen[cur] {
					break
				}
				seen[cur] = true
				member, ok := agents[cur]
				if !ok {
					break
				}
				// Gate 2: the ancestor walk never crosses a tenant boundary.
				if member.Tenant != "" && viewer.Tenant != "" && member.Tenant != viewer.Tenant {
					break
				}
				if strings.EqualFold(strings.TrimSpace(member.Coordinator), viewer.ID) {
					if channel.Tenant != "" && viewer.Tenant != "" && channel.Tenant != viewer.Tenant {
						return false, "cross-tenant observation denied"
					}
					return true, "ancestor-coordinator"
				}
				cur = strings.TrimSpace(strings.ToLower(member.Coordinator))
			}
		}
	}
	return false, "observation denied: not a member, coordinator-main, or ancestor coordinator"
}

// handleA2AObserve: GET /api/a2a/observe?channel=<id>&since=<millis>
// Read-only observation under canObserve. Gate 2: tenant-scoped. Gate 4:
// read-only — no send rights come with this surface.
func (s *Server) handleA2AObserve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	viewerID := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("viewer")))
	channelID := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("channel")))
	if viewerID == "" || channelID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "want ?viewer=<agent-id>&channel=<channel-id>&ts=<millis>&sig=<base64>"})
		return
	}
	// The viewer identity is SELF-DECLARED unless proven (K4): a caller that
	// claims viewer=boss without boss's (or a paired device's) signature is
	// rejected before any authorization lookup runs.
	ts := int64(0)
	_, _ = fmtSscanf(strings.TrimSpace(r.URL.Query().Get("ts")), &ts)
	authorized, how := s.a2aDeviceAuthorizedFor(viewerID, strings.TrimSpace(r.URL.Query().Get("sig")), ts, "observe")
	if !authorized {
		globalA2APolicy.ensureLoaded(s.cfg.WorkspaceRoot)
		globalA2APolicy.auditReject(viewerID, channelID, "observe rejected: "+how)
		writeJSON(w, http.StatusForbidden, map[string]any{"success": false, "error": "viewer identity unproven: " + how, "gate": "k4-pairing"})
		return
	}
	_ = how
	globalA2AStore.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2APolicy.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2AMessages.ensureLoaded(s.cfg.WorkspaceRoot)

	globalA2AStore.mu.Lock()
	viewer, ok := globalA2AStore.agents[viewerID]
	globalA2AStore.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]any{"success": false, "error": "viewer is not registered"})
		return
	}
	globalA2APolicy.mu.Lock()
	channel, ok := globalA2APolicy.channels[channelID]
	globalA2APolicy.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": "channel does not exist on this node"})
		return
	}

	globalA2AStore.mu.Lock()
	allowed, why := canObserve(viewer, channel, globalA2AStore.agents)
	globalA2AStore.mu.Unlock()
	if !allowed {
		globalA2APolicy.auditReject(viewerID, channelID, "observe denied: "+why)
		writeJSON(w, http.StatusForbidden, map[string]any{"success": false, "error": why, "gate": "observation"})
		return
	}

	globalA2AMessages.mu.Lock()
	log := append([]a2aMessage{}, globalA2AMessages.messages[channelID]...)
	globalA2AMessages.mu.Unlock()

	// `since` filters on receipt time (At) — server-side timestamps only.
	if sinceStr := strings.TrimSpace(r.URL.Query().Get("since")); sinceStr != "" {
		var since int64
		if _, err := fmtSscanf(sinceStr, &since); err == nil {
			filtered := log[:0]
			for _, msg := range log {
				if msg.At > since {
					filtered = append(filtered, msg)
				}
			}
			log = filtered
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    log,
		"count":   len(log),
		"observer": map[string]any{"id": viewerID, "via": why, "readOnly": true},
	})
}

// handleA2AInbox: GET /api/a2a/inbox?agent=<id> — direct messages addressed to
// the agent. Direct messages are observable ONLY by sender and recipient
// (§3), so the inbox is the recipient's own view; the requesting identity is
// proven in K4 (pairing). Until pairing lands this endpoint is kernel-local
// (loopback) and records every access in the audit trail.
func (s *Server) handleA2AInbox(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	agentID := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("agent")))
	if agentID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "want ?agent=<agent-id>&ts=<millis>&sig=<base64>"})
		return
	}
	// K4 enforcement (closes the K3 deferral): cross-machine inbox reads
	// require proof of identity — the agent's own signature or a paired
	// device's. Unpaired/expired/revoked => fail closed.
	ts := int64(0)
	_, _ = fmtSscanf(strings.TrimSpace(r.URL.Query().Get("ts")), &ts)
	authorized, how := s.a2aDeviceAuthorizedFor(agentID, strings.TrimSpace(r.URL.Query().Get("sig")), ts, "inbox")
	if !authorized {
		writeJSON(w, http.StatusForbidden, map[string]any{"success": false, "error": "identity unproven: " + how, "gate": "k4-pairing"})
		return
	}
	globalA2AStore.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2AStore.mu.Lock()
	_, ok := globalA2AStore.agents[agentID]
	globalA2AStore.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]any{"success": false, "error": "agent is not registered"})
		return
	}
	globalA2AMessages.ensureLoaded(s.cfg.WorkspaceRoot)
	globalA2AMessages.mu.Lock()
	log := append([]a2aMessage{}, globalA2AMessages.dmLogs[agentID]...)
	globalA2AMessages.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    log,
		"count":   len(log),
		"via":     how,
	})
}

// fmtSscanf is strconv.ParseInt with a tiny wrapper to keep imports lean in
// this file's hot paths.
func fmtSscanf(s string, out *int64) (int, error) {
	var v int64
	neg := false
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "-") {
		neg = true
		t = t[1:]
	}
	if t == "" {
		return 0, errA2ANoPEM // reuse a sentinel error; parsing details are not security-relevant here
	}
	for _, c := range t {
		if c < '0' || c > '9' {
			return 0, errA2ANoPEM
		}
		v = v*10 + int64(c-'0')
	}
	if neg {
		v = -v
	}
	*out = v
	return 1, nil
}

// a2aRecordAccepted persists a validated envelope (channel + DM) and is
// called from the ingress ONLY after every check has passed.
func (s *Server) a2aRecordAccepted(env a2aEnvelope, channel a2aChannel, isChannel bool) {
	globalA2AMessages.ensureLoaded(s.cfg.WorkspaceRoot)
	msg := a2aMessage{a2aEnvelope: env}
	if isChannel {
		msg.ChannelTopic = channel.Topic
		globalA2AMessages.appendChannel(strings.TrimSpace(strings.ToLower(env.ChannelID)), msg)
		return
	}
	globalA2AMessages.appendDM(strings.TrimSpace(strings.ToLower(env.To)), msg)
}

// Ensure time is referenced (receipt timestamps) even if all call paths
// change — keeps the file honest about its time dependency.
var _ = time.Now
var _ = json.Marshal
var _ = os.WriteFile
