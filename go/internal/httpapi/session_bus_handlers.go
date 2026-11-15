package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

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
	Thread    string `json:"thread"`
	Transport string `json:"transport"`
	TS        int64  `json:"ts"`
}

type sessionBusMessage struct {
	Kind string `json:"kind,omitempty"`
	Msg  string `json:"msg"`
	From string `json:"from"`
	To   string `json:"to"`
	Text string `json:"text"`
	TS   int64  `json:"ts"`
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

func (s *Server) handleSessionBusRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	var body struct {
		ID        string `json:"id"`
		Harness   string `json:"harness"`
		Thread    string `json:"thread"`
		Transport string `json:"transport"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid JSON body"})
		return
	}
	id := strings.TrimSpace(body.ID)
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
		Thread:    thread,
		Transport: transport,
		TS:        time.Now().UnixMilli(),
	}
	if err := busPut(r.Context(), "bus:reg:"+id, rec); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"registered": id,
		"harness":    harness,
		"thread":     thread,
		"transport":  transport,
		"via":        "scratch",
	})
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
		Msg  string `json:"msg"`
		From string `json:"from"`
		To   string `json:"to"`
		Text string `json:"text"`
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
	msgID := strings.TrimSpace(body.Msg)
	if msgID == "" {
		msgID = newBusToken("bm")
	}
	rec := sessionBusMessage{
		Msg:  msgID,
		From: from,
		To:   to,
		Text: text,
		TS:   time.Now().UnixMilli(),
	}
	if err := busPut(r.Context(), "bus:msg:"+msgID, rec); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"msg":  msgID,
		"from": from,
		"to":   to,
		"via":  "scratch",
	})
}

func (s *Server) handleSessionBusInbox(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "id query parameter is required"})
		return
	}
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
	outs := decodeBusSlice[sessionBusReply](outEntries)
	replied := make(map[string]bool, len(outs))
	for _, o := range outs {
		if o.InReplyTo != "" {
			replied[o.InReplyTo] = true
		}
	}
	msgs := decodeBusSlice[sessionBusMessage](msgEntries)
	pending := make([]sessionBusMessage, 0)
	for _, m := range msgs {
		if m.To != id && m.To != "*" {
			continue
		}
		if replied[m.Msg] && m.To != "*" {
			continue
		}
		pending = append(pending, m)
	}
	sort.Slice(pending, func(i, j int) bool {
		return pending[i].TS < pending[j].TS
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"id":       id,
		"pending":  len(pending),
		"messages": pending,
		"via":      "scratch",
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
		InReplyTo: strings.TrimSpace(body.InReplyTo),
		Status:    status,
		Text:      body.Text,
		TS:        time.Now().UnixMilli(),
	}
	if err := busPut(r.Context(), "bus:out:"+outID, rec); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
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
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "id query parameter is required"})
		return
	}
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
		if m.From != id && m.To != id && m.To != "*" {
			continue
		}
		rows = append(rows, threadRow{
			ts: m.TS,
			item: map[string]any{
				"kind": "in",
				"msg":  m.Msg,
				"from": m.From,
				"to":   m.To,
				"text": m.Text,
				"ts":   m.TS,
			},
		})
	}
	for _, o := range decodeBusSlice[sessionBusReply](outEntries) {
		if o.From != id && o.To != id {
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
	thread := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		thread = append(thread, r.item)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"id":      id,
		"entries": len(thread),
		"thread":  thread,
		"via":     "scratch",
	})
}
