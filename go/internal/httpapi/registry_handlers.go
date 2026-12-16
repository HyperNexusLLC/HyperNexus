package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/registry"
)

// Registry handlers (hub build H1, spec §2.1-2.2). A registration is only
// accepted for THIS kernel's node: a request claiming a foreign nodeId is
// rejected loudly (cross-node registration arrives with the H4 peer channel
// and its own authentication). Every mutation is audit-logged via the
// enclave vault when present.

func (s *Server) registryAudit(action, detail string) {
	if s.enclaveVault != nil {
		s.enclaveVault.Audit("registry", action, "", detail)
	}
}

func (s *Server) handleRegistryRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if s.registry == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "registry unavailable"})
		return
	}
	var req registry.RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON: " + err.Error()})
		return
	}
	if req.NodeID != s.mesh.LocalNodeID() {
		s.registryAudit("register.reject", "foreign nodeId "+req.NodeID+" from "+r.RemoteAddr)
		writeJSON(w, http.StatusForbidden, map[string]any{"success": false, "error": "registration nodeId does not match this kernel's node"})
		return
	}
	rec, err := s.registry.Register(req)
	if err != nil {
		if errors.Is(err, registry.ErrInvalidReq) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	s.registryAudit("register", rec.ID+" ("+rec.Kind+"/"+rec.Name+")")
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": rec})
}

type registryIDRequest struct {
	ID string `json:"id"`
}

func (s *Server) handleRegistryHeartbeat(w http.ResponseWriter, r *http.Request) {
	s.registryMutate(w, r, "heartbeat", func(id string) (registry.Record, error) { return s.registry.Heartbeat(id) })
}

func (s *Server) handleRegistryDeregister(w http.ResponseWriter, r *http.Request) {
	s.registryMutate(w, r, "deregister", func(id string) (registry.Record, error) { return s.registry.Deregister(id) })
}

func (s *Server) registryMutate(w http.ResponseWriter, r *http.Request, action string, fn func(string) (registry.Record, error)) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if s.registry == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "registry unavailable"})
		return
	}
	var req registryIDRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "id is required"})
		return
	}
	rec, err := fn(req.ID)
	if err != nil {
		if errors.Is(err, registry.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	s.registryAudit(action, rec.ID)
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": rec})
}

func (s *Server) handleRegistryList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if s.registry == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "registry unavailable"})
		return
	}
	recs, err := s.registry.List(r.URL.Query().Get("kind"), r.URL.Query().Get("status"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": recs})
}

func (s *Server) handleRegistryGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "error": "method not allowed"})
		return
	}
	if s.registry == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": "registry unavailable"})
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "id is required"})
		return
	}
	rec, err := s.registry.Get(id)
	if err != nil {
		if errors.Is(err, registry.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": rec})
}
