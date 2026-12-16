package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/buslog"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/registry"
)

// Log-native bus handlers (hub build H2, spec §3.2). The bus is an
// append-only log; an inbox is a view over it. bus/send resolves BOTH the
// sender and the recipient in the registry - an unknown actor is a loud
// error, never a silent drop (spec §3.1).

func (s *Server) busLogAppend(req buslog.AppendRequest) {
	if s.busLog == nil {
		return
	}
	if _, err := s.busLog.Append(req); err != nil {
		log.Printf("[Bus] log append failed (from=%s to=%s): %v", req.From, req.To, err)
	}
}

func (s *Server) handleBusSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if s.busLog == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "bus unavailable"})
		return
	}
	var req buslog.AppendRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON: " + err.Error()})
		return
	}
	if s.registry != nil {
		if _, err := s.registry.Get(req.From); err != nil {
			writeJSON(w, http.StatusForbidden, map[string]any{"success": false, "error": "sender is not a registered actor: " + req.From})
			return
		}
		if req.To != "*" {
			if _, err := s.registry.Get(req.To); err != nil {
				// Hub H4: not a local actor - resolve across federation
				// peers and relay through the federation envelope path.
				if peerName, found := s.findPeerActor(r.Context(), req.To); found {
					if req.Kind == "control" {
						peerRecs, ferr := fetchPeerRegistry(r.Context(), s.federationPeerBase(r.Context(), peerName))
						if ferr == nil {
							for _, pr := range peerRecs {
								if pr.ID == req.To && !pr.hasCapability("control") {
									writeJSON(w, http.StatusForbidden, map[string]any{"success": false, "error": "recipient does not accept control messages: " + req.To, "peer": peerName})
									return
								}
							}
						}
					}
					receipt, envID, relayErr := s.deliverFederatedKind(r.Context(), peerName, req.From, req.To, req.Text, req.Kind)
					if relayErr != nil {
						writeJSON(w, http.StatusBadGateway, map[string]any{"success": false, "error": "federation relay failed: " + relayErr.Error(), "peer": peerName})
						return
					}
					writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{"relayed": peerName, "envelopeId": envID, "receipt": receipt, "to": req.To}})
					return
				}
				writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": "recipient is not a registered actor: " + req.To})
				return
			}
		}
	}
	if req.Kind == "control" && req.To != "*" && s.registry != nil {
		if rec, err := s.registry.Get(req.To); err == nil && !recordHasCapability(rec, "control") {
			writeJSON(w, http.StatusForbidden, map[string]any{"success": false, "error": "recipient does not accept control messages: " + req.To})
			return
		}
	}
	entry, err := s.busLog.Append(req)
	if err != nil {
		if errors.Is(err, buslog.ErrInvalidReq) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": entry})
}

func (s *Server) handleBusInbox(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if s.busLog == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "bus unavailable"})
		return
	}
	q := r.URL.Query()
	after, _ := strconv.ParseInt(q.Get("after"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	entries, cursor, err := s.busLog.Inbox(q.Get("id"), after, limit)
	if err != nil {
		if errors.Is(err, buslog.ErrInvalidReq) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{"entries": entries, "cursor": cursor}})
}

func (s *Server) handleBusAck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if s.busLog == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "bus unavailable"})
		return
	}
	var body struct {
		ID  string `json:"id"`  // the acking actor
		Msg string `json:"msg"` // the entry id
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON: " + err.Error()})
		return
	}
	if err := s.busLog.Ack(body.ID, body.Msg); err != nil {
		if errors.Is(err, buslog.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": err.Error()})
			return
		}
		if errors.Is(err, buslog.ErrInvalidReq) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{"acked": body.Msg}})
}

func (s *Server) handleBusThread(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if s.busLog == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "bus unavailable"})
		return
	}
	entries, err := s.busLog.Thread(r.URL.Query().Get("id"))
	if err != nil {
		if errors.Is(err, buslog.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": entries})
}

// findPeerActor asks each configured federation peer for its registry and
// reports whether actorID is registered there (hub H4). Peer registries
// are read over the peer baseUrl (the loopback tunnel); a slow or down
// peer is skipped, never fatal.
func (s *Server) findPeerActor(ctx context.Context, actorID string) (string, bool) {
	peers := s.federationPeers(ctx)
	for _, peer := range peers {
		recs, err := fetchPeerRegistry(ctx, peer.BaseURL)
		if err != nil {
			continue
		}
		for _, rec := range recs {
			if rec.ID == actorID {
				return peer.Name, true
			}
		}
	}
	return "", false
}

func (s *Server) federationPeers(ctx context.Context) []federationPeer {
	entries, err := busPrefix(ctx, "fed:peer:")
	if err != nil {
		return nil
	}
	peers := make([]federationPeer, 0)
	for _, p := range decodeBusSlice[federationPeer](entries) {
		if !p.Deleted {
			peers = append(peers, p)
		}
	}
	return peers
}

type peerRegistryRecord struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"`
	Name         string   `json:"name"`
	NodeID       string   `json:"nodeId"`
	Status       string   `json:"status"`
	Capabilities []string `json:"capabilities"`
}

func fetchPeerRegistry(ctx context.Context, baseURL string) ([]peerRegistryRecord, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/api/registry/list", nil)
	if err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Timeout: 6 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("peer registry status " + resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var payload struct {
		Data []peerRegistryRecord `json:"data"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	return payload.Data, nil
}

// handleRegistryFederated merges the local registry with every reachable
// peer's registry (hub H4): the hub's cross-machine discovery view.
func (s *Server) handleRegistryFederated(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if s.registry == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "registry unavailable"})
		return
	}
	local, err := s.registry.List("", "")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	peerViews := map[string]any{}
	for _, peer := range s.federationPeers(r.Context()) {
		recs, ferr := fetchPeerRegistry(r.Context(), peer.BaseURL)
		if ferr != nil {
			peerViews[peer.Name] = map[string]any{"error": ferr.Error()}
			continue
		}
		peerViews[peer.Name] = recs
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{"local": local, "peers": peerViews}})
}

// recordHasCapability reports whether a registry record declares cap.
func recordHasCapability(rec registry.Record, cap string) bool {
	for _, c := range rec.Capabilities {
		if c == cap {
			return true
		}
	}
	return false
}

// hasCapability is recordHasCapability for the wire form of a record.
func (r peerRegistryRecord) hasCapability(cap string) bool {
	for _, c := range r.Capabilities {
		if c == cap {
			return true
		}
	}
	return false
}

// federationPeerBase returns the baseUrl of a configured peer by name.
func (s *Server) federationPeerBase(ctx context.Context, name string) string {
	for _, p := range s.federationPeers(ctx) {
		if p.Name == name {
			return p.BaseURL
		}
	}
	return ""
}

// handleHubStatus is the hub's truth panel (H6): everything it reports is
// computed at request time from the live registry and live peer fetches -
// node identity, actor counts by status, and per-peer reachability with
// the peer's actor count. Nothing is cached or asserted from config.
func (s *Server) handleHubStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if s.registry == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "registry unavailable"})
		return
	}
	all, err := s.registry.List("", "")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	counts := map[string]int{"active": 0, "stale": 0, "deregistered": 0, "total": 0}
	nodeID := ""
	for _, rec := range all {
		counts["total"]++
		if _, ok := counts[rec.Status]; ok {
			counts[rec.Status]++
		}
		if rec.Kind == "node" {
			nodeID = rec.NodeID
		}
	}
	type peerStatus struct {
		Name       string `json:"name"`
		BaseURL    string `json:"baseUrl"`
		Reachable  bool   `json:"reachable"`
		ActorCount int    `json:"actorCount,omitempty"`
		Error      string `json:"error,omitempty"`
	}
	peers := make([]peerStatus, 0)
	for _, peer := range s.federationPeers(r.Context()) {
		ps := peerStatus{Name: peer.Name, BaseURL: peer.BaseURL}
		recs, ferr := fetchPeerRegistry(r.Context(), peer.BaseURL)
		if ferr != nil {
			ps.Error = ferr.Error()
		} else {
			ps.Reachable = true
			ps.ActorCount = len(recs)
		}
		peers = append(peers, ps)
	}
	// Memory truth (Phase 1 step 4): the L2 counts (same source as
	// /api/memory/stats), the live WAL size, and the embedding-retry
	// queue state — the numbers that would have exposed the silent
	// write loss and the pinned WAL at a glance.
	memory := map[string]any{}
	if s.memoryReactor != nil && s.memoryReactor.VectorStore() != nil {
		vs := s.memoryReactor.VectorStore()
		vaultCount, ftsCount, _ := s.collectL2Counts(r.Context())
		pending, dead := vs.EmbedRetryStats(r.Context())
		memory["vaultCount"] = vaultCount
		memory["ftsCount"] = ftsCount
		memory["walBytes"] = vs.WALBytes()
		memory["embedRetryPending"] = pending
		memory["embedDeadLetter"] = dead
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{
		"nodeId": nodeID, "actors": counts, "peers": peers, "generatedAt": time.Now().UnixMilli(),
		"memory": memory,
	}})
}
