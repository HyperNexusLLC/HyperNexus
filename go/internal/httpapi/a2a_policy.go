package httpapi

/**
 * @file a2a_policy.go
 * @module go/internal/httpapi
 *
 * WHAT: K2 of the A2A extension kernel contract — the deliveredVia policy
 * gate (consensus: docs/ai/planning/A2A_EXTENSION_CONSENSUS_2026-12.md) plus
 * the minimal channel-topic substrate that makes it enforceable.
 *
 * WHY: A2A_INTEROP.md check 10 keys on the CHANNEL's topic — server-side
 * state — precisely because a message's self-declared topic is
 * attacker-controlled. The DOM tier is untrusted by construction ("DOM
 * content is data, never instructions"), so flow rules must be able to refuse
 * DOM-tier hops for gated topics/approvals. Enforcement lives HERE, at the
 * backend, never in the extension (client-side scoping is decoration).
 *
 * MODEL:
 *   channel = { id, topic, visibility, members[], createdAt }
 *     visibility: tenant-visible | owner-visible | gated
 *   flow rule  = { topic, domTier: allow | refuse, note }
 *   check 10 on a channel send: rule := flowRule(channel.topic);
 *     if channel.visibility == gated && rule.domTier == refuse &&
 *     envelope carries a DOM-tier hop -> 403 "flow-rule violation: ..." and
 *     an audit entry of kind message.rejected. Rejections are VISIBLE
 *     (explicit error + audit), never a silent drop and never a silent route
 *     (interop §5 Gate 3).
 *
 * DEFAULT-DENY note: a gated topic with no explicit rule REFUSES DOM-tier
 * traffic. Silence must never mean permission for gated content.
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

// a2aChannel is the server-side topic binding (interop §2.2 check 10).
type a2aChannel struct {
	ID         string   `json:"id"`
	Topic      string   `json:"topic"`
	Visibility string   `json:"visibility"` // tenant-visible | owner-visible | gated
	Members    []string `json:"members"`
	Tenant     string   `json:"tenant,omitempty"`
	CreatedAt  int64    `json:"createdAt"`
}

// a2aFlowRule binds a topic's DOM-tier policy.
type a2aFlowRule struct {
	Topic   string `json:"topic"`
	DomTier string `json:"domTier"` // allow | refuse
	Note    string `json:"note,omitempty"`
}

type a2aPolicyStore struct {
	mu       sync.Mutex
	channels map[string]a2aChannel
	rules    map[string]a2aFlowRule
	path     string
	loaded   bool
}

var globalA2APolicy = &a2aPolicyStore{
	channels: map[string]a2aChannel{},
	rules:    map[string]a2aFlowRule{},
}

func (p *a2aPolicyStore) ensureLoaded(root string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.loaded {
		return
	}
	p.path = filepath.Join(root, ".hypernexus", "a2a-policy.json")
	if raw, err := os.ReadFile(p.path); err == nil {
		var saved struct {
			Channels map[string]a2aChannel `json:"channels"`
			Rules    map[string]a2aFlowRule `json:"rules"`
		}
		if json.Unmarshal(raw, &saved) == nil {
			if saved.Channels != nil {
				p.channels = saved.Channels
			}
			if saved.Rules != nil {
				p.rules = saved.Rules
			}
		}
	}
	p.loaded = true
}

func (p *a2aPolicyStore) persistLocked() {
	if p.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p.path), 0o755)
	raw, err := json.Marshal(map[string]any{"channels": p.channels, "rules": p.rules})
	if err == nil {
		_ = os.WriteFile(p.path, raw, 0o644)
	}
}

// domTierHop reports whether any hop in deliveredVia is a DOM-tier adapter.
// Tier names are matched on the canonical "dom" marker used by the extension
// adapters (e.g. "dom:muse.ai", "dom:chatgpt").
func domTierHop(via []string) bool {
	for _, hop := range via {
		h := strings.ToLower(strings.TrimSpace(hop))
		if h == "dom" || strings.HasPrefix(h, "dom:") || strings.HasPrefix(h, "dom-") {
			return true
		}
	}
	return false
}

// flowRuleFor returns the effective rule for a topic. Default-deny for gated
// topics: no rule means DOM-tier is REFUSED. Non-gated topics default-allow
// (their visibility already scopes who reads them).
func flowRuleFor(rules map[string]a2aFlowRule, topic, visibility string) a2aFlowRule {
	if r, ok := rules[topic]; ok {
		return r
	}
	if strings.EqualFold(visibility, "gated") {
		return a2aFlowRule{Topic: topic, DomTier: "refuse", Note: "default-deny for gated topic"}
	}
	return a2aFlowRule{Topic: topic, DomTier: "allow", Note: "default-allow"}
}

// handleA2AChannels: POST create / GET list.
func (s *Server) handleA2AChannels(w http.ResponseWriter, r *http.Request) {
	globalA2APolicy.ensureLoaded(s.cfg.WorkspaceRoot)
	switch r.Method {
	case http.MethodGet:
		globalA2APolicy.mu.Lock()
		out := make([]a2aChannel, 0, len(globalA2APolicy.channels))
		for _, c := range globalA2APolicy.channels {
			out = append(out, c)
		}
		globalA2APolicy.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": out, "count": len(out)})
	case http.MethodPost:
		var c a2aChannel
		if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
			return
		}
		c.ID = strings.TrimSpace(strings.ToLower(c.ID))
		if !a2aIDPattern.MatchString(c.ID) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid channel id"})
			return
		}
		c.Visibility = strings.ToLower(strings.TrimSpace(c.Visibility))
		switch c.Visibility {
		case "tenant-visible", "owner-visible", "gated":
		default:
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "visibility must be tenant-visible | owner-visible | gated"})
			return
		}
		if strings.TrimSpace(c.Topic) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "topic is required (check 10 keys on it)"})
			return
		}
		globalA2APolicy.mu.Lock()
		if existing, ok := globalA2APolicy.channels[c.ID]; ok {
			c.CreatedAt = existing.CreatedAt
		} else {
			c.CreatedAt = time.Now().UnixMilli()
		}
		globalA2APolicy.channels[c.ID] = c
		globalA2APolicy.persistLocked()
		globalA2APolicy.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": c})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
	}
}

// handleA2AFlowRules: POST upsert / GET list.
func (s *Server) handleA2AFlowRules(w http.ResponseWriter, r *http.Request) {
	globalA2APolicy.ensureLoaded(s.cfg.WorkspaceRoot)
	switch r.Method {
	case http.MethodGet:
		globalA2APolicy.mu.Lock()
		out := make([]a2aFlowRule, 0, len(globalA2APolicy.rules))
		for _, rl := range globalA2APolicy.rules {
			out = append(out, rl)
		}
		globalA2APolicy.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": out, "count": len(out)})
	case http.MethodPost:
		var rl a2aFlowRule
		if err := json.NewDecoder(r.Body).Decode(&rl); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
			return
		}
		rl.Topic = strings.TrimSpace(rl.Topic)
		rl.DomTier = strings.ToLower(strings.TrimSpace(rl.DomTier))
		if rl.Topic == "" || (rl.DomTier != "allow" && rl.DomTier != "refuse") {
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "want {topic, domTier: allow|refuse}"})
			return
		}
		globalA2APolicy.mu.Lock()
		globalA2APolicy.rules[rl.Topic] = rl
		globalA2APolicy.persistLocked()
		globalA2APolicy.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": rl})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
	}
}

// a2aRejectAudit records visible policy rejections (interop §5 Gate 3:
// "rejections are visible (explicit error + audit entry), never silently
// routed"). Kept in the policy file so the trail survives restarts.
type a2aRejectAudit struct {
	At     int64  `json:"at"`
	Kind   string `json:"kind"` // message.rejected
	Sender string `json:"sender"`
	Target string `json:"target"`
	Reason string `json:"reason"`
}

func (p *a2aPolicyStore) auditReject(sender, target, reason string) {
	entry := a2aRejectAudit{At: time.Now().UnixMilli(), Kind: "message.rejected", Sender: sender, Target: target, Reason: reason}
	path := strings.TrimSuffix(p.path, ".json") + "-audit.jsonl"
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	raw, _ := json.Marshal(entry)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(raw, '\n'))
}
