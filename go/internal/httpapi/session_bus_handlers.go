package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/buslog"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/registry"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/tools"
)

// Native indexed cross-session coordination bus (/api/sessions/bus/*).
// Stores records under bus:reg:<id>, bus:msg:<msgId>, and bus:out:<outId> in
// core_memory_scratchpad (queried via B-tree range scan GetScratchpadPrefix),
// keeping 100% storage compatibility with GET /api/memory/scratchpad/get,
// addons/shared/session-bus.mjs, and addons/codex-gui/swarm.mjs while running
// server-side inbox/thread/session filtering in <2ms.

var (
	fallbackSessionBusMu  sync.RWMutex
	fallbackSessionBusMap = map[string]string{}
)

type sessionBusRegistration struct {
	ID        string `json:"id"`
	Harness   string `json:"harness"`
	Addon     string `json:"addon,omitempty"`
	Model     string `json:"model,omitempty"`
	Role      string `json:"role,omitempty"`
	Thread    string `json:"thread"`
	Transport string `json:"transport"`
	TS        int64  `json:"ts"`
}

type sessionBusMessage struct {
	Kind    string `json:"kind,omitempty"`
	Msg     string `json:"msg"`
	From    string `json:"from"`
	To      string `json:"to"`
	Harness string `json:"harness,omitempty"`
	Model   string `json:"model,omitempty"`
	Text    string `json:"text"`
	TS      int64  `json:"ts"`
}

type sessionBusReply struct {
	Kind      string `json:"kind,omitempty"`
	Out       string `json:"out"`
	From      string `json:"from"`
	To        string `json:"to"`
	InReplyTo string `json:"inReplyTo"`
	Status    string `json:"status"`
	Text      string `json:"text"`
	TS        int64  `json:"ts"`
}

type sessionBusAck struct {
	ID  string `json:"id"`
	Msg string `json:"msg"`
	TS  int64  `json:"ts"`
}

func parseBusSinceParam(raw string) int64 {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
		if n < 100_000_000_000 {
			return n * 1000
		}
		return n
	}
	if strings.HasSuffix(strings.ToLower(s), "d") {
		if days, err := strconv.ParseFloat(strings.TrimSpace(s[:len(s)-1]), 64); err == nil && days > 0 {
			dur := time.Duration(days * float64(24*time.Hour))
			return time.Now().Add(-dur).UnixMilli()
		}
	}
	if dur, err := time.ParseDuration(s); err == nil && dur > 0 {
		return time.Now().Add(-dur).UnixMilli()
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UnixMilli()
	}
	return 0
}

func parseBusLimitParam(raw string) int {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func parseBusBoolParam(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func newBusToken(prefix string) string {
	var b [3]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s-%s-%s", prefix, strconv.FormatInt(time.Now().UnixMilli(), 36), hex.EncodeToString(b[:]))
}

func busPut(ctx context.Context, key string, val any) error {
	raw, err := json.Marshal(val)
	if err != nil {
		return err
	}
	if tools.GlobalVectorStore != nil {
		return tools.GlobalVectorStore.SetScratchpadValue(ctx, key, string(raw))
	}
	fallbackSessionBusMu.Lock()
	fallbackSessionBusMap[key] = string(raw)
	fallbackSessionBusMu.Unlock()
	return nil
}

func busPrefix(ctx context.Context, prefix string) (map[string]string, error) {
	if tools.GlobalVectorStore != nil {
		return tools.GlobalVectorStore.GetScratchpadPrefix(ctx, prefix)
	}
	fallbackSessionBusMu.RLock()
	defer fallbackSessionBusMu.RUnlock()
	out := map[string]string{}
	for k, v := range fallbackSessionBusMap {
		if strings.HasPrefix(k, prefix) {
			out[k] = v
		}
	}
	return out, nil
}

func decodeBusSlice[T any](entries map[string]string) []T {
	out := make([]T, 0, len(entries))
	for _, raw := range entries {
		var item T
		if json.Unmarshal([]byte(raw), &item) == nil {
			out = append(out, item)
		}
	}
	return out
}


// Hub H3: legacy-bus -> registry bridge. Sessions that register (or are
// merely active) on the legacy session bus become first-class H1 registry
// actors with the SAME id, so they are discoverable and addressable via
// /api/bus/*. Bridged actors get a 600s TTL refreshed by any bus activity;
// the bridge never fails a legacy request.
func (s *Server) bridgeRegisterToRegistry(id, harness, model, thread string) {
	if s.registry == nil || id == "" {
		return
	}
	name := thread
	if name == "" {
		name = id
	}
	if _, err := s.registry.Register(registry.RegisterRequest{
		ID: id, Kind: "session", Name: name, NodeID: s.mesh.LocalNodeID(),
		Owner: harness, Capabilities: []string{"bus"}, Build: model, TTLSec: 600,
	}); err != nil {
		log.Printf("[Bus] registry bridge register failed for %s: %v", id, err)
	}
}

func (s *Server) bridgeTouchRegistry(ctx context.Context, id string) {
	if s.registry == nil || id == "" {
		return
	}
	if _, err := s.registry.Heartbeat(id); err == nil {
		return
	}
	// Not registered yet (a pre-H3 session): self-heal from its bus:reg:
	// record if one exists.
	entries, err := busPrefix(ctx, "bus:reg:"+id)
	if err != nil {
		return
	}
	for _, raw := range entries {
		var reg sessionBusRegistration
		if json.Unmarshal([]byte(raw), &reg) == nil && reg.ID == id {
			s.bridgeRegisterToRegistry(reg.ID, reg.Harness, reg.Model, reg.Thread)
			return
		}
	}
}

func (s *Server) handleSessionBusRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	var body struct {
		ID        string `json:"id"`
		Session   string `json:"session"`
		Harness   string `json:"harness"`
		Addon     string `json:"addon"`
		Model     string `json:"model"`
		Role      string `json:"role"`
		Thread    string `json:"thread"`
		Transport string `json:"transport"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid JSON body"})
		return
	}
	id := strings.TrimSpace(body.ID)
	if id == "" {
		id = strings.TrimSpace(body.Session)
	}
	harness := strings.TrimSpace(body.Harness)
	if id == "" || harness == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "id and harness are required"})
		return
	}
	thread := strings.TrimSpace(body.Thread)
	if thread == "" {
		thread = id
	}
	transport := strings.TrimSpace(body.Transport)
	if transport == "" {
		transport = "bus"
	}
	rec := sessionBusRegistration{
		ID:        id,
		Harness:   harness,
		Addon:     strings.TrimSpace(body.Addon),
		Model:     strings.TrimSpace(body.Model),
		Role:      strings.TrimSpace(body.Role),
		Thread:    thread,
		Transport: transport,
		TS:        time.Now().UnixMilli(),
	}
	if err := busPut(r.Context(), "bus:reg:"+id, rec); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	s.bridgeRegisterToRegistry(id, harness, rec.Model, thread)
	resp := map[string]any{
		"ok":         true,
		"registered": id,
		"harness":    harness,
		"thread":     thread,
		"transport":  transport,
		"via":        "scratch",
	}
	if rec.Addon != "" {
		resp["addon"] = rec.Addon
	}
	if rec.Model != "" {
		resp["model"] = rec.Model
	}
	if rec.Role != "" {
		resp["role"] = rec.Role
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSessionBusSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	entries, err := busPrefix(r.Context(), "bus:reg:")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sessions := decodeBusSlice[sessionBusRegistration](entries)
	if hFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("harness"))); hFilter != "" && hFilter != "*" {
		filtered := make([]sessionBusRegistration, 0, len(sessions))
		for _, item := range sessions {
			if strings.ToLower(item.Harness) == hFilter || strings.ToLower(item.Addon) == hFilter {
				filtered = append(filtered, item)
			}
		}
		sessions = filtered
	}
	sort.Slice(sessions, func(i, j int) bool {
		if sessions[i].TS == sessions[j].TS {
			return sessions[i].ID < sessions[j].ID
		}
		return sessions[i].TS > sessions[j].TS
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"count":    len(sessions),
		"sessions": sessions,
		"via":      "scratch",
	})
}

func (s *Server) handleSessionBusSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	var body struct {
		Msg     string `json:"msg"`
		From    string `json:"from"`
		To      string `json:"to"`
		Harness string `json:"harness"`
		Model   string `json:"model"`
		Text    string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid JSON body"})
		return
	}
	from := strings.TrimSpace(body.From)
	to := strings.TrimSpace(body.To)
	text := body.Text
	if from == "" || to == "" || strings.TrimSpace(text) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "from, to, and text are required"})
		return
	}
	// Federation auto-relay: `session@peer` addresses a session on a
	// peer kernel. When the suffix names a registered federation peer,
	// deliver there instead of storing locally; unknown suffixes keep
	// the local behavior (local ids may contain "@").
	if at := strings.LastIndex(to, "@"); at > 0 && at < len(to)-1 {
		remoteSession, peerName := to[:at], to[at+1:]
		if _, peerErr := s.findFederationPeer(r.Context(), peerName); peerErr == nil {
			receipt, envID, relayErr := s.deliverFederated(r.Context(), peerName, from, remoteSession, text)
			if relayErr != nil {
				writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": "federation relay failed: " + relayErr.Error(), "peer": peerName})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"ok": true, "msg": envID, "from": from, "to": to,
				"relayed": peerName, "receipt": receipt, "via": "federation",
			})
			return
		}
	}
	msgID := strings.TrimSpace(body.Msg)
	if msgID == "" {
		msgID = newBusToken("bm")
	}
	rec := sessionBusMessage{
		Msg:     msgID,
		From:    from,
		To:      to,
		Harness: strings.TrimSpace(body.Harness),
		Model:   strings.TrimSpace(body.Model),
		Text:    text,
		TS:      time.Now().UnixMilli(),
	}
	if err := busPut(r.Context(), "bus:msg:"+msgID, rec); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	// Hub H2: mirror into the append-only bus log (same entry id).
	s.busLogAppend(buslog.AppendRequest{ID: msgID, From: from, To: to, Text: text})
	// Hub H3: bus activity keeps the sender's registry record alive.
	s.bridgeTouchRegistry(r.Context(), from)
	resp := map[string]any{
		"ok":   true,
		"msg":  msgID,
		"from": from,
		"to":   to,
		"via":  "scratch",
	}
	if rec.Harness != "" {
		resp["harness"] = rec.Harness
	}
	if rec.Model != "" {
		resp["model"] = rec.Model
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) computePendingBusMessages(ctx context.Context, id string, sinceTS int64, excludeSelf bool) ([]sessionBusMessage, error) {
	msgEntries, err := busPrefix(ctx, "bus:msg:")
	if err != nil {
		return nil, err
	}
	outEntries, err := busPrefix(ctx, "bus:out:")
	if err != nil {
		return nil, err
	}
	ackEntries, err := busPrefix(ctx, "bus:ack:"+id+":")
	if err != nil {
		return nil, err
	}
	outs := decodeBusSlice[sessionBusReply](outEntries)
	repliedAny := make(map[string]bool, len(outs))
	repliedByMe := make(map[string]bool)
	for _, o := range outs {
		if o.InReplyTo != "" {
			repliedAny[o.InReplyTo] = true
			if o.From == id {
				repliedByMe[o.InReplyTo] = true
			}
		}
	}
	acks := decodeBusSlice[sessionBusAck](ackEntries)
	ackedByMe := make(map[string]bool, len(acks))
	for _, a := range acks {
		if a.Msg != "" {
			ackedByMe[a.Msg] = true
		}
	}
	msgs := decodeBusSlice[sessionBusMessage](msgEntries)
	pending := make([]sessionBusMessage, 0)
	for _, m := range msgs {
		if m.To != id && m.To != "*" {
			continue
		}
		if excludeSelf && m.From == id {
			continue
		}
		if sinceTS > 0 && m.TS < sinceTS {
			continue
		}
		if ackedByMe[m.Msg] {
			continue
		}
		if m.To == "*" {
			if repliedByMe[m.Msg] {
				continue
			}
		} else if repliedAny[m.Msg] {
			continue
		}
		pending = append(pending, m)
	}
	sort.Slice(pending, func(i, j int) bool {
		return pending[i].TS < pending[j].TS
	})
	return pending, nil
}

func (s *Server) handleSessionBusInbox(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	q := r.URL.Query()
	id := strings.TrimSpace(q.Get("id"))
	if id == "" {
		id = strings.TrimSpace(q.Get("to"))
	}
	if id == "" {
		id = strings.TrimSpace(q.Get("session"))
	}
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "id query parameter is required"})
		return
	}
	limit := parseBusLimitParam(q.Get("limit"))
	sinceTS := parseBusSinceParam(q.Get("since"))
	excludeSelf := parseBusBoolParam(q.Get("excludeSelf")) || parseBusBoolParam(q.Get("exclude_self"))

	pending, err := s.computePendingBusMessages(r.Context(), id, sinceTS, excludeSelf)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	s.bridgeTouchRegistry(r.Context(), id)
	totalPending := len(pending)
	if limit > 0 && len(pending) > limit {
		pending = pending[len(pending)-limit:]
	}
	resp := map[string]any{
		"ok":       true,
		"id":       id,
		"pending":  len(pending),
		"messages": pending,
		"via":      "scratch",
	}
	if limit > 0 || totalPending != len(pending) {
		resp["totalPending"] = totalPending
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSessionBusAck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	var body struct {
		ID          string   `json:"id"`
		Session     string   `json:"session"`
		Msg         string   `json:"msg"`
		Msgs        []string `json:"msgs"`
		All         bool     `json:"all"`
		Since       string   `json:"since"`
		ExcludeSelf bool     `json:"excludeSelf"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid JSON body"})
		return
	}
	id := strings.TrimSpace(body.ID)
	if id == "" {
		id = strings.TrimSpace(body.Session)
	}
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "id is required"})
		return
	}
	targetSet := map[string]bool{}
	targetList := make([]string, 0, 8)
	addTarget := func(m string) {
		m = strings.TrimSpace(m)
		if m != "" && !targetSet[m] {
			targetSet[m] = true
			targetList = append(targetList, m)
		}
	}
	addTarget(body.Msg)
	for _, m := range body.Msgs {
		addTarget(m)
	}
	if body.All {
		pending, err := s.computePendingBusMessages(r.Context(), id, parseBusSinceParam(body.Since), body.ExcludeSelf)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		for _, m := range pending {
			addTarget(m.Msg)
		}
	} else if len(targetList) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "msg, msgs, or all=true is required"})
		return
	}
	now := time.Now().UnixMilli()
	for _, msgID := range targetList {
		rec := sessionBusAck{ID: id, Msg: msgID, TS: now}
		if err := busPut(r.Context(), "bus:ack:"+id+":"+msgID, rec); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"id":    id,
		"acked": len(targetList),
		"msgs":  targetList,
		"via":   "scratch",
	})
}

func (s *Server) handleSessionBusReply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	var body struct {
		Out       string `json:"out"`
		From      string `json:"from"`
		To        string `json:"to"`
		ID        string `json:"id"`
		InReplyTo string `json:"inReplyTo"`
		Status    string `json:"status"`
		Text      string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid JSON body"})
		return
	}
	from := strings.TrimSpace(body.From)
	to := strings.TrimSpace(body.To)
	inReplyTo := strings.TrimSpace(body.InReplyTo)
	if inReplyTo == "" {
		inReplyTo = strings.TrimSpace(body.ID)
	}
	if to == "" && inReplyTo != "" {
		if entries, err := busPrefix(r.Context(), "bus:msg:"+inReplyTo); err == nil {
			for _, raw := range entries {
				var orig sessionBusMessage
				if json.Unmarshal([]byte(raw), &orig) == nil && strings.TrimSpace(orig.From) != "" {
					to = strings.TrimSpace(orig.From)
					break
				}
			}
		}
		if to == "" {
			to = "*"
		}
	}
	status := strings.TrimSpace(body.Status)
	if status == "" {
		status = "INFO"
	}
	if from == "" || to == "" || strings.TrimSpace(body.Text) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "from, to, and text are required"})
		return
	}
	if status != "DONE" && status != "BLOCKED" && status != "INFO" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "status must be DONE|BLOCKED|INFO"})
		return
	}
	outID := strings.TrimSpace(body.Out)
	if outID == "" {
		outID = newBusToken("bo")
	}
	rec := sessionBusReply{
		Out:       outID,
		From:      from,
		To:        to,
		InReplyTo: inReplyTo,
		Status:    status,
		Text:      body.Text,
		TS:        time.Now().UnixMilli(),
	}
	if err := busPut(r.Context(), "bus:out:"+outID, rec); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	// Hub H2 defect fix: a reply used to be ONLY a bus:out: record, which
	// no inbox ever delivered. Mirror it into the append-only log as an
	// ordinary entry addressed to the original sender, and as a bus:msg:
	// record so the legacy inbox delivers it too.
	s.busLogAppend(buslog.AppendRequest{ID: outID, From: from, To: to, Kind: "reply", InReplyTo: inReplyTo, Status: status, Text: body.Text})
	replyMsg := sessionBusMessage{
		Msg:  newBusToken("bm"),
		Kind: "reply",
		From: from,
		To:   to,
		Text: body.Text,
		TS:   time.Now().UnixMilli(),
	}
	if err := busPut(r.Context(), "bus:msg:"+replyMsg.Msg, replyMsg); err != nil {
		log.Printf("[Bus] reply compat delivery write failed: %v", err)
	}
	s.bridgeTouchRegistry(r.Context(), from)
	var inReply any
	if rec.InReplyTo != "" {
		inReply = rec.InReplyTo
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"out":       outID,
		"from":      from,
		"to":        to,
		"inReplyTo": inReply,
		"status":    status,
		"via":       "scratch",
	})
}

func (s *Server) handleSessionBusThread(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	q := r.URL.Query()
	id := strings.TrimSpace(q.Get("id"))
	if id == "" {
		id = strings.TrimSpace(q.Get("to"))
	}
	if id == "" {
		id = strings.TrimSpace(q.Get("session"))
	}
	if id == "" {
		id = "*"
	}
	limit := parseBusLimitParam(q.Get("limit"))
	sinceTS := parseBusSinceParam(q.Get("since"))
	excludeBroadcast := parseBusBoolParam(q.Get("excludeBroadcast")) || parseBusBoolParam(q.Get("exclude_broadcast"))

	msgEntries, err := busPrefix(r.Context(), "bus:msg:")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	outEntries, err := busPrefix(r.Context(), "bus:out:")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	type threadRow struct {
		ts   int64
		item map[string]any
	}
	var rows []threadRow
	for _, m := range decodeBusSlice[sessionBusMessage](msgEntries) {
		// Hub H2: kind="reply" bus:msg: records are delivery copies of a
		// bus:out: reply (so the legacy inbox delivers it); the canonical
		// reply already renders from bus:out: below, so skip the copy here.
		if m.Kind == "reply" {
			continue
		}
		if id != "*" && m.From != id && m.To != id && m.To != "*" {
			continue
		}
		if excludeBroadcast && m.To == "*" && (id == "*" || m.From != id) {
			continue
		}
		if sinceTS > 0 && m.TS < sinceTS {
			continue
		}
		item := map[string]any{
			"kind": "in",
			"msg":  m.Msg,
			"from": m.From,
			"to":   m.To,
			"text": m.Text,
			"ts":   m.TS,
		}
		if m.Harness != "" {
			item["harness"] = m.Harness
		}
		if m.Model != "" {
			item["model"] = m.Model
		}
		rows = append(rows, threadRow{
			ts:   m.TS,
			item: item,
		})
	}
	for _, o := range decodeBusSlice[sessionBusReply](outEntries) {
		if id != "*" && o.From != id && o.To != id {
			continue
		}
		if sinceTS > 0 && o.TS < sinceTS {
			continue
		}
		rows = append(rows, threadRow{
			ts: o.TS,
			item: map[string]any{
				"kind":      "out",
				"out":       o.Out,
				"from":      o.From,
				"to":        o.To,
				"inReplyTo": o.InReplyTo,
				"status":    o.Status,
				"text":      o.Text,
				"ts":        o.TS,
			},
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].ts < rows[j].ts
	})
	totalEntries := len(rows)
	if limit > 0 && len(rows) > limit {
		rows = rows[len(rows)-limit:]
	}
	thread := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		thread = append(thread, r.item)
	}
	resp := map[string]any{
		"ok":      true,
		"id":      id,
		"entries": len(thread),
		"thread":  thread,
		"via":     "scratch",
	}
	if limit > 0 || totalEntries != len(thread) {
		resp["totalEntries"] = totalEntries
	}
	writeJSON(w, http.StatusOK, resp)
}
