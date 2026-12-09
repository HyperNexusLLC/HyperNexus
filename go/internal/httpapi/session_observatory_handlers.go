package httpapi

// Session Observatory — observe, peek, and steer every session across all
// connected machines and platforms from one surface.
//
// Unifies three population sources under /api/sessions/observatory:
//   1. local supervised sessions (internal/supervisor — full history logs)
//   2. session bus registrations (cross-harness/cross-platform workers)
//   3. federation + mesh peers (other machines — fanned out concurrently
//      with bounded timeouts and honest unreachable states)
//
// Verbs: list (observe all), history (peek transcripts), state (peek current
// state), message (send — reuses the bus send path incl. `session@peer`
// federation auto-relay), stop (steer — local supervisor stop, remote stop
// request via federation with honest "requested" semantics).

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// registerSessionObservatoryRoutes wires the observatory endpoints. Kept as
// one call site in the route table so the observatory surface stays a unit.
func (s *Server) registerSessionObservatoryRoutes() {
	s.mux.HandleFunc("/api/sessions/observatory", s.handleObservatoryList)
	s.mux.HandleFunc("/api/sessions/observatory/history", s.handleObservatoryHistory)
	s.mux.HandleFunc("/api/sessions/observatory/state", s.handleObservatoryState)
	s.mux.HandleFunc("/api/sessions/observatory/message", s.handleObservatoryMessage)
	s.mux.HandleFunc("/api/sessions/observatory/stop", s.handleObservatoryStop)
}

// observatorySession is the unified session shape across all sources.
type observatorySession struct {
	ID         string `json:"id"`
	Source     string `json:"source"` // local-supervisor | session-bus | peer
	Name       string `json:"name,omitempty"`
	Harness    string `json:"harness,omitempty"`
	Model      string `json:"model,omitempty"`
	Role       string `json:"role,omitempty"`
	CliType    string `json:"cliType,omitempty"`
	Status     string `json:"status,omitempty"`
	PID        int    `json:"pid,omitempty"`
	Machine    string `json:"machine"`
	Platform   string `json:"platform"`
	Thread     string `json:"thread,omitempty"`
	StartedAt  int64  `json:"startedAt,omitempty"`
	LastSeenAt int64  `json:"lastSeenAt,omitempty"`
	LogsCount  int    `json:"logsCount,omitempty"`
	Peer       string `json:"peer,omitempty"` // federation/mesh peer name when Source=peer
}

// observatoryPeerStatus reports one peer machine's observatory reachability.
type observatoryPeerStatus struct {
	Name      string               `json:"name"`
	BaseURL   string               `json:"baseUrl,omitempty"`
	Reachable bool                 `json:"reachable"`
	Error     string               `json:"error,omitempty"`
	Sessions  []observatorySession `json:"sessions,omitempty"`
	CheckedAt int64                `json:"checkedAt"`
}

func machineIdentity() (string, string) {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		host = "unknown-host"
	}
	return host, runtime.GOOS + "/" + runtime.GOARCH
}

// handleObservatoryList merges every session source. ?peers=0 skips the
// peer fan-out (used for recursion when peers echo this endpoint).
func (s *Server) handleObservatoryList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	machine, platform := machineIdentity()
	local := make([]observatorySession, 0)

	// 1. Local supervised sessions — full history available via
	// /observatory/history.
	for _, sess := range s.supervisorManager.ListSessions() {
		status := string(sess.State)
		local = append(local, observatorySession{
			ID:         sess.ID,
			Source:     "local-supervisor",
			Name:       sess.Name,
			CliType:    sess.CliType,
			Status:     status,
			PID:        sess.PID,
			Machine:    machine,
			Platform:   platform,
			StartedAt:  sess.StartedAt,
			LastSeenAt: sess.LastActivityAt,
			LogsCount:  len(sess.Logs),
		})
	}

	// 2. Session bus registrations — workers across harnesses/platforms.
	busSessions := make([]observatorySession, 0)
	busSource := "session-bus"
	if entries, err := busPrefix(r.Context(), "bus:reg:"); err == nil {
		for _, rec := range decodeBusSlice[sessionBusRegistration](entries) {
			busSessions = append(busSessions, observatorySession{
				ID:         rec.ID,
				Source:     busSource,
				Harness:    rec.Harness,
				Model:      rec.Model,
				Role:       rec.Role,
				Status:     "registered",
				Machine:    machine,
				Platform:   platform,
				Thread:     rec.Thread,
				LastSeenAt: rec.TS,
			})
		}
	} else {
		busSource = "session-bus (unavailable: " + err.Error() + ")"
	}
	sort.Slice(busSessions, func(i, j int) bool {
		if busSessions[i].LastSeenAt == busSessions[j].LastSeenAt {
			return busSessions[i].ID < busSessions[j].ID
		}
		return busSessions[i].LastSeenAt > busSessions[j].LastSeenAt
	})

	response := map[string]any{
		"success": true,
		"data": map[string]any{
			"machine":  machine,
			"platform": platform,
			"local":    append(local, busSessions...),
			"sources": map[string]string{
				"supervisor": "internal/supervisor",
				"bus":        busSource,
			},
		},
	}

	// 3. Peer machines — federation peers first, then mesh peers.
	skipPeers := r.URL.Query().Get("peers") == "0"
	peers := make([]observatoryPeerStatus, 0)
	if !skipPeers {
		peers = s.collectPeerSessions(r.Context())
	}
	response["data"].(map[string]any)["peers"] = peers
	writeJSON(w, http.StatusOK, response)
}

// collectPeerSessions fans out to every known peer kernel concurrently,
// asking each for its local observatory (peers=0 prevents recursion).
// Unreachable peers are reported honestly, never dropped.
func (s *Server) collectPeerSessions(ctx context.Context) []observatoryPeerStatus {
	targets := map[string]string{} // name -> base URL

	if entries, err := busPrefix(ctx, "fed:peer:"); err == nil {
		for _, p := range decodeBusSlice[federationPeer](entries) {
			if !p.Deleted && strings.TrimSpace(p.BaseURL) != "" {
				targets[p.Name] = strings.TrimRight(p.BaseURL, "/")
			}
		}
	}
	if s.mesh != nil {
		if meshPeers, err := s.mesh.Peers(ctx); err == nil {
			for i, addr := range meshPeers {
				name := "mesh-" + strconv.Itoa(i)
				if _, exists := targets[name]; !exists {
					targets[name] = strings.TrimRight(addr, "/")
				}
			}
		}
	}

	results := make([]observatoryPeerStatus, 0, len(targets))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for name, base := range targets {
		wg.Add(1)
		go func(name, base string) {
			defer wg.Done()
			status := observatoryPeerStatus{
				Name:      name,
				BaseURL:   base,
				CheckedAt: time.Now().UnixMilli(),
			}
			sessions, err := fetchPeerObservatory(ctx, base)
			if err != nil {
				status.Reachable = false
				status.Error = err.Error()
			} else {
				status.Reachable = true
				status.Sessions = sessions
			}
			mu.Lock()
			results = append(results, status)
			mu.Unlock()
		}(name, base)
	}
	wg.Wait()
	sort.Slice(results, func(i, j int) bool { return results[i].Name < results[j].Name })
	return results
}

// fetchPeerObservatory GETs a peer kernel's observatory list with a bounded
// timeout and unwraps its local sessions, tagged for this machine's view.
func fetchPeerObservatory(ctx context.Context, baseURL string) ([]observatorySession, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, baseURL+"/api/sessions/observatory?peers=0", nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("peer returned status " + strconv.Itoa(resp.StatusCode))
	}
	var payload struct {
		Success bool `json:"success"`
		Data    struct {
			Machine  string               `json:"machine"`
			Platform string               `json:"platform"`
			Local    []observatorySession `json:"local"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	if !payload.Success {
		return nil, errors.New("peer observatory reported failure")
	}
	for i := range payload.Data.Local {
		payload.Data.Local[i].Source = "peer"
		if payload.Data.Local[i].Machine == "" || payload.Data.Local[i].Machine == "unknown-host" {
			payload.Data.Local[i].Machine = payload.Data.Machine
		}
		if payload.Data.Local[i].Platform == "" {
			payload.Data.Local[i].Platform = payload.Data.Platform
		}
	}
	return payload.Data.Local, nil
}

// observatoryResolve splits `id@peer` addressing used across verbs.
func observatoryResolve(id string) (localID string, peerName string) {
	if at := strings.LastIndex(id, "@"); at > 0 && at < len(id)-1 {
		return id[:at], id[at+1:]
	}
	return id, ""
}

// handleObservatoryHistory peeks a session's transcript: supervised logs for
// local sessions, bus messages for bus workers, proxied for peer sessions.
func (s *Server) handleObservatoryHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "missing id query parameter"})
		return
	}
	limit := 100
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	localID, peerName := observatoryResolve(id)

	// Peer session: proxy the peek to the peer kernel (federation addressing
	// uses its registered base URL — same registry the bus relay uses).
	if peerName != "" {
		if peer, err := s.findFederationPeer(r.Context(), peerName); err == nil {
			body, status, perr := proxyObservatoryGet(r.Context(), peer.BaseURL, "/api/sessions/observatory/history?id="+localID+"&limit="+strconv.Itoa(limit))
			if perr != nil {
				writeJSON(w, http.StatusBadGateway, map[string]any{"success": false, "error": "peer peek failed: " + perr.Error(), "peer": peerName})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			w.Write(body)
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": "unknown peer " + peerName})
		return
	}

	// Local supervised session — real transcript.
	if logs, err := s.supervisorManager.GetSessionLogs(localID, limit); err == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"data": map[string]any{
				"id":      localID,
				"source":  "local-supervisor",
				"entries": logs,
				"count":   len(logs),
			},
		})
		return
	}

	// Bus worker — its message history (to/from), most recent first. A
	// session is only "known" here if it is registered on the bus or is
	// evidenced by messages; otherwise this is an honest 404, not an
	// empty 200 for a ghost id.
	if handled := observatoryBusHistory(w, r, localID, limit); handled {
		return
	}

	writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": "no history for session " + localID})
}

// observatoryBusHistory answers a history peek from the bus message store.
// Returns false when the session is unknown there (caller reports 404).
func observatoryBusHistory(w http.ResponseWriter, r *http.Request, localID string, limit int) bool {
	entries, err := busPrefix(r.Context(), "bus:msg:")
	if err != nil {
		return false
	}
	msgs := make([]sessionBusMessage, 0)
	for _, m := range decodeBusSlice[sessionBusMessage](entries) {
		if m.To == localID || m.From == localID {
			msgs = append(msgs, m)
		}
	}
	registered := false
	if regEntries, rerr := busPrefix(r.Context(), "bus:reg:"); rerr == nil {
		for _, rec := range decodeBusSlice[sessionBusRegistration](regEntries) {
			if rec.ID == localID {
				registered = true
				break
			}
		}
	}
	if len(msgs) == 0 && !registered {
		return false
	}
	sort.Slice(msgs, func(i, j int) bool { return msgs[i].TS > msgs[j].TS })
	if len(msgs) > limit {
		msgs = msgs[:limit]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"id":      localID,
			"source":  "session-bus",
			"entries": msgs,
			"count":   len(msgs),
		},
	})
	return true
}

// handleObservatoryState peeks one session's current state: supervised
// session detail + health + attach info, bus registration, or peer proxy.
func (s *Server) handleObservatoryState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "missing id query parameter"})
		return
	}
	localID, peerName := observatoryResolve(id)

	if peerName != "" {
		if peer, err := s.findFederationPeer(r.Context(), peerName); err == nil {
			body, status, perr := proxyObservatoryGet(r.Context(), peer.BaseURL, "/api/sessions/observatory/state?id="+localID)
			if perr != nil {
				writeJSON(w, http.StatusBadGateway, map[string]any{"success": false, "error": "peer peek failed: " + perr.Error(), "peer": peerName})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			w.Write(body)
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": "unknown peer " + peerName})
		return
	}

	if sess, ok := s.supervisorManager.GetSession(localID); ok {
		state := map[string]any{"session": sess}
		if health, err := s.supervisorManager.GetSessionHealth(localID); err == nil {
			state["health"] = health
		}
		if attach, err := s.supervisorManager.GetAttachInfo(localID); err == nil {
			state["attach"] = attach
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"data":    map[string]any{"id": localID, "source": "local-supervisor", "state": state},
		})
		return
	}

	if entries, err := busPrefix(r.Context(), "bus:reg:"); err == nil {
		for _, rec := range decodeBusSlice[sessionBusRegistration](entries) {
			if rec.ID == localID {
				writeJSON(w, http.StatusOK, map[string]any{
					"success": true,
					"data":    map[string]any{"id": localID, "source": "session-bus", "state": rec},
				})
				return
			}
		}
	}

	writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": "unknown session " + localID})
}

// handleObservatoryMessage sends a message to any session. Delegates to the
// bus send path so federation auto-relay (`session@peer`) and local delivery
// behave exactly as the messaging plane already does.
func (s *Server) handleObservatoryMessage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	s.handleSessionBusSend(w, r)
}

// handleObservatoryStop steers a session to stop. Local supervised sessions
// stop directly (force supported). Remote (`id@peer`) and bus-only sessions
// receive a session-control stop request through the federation relay; the
// response says "requested", not "stopped" — delivery is honest about what
// happened.
func (s *Server) handleObservatoryStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	var body struct {
		ID    string `json:"id"`
		Force bool   `json:"force"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
		return
	}
	id := strings.TrimSpace(body.ID)
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "id is required"})
		return
	}
	localID, peerName := observatoryResolve(id)

	if peerName != "" {
		if peer, err := s.findFederationPeer(r.Context(), peerName); err == nil {
			body, status, perr := proxyObservatoryJSON(r.Context(), peer.BaseURL, "/api/sessions/observatory/stop", map[string]any{"id": localID, "force": body.Force})
			if perr != nil {
				writeJSON(w, http.StatusBadGateway, map[string]any{"success": false, "error": "peer stop failed: " + perr.Error(), "peer": peerName})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			w.Write(body)
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": "unknown peer " + peerName})
		return
	}

	if err := s.supervisorManager.StopSessionWithOptions(localID, body.Force); err == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"data":    map[string]any{"id": localID, "status": "stopped", "source": "local-supervisor"},
		})
		return
	} else if strings.Contains(err.Error(), "not found") {
		// Not a supervised process — maybe a bus worker: request stop via
		// the control plane and report honestly that it is a request.
		if entries, e := busPrefix(r.Context(), "bus:reg:"); e == nil {
			for _, rec := range decodeBusSlice[sessionBusRegistration](entries) {
				if rec.ID == localID {
					msgID := newBusToken("bctl")
					_ = busPut(r.Context(), "bus:msg:"+msgID, sessionBusMessage{
						Kind: "session-control",
						Msg:  msgID,
						From: "kernel-observatory",
						To:   localID,
						Text: `{"action":"stop","id":"` + localID + `"}`,
						TS:   time.Now().UnixMilli(),
					})
					writeJSON(w, http.StatusAccepted, map[string]any{
						"success": true,
						"data": map[string]any{
							"id":      localID,
							"status":  "requested",
							"source":  "session-bus",
							"control": msgID,
							"note":    "stop request delivered on the session bus; the owning harness executes it",
						},
					})
					return
				}
			}
		}
		writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": "unknown session " + localID})
		return
	} else {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": err.Error()})
	}
}

// proxyObservatoryGet / proxyObservatoryJSON forward an observatory verb to a
// peer kernel with a bounded timeout (peek and steer across machines).
func proxyObservatoryGet(ctx context.Context, baseURL, path string) ([]byte, int, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, strings.TrimRight(baseURL, "/")+path, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, err
	}
	return body, resp.StatusCode, nil
}

func proxyObservatoryJSON(ctx context.Context, baseURL, path string, payload map[string]any) ([]byte, int, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, strings.TrimRight(baseURL, "/")+path, strings.NewReader(string(raw)))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, err
	}
	return body, resp.StatusCode, nil
}
