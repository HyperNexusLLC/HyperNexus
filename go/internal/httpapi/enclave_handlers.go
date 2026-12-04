package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/enclave"
)

// Enclave (VRL-1 radial secret vault) REST surface. Keys and capability
// tokens are returned in plaintext exactly once, at issuance; every list
// view is masked/hash-only. Secret values leave the vault only through
// the explicit secrets/get call, which is audit-logged.

func (s *Server) enclaveUnavailable(w http.ResponseWriter) bool {
	if s.enclaveVault != nil {
		return false
	}
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{
		"success": false,
		"error":   "secure enclave unavailable (master key could not be loaded)",
	})
	return true
}

func enclaveOK(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    data,
		"bridge":  map[string]any{"source": "go-enclave"},
	})
}

func enclaveErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{"success": false, "error": err.Error()})
}

func decodeEnclaveBody(w http.ResponseWriter, r *http.Request, payload any) bool {
	if err := json.NewDecoder(r.Body).Decode(payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "invalid JSON body"})
		return false
	}
	return true
}

func (s *Server) handleEnclaveStatus(w http.ResponseWriter, r *http.Request) {
	if s.enclaveUnavailable(w) {
		return
	}
	status, err := s.enclaveVault.Status()
	if err != nil {
		enclaveErr(w, http.StatusInternalServerError, err)
		return
	}
	enclaveOK(w, status)
}

func (s *Server) handleEnclaveTenants(w http.ResponseWriter, r *http.Request) {
	if s.enclaveUnavailable(w) {
		return
	}
	tenants, err := s.enclaveVault.ListTenants()
	if err != nil {
		enclaveErr(w, http.StatusInternalServerError, err)
		return
	}
	enclaveOK(w, tenants)
}

func (s *Server) handleEnclaveTenantCreate(w http.ResponseWriter, r *http.Request) {
	if s.enclaveUnavailable(w) {
		return
	}
	var payload struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Tier string `json:"tier"`
	}
	if !decodeEnclaveBody(w, r, &payload) {
		return
	}
	tenant, err := s.enclaveVault.CreateTenant(payload.ID, payload.Name, payload.Tier)
	if err != nil {
		enclaveErr(w, http.StatusBadRequest, err)
		return
	}
	enclaveOK(w, tenant)
}

func (s *Server) handleEnclaveTenantDelete(w http.ResponseWriter, r *http.Request) {
	if s.enclaveUnavailable(w) {
		return
	}
	var payload struct {
		ID string `json:"id"`
	}
	if !decodeEnclaveBody(w, r, &payload) {
		return
	}
	if err := s.enclaveVault.DeleteTenant(payload.ID); err != nil {
		enclaveErr(w, http.StatusConflict, err)
		return
	}
	enclaveOK(w, map[string]any{"success": true})
}

func (s *Server) handleEnclaveKeys(w http.ResponseWriter, r *http.Request) {
	if s.enclaveUnavailable(w) {
		return
	}
	keys, err := s.enclaveVault.ListKeys(strings.TrimSpace(r.URL.Query().Get("tenantId")))
	if err != nil {
		enclaveErr(w, http.StatusInternalServerError, err)
		return
	}
	enclaveOK(w, keys)
}

func (s *Server) handleEnclaveKeyCreate(w http.ResponseWriter, r *http.Request) {
	if s.enclaveUnavailable(w) {
		return
	}
	var payload struct {
		TenantID string   `json:"tenantId"`
		Name     string   `json:"name"`
		Scopes   []string `json:"scopes"`
	}
	if !decodeEnclaveBody(w, r, &payload) {
		return
	}
	record, plaintext, err := s.enclaveVault.IssueKey(payload.TenantID, payload.Name, payload.Scopes)
	if err != nil {
		enclaveErr(w, http.StatusBadRequest, err)
		return
	}
	// Plaintext is returned exactly once, here at issuance.
	enclaveOK(w, map[string]any{"key": record, "plaintext": plaintext})
}

func (s *Server) handleEnclaveKeyDelete(w http.ResponseWriter, r *http.Request) {
	if s.enclaveUnavailable(w) {
		return
	}
	var payload struct {
		ID string `json:"id"`
	}
	if !decodeEnclaveBody(w, r, &payload) {
		return
	}
	if err := s.enclaveVault.RevokeKey(payload.ID); err != nil {
		enclaveErr(w, http.StatusNotFound, err)
		return
	}
	enclaveOK(w, map[string]any{"success": true})
}

func (s *Server) handleEnclaveKeyValidate(w http.ResponseWriter, r *http.Request) {
	if s.enclaveUnavailable(w) {
		return
	}
	var payload struct {
		Key string `json:"key"`
	}
	if !decodeEnclaveBody(w, r, &payload) {
		return
	}
	record, err := s.enclaveVault.ValidateKey(payload.Key, r.RemoteAddr)
	if err != nil {
		enclaveOK(w, map[string]any{"valid": false, "error": err.Error()})
		return
	}
	enclaveOK(w, map[string]any{"valid": true, "key": record})
}

func (s *Server) handleEnclaveSecrets(w http.ResponseWriter, r *http.Request) {
	if s.enclaveUnavailable(w) {
		return
	}
	tenantID := strings.TrimSpace(r.URL.Query().Get("tenantId"))
	if tenantID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "missing tenantId query parameter"})
		return
	}
	secrets, err := s.enclaveVault.ListSecrets(tenantID)
	if err != nil {
		enclaveErr(w, http.StatusInternalServerError, err)
		return
	}
	enclaveOK(w, secrets)
}

func (s *Server) handleEnclaveSecretCreate(w http.ResponseWriter, r *http.Request) {
	if s.enclaveUnavailable(w) {
		return
	}
	var payload struct {
		TenantID string `json:"tenantId"`
		Name     string `json:"name"`
		Value    string `json:"value"`
	}
	if !decodeEnclaveBody(w, r, &payload) {
		return
	}
	record, err := s.enclaveVault.PutSecret(payload.TenantID, payload.Name, payload.Value)
	if err != nil {
		enclaveErr(w, http.StatusBadRequest, err)
		return
	}
	enclaveOK(w, record)
}

func (s *Server) handleEnclaveSecretGet(w http.ResponseWriter, r *http.Request) {
	if s.enclaveUnavailable(w) {
		return
	}
	var payload struct {
		TenantID string `json:"tenantId"`
		Name     string `json:"name"`
	}
	if !decodeEnclaveBody(w, r, &payload) {
		return
	}
	value, err := s.enclaveVault.GetSecret(payload.TenantID, payload.Name)
	if err != nil {
		enclaveErr(w, http.StatusNotFound, err)
		return
	}
	s.enclaveVault.Audit(r.RemoteAddr, "secret.reveal.api", payload.TenantID, payload.Name)
	enclaveOK(w, map[string]any{"tenantId": payload.TenantID, "name": payload.Name, "value": value})
}

func (s *Server) handleEnclaveSecretDelete(w http.ResponseWriter, r *http.Request) {
	if s.enclaveUnavailable(w) {
		return
	}
	var payload struct {
		TenantID string `json:"tenantId"`
		Name     string `json:"name"`
	}
	if !decodeEnclaveBody(w, r, &payload) {
		return
	}
	if err := s.enclaveVault.DeleteSecret(payload.TenantID, payload.Name); err != nil {
		enclaveErr(w, http.StatusNotFound, err)
		return
	}
	enclaveOK(w, map[string]any{"success": true})
}

func (s *Server) handleEnclaveCapabilities(w http.ResponseWriter, r *http.Request) {
	if s.enclaveUnavailable(w) {
		return
	}
	tenantID := strings.TrimSpace(r.URL.Query().Get("tenantId"))
	if tenantID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "missing tenantId query parameter"})
		return
	}
	caps, err := s.enclaveVault.ListCapabilities(tenantID)
	if err != nil {
		enclaveErr(w, http.StatusInternalServerError, err)
		return
	}
	enclaveOK(w, caps)
}

func (s *Server) handleEnclaveCapabilityCreate(w http.ResponseWriter, r *http.Request) {
	if s.enclaveUnavailable(w) {
		return
	}
	var payload struct {
		TenantID  string   `json:"tenantId"`
		Scopes    []string `json:"scopes"`
		TTLMinutes int     `json:"ttlMinutes"`
		MaxUses   int      `json:"maxUses"`
	}
	if !decodeEnclaveBody(w, r, &payload) {
		return
	}
	ttl := time.Duration(payload.TTLMinutes) * time.Minute
	capability, plaintext, err := s.enclaveVault.IssueCapability(payload.TenantID, payload.Scopes, ttl, payload.MaxUses)
	if err != nil {
		enclaveErr(w, http.StatusBadRequest, err)
		return
	}
	enclaveOK(w, map[string]any{"capability": capability, "plaintext": plaintext})
}

func (s *Server) handleEnclaveCapabilityDelete(w http.ResponseWriter, r *http.Request) {
	if s.enclaveUnavailable(w) {
		return
	}
	var payload struct {
		ID string `json:"id"`
	}
	if !decodeEnclaveBody(w, r, &payload) {
		return
	}
	if err := s.enclaveVault.RevokeCapability(payload.ID); err != nil {
		enclaveErr(w, http.StatusNotFound, err)
		return
	}
	enclaveOK(w, map[string]any{"success": true})
}

func (s *Server) handleEnclaveAudit(w http.ResponseWriter, r *http.Request) {
	if s.enclaveUnavailable(w) {
		return
	}
	entries, err := s.enclaveVault.AuditEntries(100)
	if err != nil {
		enclaveErr(w, http.StatusInternalServerError, err)
		return
	}
	enclaveOK(w, entries)
}

var _ = enclave.RingForTier
