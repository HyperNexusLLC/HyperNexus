package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/buslog"
)

// Web Connector + Federation surfaces (docs/SESSION_CONNECTOR_DESIGN.md).
//
// Connector: browser extensions register web-client sessions (muse.ai,
// ChatGPT, ...) onto the existing session bus as first-class sessions.
// Any bus participant can send them requests with the normal bus send;
// the extension polls here, executes in the real web UI, and reports the
// result back as a bus reply. No CDP or browser control is involved.
//
// Federation: kernels on other machines exchange bus messages through
// HMAC-signed envelopes authenticated by enclave capability tokens
// (scope "federation"). Received messages are mirrored into the local
// bus, so every local client reads them through the existing inbox.

type connectorMeta struct {
	ConnectorID string `json:"connectorId"`
	Platform    string `json:"platform"`
	Label       string `json:"label,omitempty"`
	Thread      string `json:"thread,omitempty"`
	LastSeen    int64  `json:"lastSeen"`
}

func (s *Server) connectorRegister(w http.ResponseWriter, r *http.Request, heartbeat bool) {
	var body struct {
		ConnectorID string `json:"connectorId"`
		Platform    string `json:"platform"`
		Label       string `json:"label"`
		Thread      string `json:"thread"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid JSON body"})
		return
	}
	id := strings.TrimSpace(body.ConnectorID)
	platform := strings.TrimSpace(body.Platform)
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "connectorId is required"})
		return
	}
	if platform == "" {
		platform = "web"
	}
	thread := strings.TrimSpace(body.Thread)
	if thread == "" {
		thread = id
	}
	now := time.Now().UnixMilli()
	reg := sessionBusRegistration{
		ID: id, Harness: "web:" + platform, Model: strings.TrimSpace(body.Label),
		Thread: thread, Transport: "web-connector", TS: now,
	}
	if err := busPut(r.Context(), "bus:reg:"+id, reg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	meta := connectorMeta{ConnectorID: id, Platform: platform, Label: body.Label, Thread: thread, LastSeen: now}
	if err := busPut(r.Context(), "conn:meta:"+id, meta); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "registered": id, "heartbeat": heartbeat, "transport": "web-connector"})
}

func (s *Server) handleConnectorRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	s.connectorRegister(w, r, false)
}

func (s *Server) handleConnectorHeartbeat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	s.connectorRegister(w, r, true)
}

func (s *Server) handleConnectorPoll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("connectorId"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "connectorId query parameter is required"})
		return
	}
	pending, err := s.computePendingBusMessages(r.Context(), id, 0, true)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	// Connectors execute only requests directed at them. Broadcasts
	// (to "*") stay readable through the normal bus inbox but must never
	// be typed into a web chat as if they were requests.
	directed := pending[:0]
	for _, msg := range pending {
		if msg.To == id {
			directed = append(directed, msg)
		}
	}
	pending = directed
	// Mark delivered so a crashed tab does not replay requests forever;
	// the extension reports a result (or failure) for each one.
	for _, msg := range pending {
		rec := sessionBusAck{ID: id, Msg: msg.Msg, TS: time.Now().UnixMilli()}
		_ = busPut(r.Context(), "bus:ack:"+id+":"+msg.Msg, rec)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "connectorId": id, "requests": pending, "via": "scratch"})
}

// handleConnectorStream pushes directed requests to a connector over
// server-sent events as they arrive, replacing 30s polling as the
// primary path (poll remains the fallback). Delivery semantics match
// poll: events are acked as they are emitted.
func (s *Server) handleConnectorStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("connectorId"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "connectorId query parameter is required"})
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "streaming unsupported"})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprintf(w, "event: ready\ndata: {\"connectorId\":%q}\n\n", id)
	flusher.Flush()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": heartbeat\n\n")
			flusher.Flush()
		case <-ticker.C:
			pending, err := s.computePendingBusMessages(r.Context(), id, 0, true)
			if err != nil {
				continue
			}
			for _, msg := range pending {
				if msg.To != id {
					continue // directed only, same rule as poll
				}
				payload, _ := json.Marshal(msg)
				if _, err := fmt.Fprintf(w, "event: request\ndata: %s\n\n", payload); err != nil {
					return
				}
				rec := sessionBusAck{ID: id, Msg: msg.Msg, TS: time.Now().UnixMilli()}
				_ = busPut(r.Context(), "bus:ack:"+id+":"+msg.Msg, rec)
			}
			flusher.Flush()
		}
	}
}

func (s *Server) handleConnectorReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	var body struct {
		ConnectorID string `json:"connectorId"`
		RequestID   string `json:"requestId"`
		Status      string `json:"status"`
		Text        string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid JSON body"})
		return
	}
	from := strings.TrimSpace(body.ConnectorID)
	requestID := strings.TrimSpace(body.RequestID)
	if from == "" || requestID == "" || strings.TrimSpace(body.Text) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "connectorId, requestId, and text are required"})
		return
	}
	status := strings.ToUpper(strings.TrimSpace(body.Status))
	if status != "DONE" && status != "BLOCKED" && status != "INFO" {
		status = "DONE"
	}
	// Resolve the original requester so the reply lands in their inbox.
	to := "*"
	if entries, err := busPrefix(r.Context(), "bus:msg:"+requestID); err == nil {
		for _, raw := range entries {
			var orig sessionBusMessage
			if json.Unmarshal([]byte(raw), &orig) == nil && strings.TrimSpace(orig.From) != "" {
				to = strings.TrimSpace(orig.From)
				break
			}
		}
	}
	outID := newBusToken("bo")
	rec := sessionBusReply{Out: outID, From: from, To: to, InReplyTo: requestID, Status: status, Text: body.Text, TS: time.Now().UnixMilli()}
	if err := busPut(r.Context(), "bus:out:"+outID, rec); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "out": outID, "to": to, "inReplyTo": requestID, "status": status})
}

type connectorHistoryMessage struct {
	Role string `json:"role"`
	Text string `json:"text"`
	TS   int64  `json:"ts,omitempty"`
}

type connectorHistoryRecord struct {
	ConnectorID string `json:"connectorId"`
	Role        string `json:"role"`
	Text        string `json:"text"`
	TS          int64  `json:"ts"`
	Hash        string `json:"hash"`
}

func historyHash(connectorID string, m connectorHistoryMessage) string {
	sum := sha256.Sum256([]byte(connectorID + "|" + m.Role + "|" + m.Text))
	return hex.EncodeToString(sum[:])
}

func (s *Server) handleConnectorHistory(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		id := strings.TrimSpace(r.URL.Query().Get("connectorId"))
		if id == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "connectorId query parameter is required"})
			return
		}
		entries, err := busPrefix(r.Context(), "conn:hist:"+id+":")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		records := decodeBusSlice[connectorHistoryRecord](entries)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "connectorId": id, "messages": records, "count": len(records)})
	case http.MethodPost:
		var body struct {
			ConnectorID string                    `json:"connectorId"`
			Messages    []connectorHistoryMessage `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid JSON body"})
			return
		}
		id := strings.TrimSpace(body.ConnectorID)
		if id == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "connectorId is required"})
			return
		}
		existing, _ := busPrefix(r.Context(), "conn:hist:"+id+":")
		added := 0
		for _, m := range body.Messages {
			if strings.TrimSpace(m.Text) == "" {
				continue
			}
			hash := historyHash(id, m)
			key := "conn:hist:" + id + ":" + hash
			if _, seen := existing[key]; seen {
				continue
			}
			ts := m.TS
			if ts == 0 {
				ts = time.Now().UnixMilli()
			}
			rec := connectorHistoryRecord{ConnectorID: id, Role: m.Role, Text: m.Text, TS: ts, Hash: hash}
			if err := busPut(r.Context(), key, rec); err == nil {
				added++
				existing[key] = "1"
			}
		}
		if added > 0 {
			// Make web history discoverable through memory search, not
			// just the connector REST read. Timestamp-free content so
			// repeated snapshots coalesce instead of flooding memory.
			_, _ = s.localRecordObservationMemory(map[string]any{
				"content":  fmt.Sprintf("Web session %s history snapshot updated", id),
				"type":     "observation",
				"toolName": "web-connector",
				"title":    fmt.Sprintf("Web session history: %s", id),
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "connectorId": id, "added": added, "received": len(body.Messages)})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
	}
}

func (s *Server) handleConnectorSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	entries, err := busPrefix(r.Context(), "conn:meta:")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	metas := decodeBusSlice[connectorMeta](entries)
	now := time.Now().UnixMilli()
	out := make([]map[string]any, 0, len(metas))
	for _, m := range metas {
		out = append(out, map[string]any{
			"connectorId": m.ConnectorID, "platform": m.Platform, "label": m.Label,
			"thread": m.Thread, "lastSeen": m.LastSeen, "online": now-m.LastSeen < 90_000,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sessions": out, "count": len(out)})
}

// --- Federation ---

type federationPeer struct {
	Name      string `json:"name"`
	BaseURL   string `json:"baseUrl"`
	SecretRef string `json:"secretRef"`
	Deleted   bool   `json:"deleted,omitempty"`
	UpdatedAt int64  `json:"updatedAt"`
}

type federationEnvelope struct {
	ID     string `json:"id"`
	From   string `json:"from"`
	To     string `json:"to"`
	Text   string `json:"text"`
	Kind   string `json:"kind,omitempty"`
	TS     int64  `json:"ts"`
	Nonce  string `json:"nonce"`
	Sig    string `json:"sig"`
	SigAlg string `json:"sigAlg,omitempty"`
}

func federationCanonical(env federationEnvelope) []byte {
	return []byte(strings.Join([]string{env.ID, env.From, env.To, fmt.Sprint(env.TS), env.Nonce, env.Text}, "|"))
}

func federationSign(token string, env federationEnvelope) string {
	mac := hmac.New(sha256.New, []byte(token))
	_, _ = mac.Write(federationCanonical(env))
	return hex.EncodeToString(mac.Sum(nil))
}

// federationIdentity returns this kernel's Ed25519 signing identity.
// The private seed lives only inside the enclave vault (tenant
// "federation", secret "identity:ed25519-seed"); the public key is
// safe to publish to peers. Generated once, on first use.
func (s *Server) federationIdentity() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	if s.enclaveVault == nil {
		return nil, nil, fmt.Errorf("enclave unavailable")
	}
	if _, err := s.enclaveVault.CreateTenant("federation", "Federation peers", "core"); err != nil {
		return nil, nil, err
	}
	encoded, err := s.enclaveVault.GetSecret("federation", "identity:ed25519-seed")
	if err == nil {
		seed, decErr := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
		if decErr == nil && len(seed) == ed25519.SeedSize {
			priv := ed25519.NewKeyFromSeed(seed)
			return priv.Public().(ed25519.PublicKey), priv, nil
		}
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	if _, err := s.enclaveVault.PutSecret("federation", "identity:ed25519-seed", base64.StdEncoding.EncodeToString(priv.Seed())); err != nil {
		return nil, nil, err
	}
	return pub, priv, nil
}

func (s *Server) federationPeerToken(peer federationPeer) (string, error) {
	if s.enclaveVault == nil {
		return "", fmt.Errorf("enclave unavailable")
	}
	return s.enclaveVault.GetSecret("federation", peer.SecretRef)
}

func (s *Server) handleFederationPeers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		entries, err := busPrefix(r.Context(), "fed:peer:")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		peers := make([]federationPeer, 0)
		for _, p := range decodeBusSlice[federationPeer](entries) {
			if !p.Deleted {
				peers = append(peers, p)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "peers": peers, "count": len(peers)})
	case http.MethodPost:
		var body struct {
			Name      string `json:"name"`
			BaseURL   string `json:"baseUrl"`
			Token     string `json:"token"`
			PublicKey string `json:"publicKey"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid JSON body"})
			return
		}
		name := strings.TrimSpace(body.Name)
		baseURL := strings.TrimRight(strings.TrimSpace(body.BaseURL), "/")
		if name == "" || baseURL == "" || strings.TrimSpace(body.Token) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "name, baseUrl, and token are required"})
			return
		}
		if s.enclaveVault == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "enclave unavailable"})
			return
		}
		// The shared token lives only inside the enclave vault; the peer
		// record keeps a reference name, never the token itself.
		if _, err := s.enclaveVault.CreateTenant("federation", "Federation peers", "core"); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if _, err := s.enclaveVault.PutSecret("federation", "peer:"+name, body.Token); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		peer := federationPeer{Name: name, BaseURL: baseURL, SecretRef: "peer:" + name, UpdatedAt: time.Now().UnixMilli()}
		if err := busPut(r.Context(), "fed:peer:"+name, peer); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		// Optional Ed25519 upgrade: registering the peer's public key
		// (keyed by the tenant id its capability tokens carry) makes
		// this kernel require identity signatures from that peer.
		if strings.TrimSpace(body.PublicKey) != "" {
			if _, decErr := base64.StdEncoding.DecodeString(strings.TrimSpace(body.PublicKey)); decErr != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "publicKey must be base64"})
				return
			}
			_ = busPut(r.Context(), "fed:peerpub:"+name, map[string]any{"publicKey": strings.TrimSpace(body.PublicKey), "updatedAt": time.Now().UnixMilli()})
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "peer": peer})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
	}
}

func (s *Server) handleFederationPeerDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid JSON body"})
		return
	}
	name := strings.TrimSpace(body.Name)
	peer := federationPeer{Name: name, Deleted: true, UpdatedAt: time.Now().UnixMilli()}
	if err := busPut(r.Context(), "fed:peer:"+name, peer); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if s.enclaveVault != nil {
		_ = s.enclaveVault.DeleteSecret("federation", "peer:"+name)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": name})
}

func (s *Server) findFederationPeer(ctx context.Context, name string) (federationPeer, error) {
	entries, err := busPrefix(ctx, "fed:peer:"+name)
	if err != nil {
		return federationPeer{}, err
	}
	for _, raw := range entries {
		var peer federationPeer
		if json.Unmarshal([]byte(raw), &peer) == nil && !peer.Deleted && peer.Name == name {
			return peer, nil
		}
	}
	return federationPeer{}, fmt.Errorf("federation peer not found: %s", name)
}

func (s *Server) handleFederationSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	var body struct {
		Peer string `json:"peer"`
		From string `json:"from"`
		To   string `json:"to"`
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid JSON body"})
		return
	}
	receipt, envID, err := s.deliverFederated(r.Context(), strings.TrimSpace(body.Peer), strings.TrimSpace(body.From), strings.TrimSpace(body.To), body.Text)
	if err != nil {
		status := http.StatusBadGateway
		if strings.Contains(err.Error(), "not found") {
			status = http.StatusNotFound
		} else if strings.Contains(err.Error(), "required") {
			status = http.StatusBadRequest
		} else if strings.Contains(err.Error(), "unavailable") {
			status = http.StatusServiceUnavailable
		}
		writeJSON(w, status, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": envID, "peer": strings.TrimSpace(body.Peer), "receipt": receipt})
}

// deliverFederated signs and posts one envelope to a named peer and
// returns the peer's receipt. Shared by /api/federation/send and the
// bus-send auto-relay for `session@peer` addresses.
func (s *Server) deliverFederated(ctx context.Context, peerName string, from string, to string, text string) (map[string]any, string, error) {
	return s.deliverFederatedKind(ctx, peerName, from, to, text, "")
}

func (s *Server) deliverFederatedKind(ctx context.Context, peerName string, from string, to string, text string, kind string) (map[string]any, string, error) {
	if from == "" || to == "" || strings.TrimSpace(text) == "" {
		return nil, "", fmt.Errorf("from, to, and text are required")
	}
	peer, err := s.findFederationPeer(ctx, peerName)
	if err != nil {
		return nil, "", err
	}
	token, err := s.federationPeerToken(peer)
	if err != nil {
		return nil, "", fmt.Errorf("peer token unavailable: %w", err)
	}
	env := federationEnvelope{
		ID: newBusToken("fed"), From: from, To: to,
		Text: text, Kind: kind, TS: time.Now().UnixMilli(), Nonce: newBusToken("n"),
	}
	// Prefer Ed25519 identity signatures; fall back to the shared-token
	// HMAC when no identity is available. Receivers that registered our
	// public key require the Ed25519 form (see handleFederationReceive).
	if _, priv, idErr := s.federationIdentity(); idErr == nil {
		env.SigAlg = "ed25519"
		env.Sig = base64.StdEncoding.EncodeToString(ed25519.Sign(priv, federationCanonical(env)))
	} else {
		env.SigAlg = "hmac-sha256"
		env.Sig = federationSign(token, env)
	}
	raw, _ := json.Marshal(env)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, peer.BaseURL+"/api/federation/receive", strings.NewReader(string(raw)))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("peer unreachable: %w", err)
	}
	defer resp.Body.Close()
	var peerResp map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&peerResp)
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("peer rejected delivery (%d)", resp.StatusCode)
	}
	if s.enclaveVault != nil {
		s.enclaveVault.Audit(env.From, "federation.send", peer.Name, env.ID+" -> "+env.To)
	}
	return peerResp, env.ID, nil
}

func (s *Server) handleFederationReceive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	if s.enclaveVault == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "enclave unavailable"})
		return
	}
	bearer := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if bearer == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "missing bearer capability"})
		return
	}
	var env federationEnvelope
	if err := json.NewDecoder(r.Body).Decode(&env); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid JSON body"})
		return
	}
	capability, err := s.enclaveVault.ValidateCapability(bearer, "federation", r.RemoteAddr)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	// Signature policy: when a public key is registered for this peer
	// tenant (fed:peerpub:<tenant>), Ed25519 is required and the shared
	// token alone is not enough. Without a registered key, the HMAC
	// shared-token signature remains valid (rollout-compatible).
	sigOK := false
	if pubEntries, pubErr := busPrefix(r.Context(), "fed:peerpub:"+capability.TenantID); pubErr == nil && len(pubEntries) > 0 {
		var registered string
		for _, raw := range pubEntries {
			var rec map[string]any
			if json.Unmarshal([]byte(raw), &rec) == nil {
				if pk, ok := rec["publicKey"].(string); ok {
					registered = pk
				}
			}
		}
		if pub, decErr := base64.StdEncoding.DecodeString(registered); decErr == nil && len(pub) == ed25519.PublicKeySize && env.SigAlg == "ed25519" {
			if sigBytes, sigErr := base64.StdEncoding.DecodeString(env.Sig); sigErr == nil {
				sigOK = ed25519.Verify(ed25519.PublicKey(pub), federationCanonical(env), sigBytes)
			}
		}
	} else {
		sigOK = hmac.Equal([]byte(federationSign(bearer, env)), []byte(env.Sig))
	}
	if !sigOK {
		s.enclaveVault.Audit(r.RemoteAddr, "federation.bad-signature", capability.TenantID, env.ID)
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "bad envelope signature"})
		return
	}
	if delta := time.Since(time.UnixMilli(env.TS)); delta > 5*time.Minute || delta < -5*time.Minute {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "envelope timestamp outside acceptance window"})
		return
	}
	seenKey := "fed:seen:" + env.ID
	if seen, _ := busPrefix(r.Context(), seenKey); len(seen) > 0 {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "duplicate": true, "id": env.ID})
		return
	}
	_ = busPut(r.Context(), seenKey, map[string]any{"ts": time.Now().UnixMilli()})
	localFrom := env.From + "@" + capability.TenantID
	msgID := newBusToken("bm")
	rec := sessionBusMessage{Msg: msgID, From: localFrom, To: env.To, Harness: "federation", Text: env.Text, TS: time.Now().UnixMilli()}
	if err := busPut(r.Context(), "bus:msg:"+msgID, rec); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	// Hub H4: mirror into the append-only bus log so hub-native inboxes
	// (/api/bus/inbox) receive cross-machine mail too, under the same id.
	mirrorKind := env.Kind
	if mirrorKind == "" {
		mirrorKind = "federation"
	}
	s.busLogAppend(buslog.AppendRequest{ID: msgID, From: localFrom, To: env.To, Kind: mirrorKind, Text: env.Text})
	s.enclaveVault.Audit(localFrom, "federation.receive", capability.TenantID, env.ID+" -> "+env.To)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": env.ID, "deliveredAs": msgID, "to": env.To})
}

// handleFederationIdentity publishes this kernel's Ed25519 public key
// so an operator can register it on a peer (upgrading that link from
// shared-token HMAC to identity signatures).
func (s *Server) handleFederationIdentity(w http.ResponseWriter, r *http.Request) {
	pub, _, err := s.federationIdentity()
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "algorithm": "ed25519",
		"publicKey": base64.StdEncoding.EncodeToString(pub),
	})
}

func (s *Server) handleFederationStatus(w http.ResponseWriter, r *http.Request) {
	entries, _ := busPrefix(r.Context(), "fed:peer:")
	seen, _ := busPrefix(r.Context(), "fed:seen:")
	peers := 0
	for _, p := range decodeBusSlice[federationPeer](entries) {
		if !p.Deleted {
			peers++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "peers": peers, "envelopesSeen": len(seen)})
}
