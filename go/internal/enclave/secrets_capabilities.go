package enclave

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/database"
)

// PutSecret stores a tenant secret under envelope encryption.
func (v *Vault) PutSecret(tenantID string, name string, plaintext string) (*SecretRecord, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("secret name is required")
	}
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if !v.tenantExists(db, tenantID) {
		return nil, fmt.Errorf("tenant not found: %s", tenantID)
	}
	wrapped, nonce, ciphertext, err := v.seal([]byte(plaintext))
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	record := &SecretRecord{ID: newID("sec"), TenantID: tenantID, Name: name, CreatedAt: now, UpdatedAt: now}
	if _, err := db.Exec(
		`INSERT INTO enclave_secrets (id, tenant_id, name, wrapped_key, nonce, ciphertext, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(tenant_id, name) DO UPDATE SET wrapped_key = excluded.wrapped_key,
		   nonce = excluded.nonce, ciphertext = excluded.ciphertext, updated_at = excluded.updated_at`,
		record.ID, tenantID, name, wrapped, nonce, ciphertext, now, now,
	); err != nil {
		return nil, err
	}
	v.Audit("system", "secret.put", tenantID, name)
	return record, nil
}

// GetSecret decrypts a tenant secret. Callers must be authorized; the
// vault boundary is the tenant id.
func (v *Vault) GetSecret(tenantID string, name string) (string, error) {
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return "", err
	}
	defer db.Close()
	var wrapped, nonce, ciphertext []byte
	err = db.QueryRow(
		`SELECT wrapped_key, nonce, ciphertext FROM enclave_secrets WHERE tenant_id = ? AND name = ?`,
		tenantID, name,
	).Scan(&wrapped, &nonce, &ciphertext)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("secret not found: %s/%s", tenantID, name)
	}
	if err != nil {
		return "", err
	}
	plaintext, err := v.unseal(wrapped, nonce, ciphertext)
	if err != nil {
		return "", fmt.Errorf("decrypt secret: %w", err)
	}
	v.Audit("system", "secret.reveal", tenantID, name)
	return string(plaintext), nil
}

// ListSecrets returns masked secret metadata for a tenant.
func (v *Vault) ListSecrets(tenantID string) ([]SecretRecord, error) {
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(
		`SELECT id, tenant_id, name, created_at, updated_at FROM enclave_secrets WHERE tenant_id = ? ORDER BY name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SecretRecord{}
	for rows.Next() {
		var rec SecretRecord
		if err := rows.Scan(&rec.ID, &rec.TenantID, &rec.Name, &rec.CreatedAt, &rec.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// DeleteSecret removes a tenant secret.
func (v *Vault) DeleteSecret(tenantID string, name string) error {
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	res, err := db.Exec(`DELETE FROM enclave_secrets WHERE tenant_id = ? AND name = ?`, tenantID, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("secret not found: %s/%s", tenantID, name)
	}
	v.Audit("system", "secret.delete", tenantID, name)
	return nil
}

// IssueCapability mints a scoped, expiring, use-limited token. The
// plaintext token is returned once; only its hash is stored.
func (v *Vault) IssueCapability(tenantID string, scopes []string, ttl time.Duration, maxUses int) (*Capability, string, error) {
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return nil, "", err
	}
	defer db.Close()
	if !v.tenantExists(db, tenantID) {
		return nil, "", fmt.Errorf("tenant not found: %s", tenantID)
	}
	if ttl <= 0 {
		ttl = time.Hour
	}
	plaintext, err := randomToken("hn_cap_", 24)
	if err != nil {
		return nil, "", err
	}
	capability := &Capability{
		ID:        newID("cap"),
		TenantID:  tenantID,
		Scopes:    scopes,
		ExpiresAt: time.Now().Add(ttl).UTC().Format(time.RFC3339),
		MaxUses:   maxUses,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if _, err := db.Exec(
		`INSERT INTO enclave_capabilities (id, tenant_id, token_hash, scopes, expires_at, max_uses, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		capability.ID, capability.TenantID, hashKey(plaintext), strings.Join(scopes, ","),
		capability.ExpiresAt, capability.MaxUses, capability.CreatedAt,
	); err != nil {
		return nil, "", err
	}
	v.Audit("system", "capability.issue", tenantID, capability.ID)
	return capability, plaintext, nil
}

// ValidateCapability checks a token and atomically consumes one use.
func (v *Vault) ValidateCapability(plaintext string, need string, source string) (*Capability, error) {
	if v.Locked(source) {
		return nil, errors.New("source temporarily locked after repeated auth failures")
	}
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var cap Capability
	var scopes string
	err = db.QueryRow(
		`SELECT id, tenant_id, scopes, expires_at, max_uses, uses, revoked, created_at FROM enclave_capabilities WHERE token_hash = ?`,
		hashKey(plaintext),
	).Scan(&cap.ID, &cap.TenantID, &scopes, &cap.ExpiresAt, &cap.MaxUses, &cap.Uses, &cap.Revoked, &cap.CreatedAt)
	if err != nil {
		v.recordFailure(source)
		return nil, errors.New("invalid capability token")
	}
	if scopes != "" {
		cap.Scopes = strings.Split(scopes, ",")
	}
	expires, _ := time.Parse(time.RFC3339, cap.ExpiresAt)
	if cap.Revoked || time.Now().After(expires) || (cap.MaxUses > 0 && cap.Uses >= cap.MaxUses) || !HasScope(cap.Scopes, need) {
		v.recordFailure(source)
		v.Audit(source, "capability.validate.fail", cap.TenantID, cap.ID)
		return nil, errors.New("capability token not valid for this operation")
	}
	res, err := db.Exec(
		`UPDATE enclave_capabilities SET uses = uses + 1 WHERE id = ? AND (max_uses = 0 OR uses < max_uses)`, cap.ID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, errors.New("capability token exhausted")
	}
	cap.Uses++
	v.clearFailures(source)
	return &cap, nil
}

// ListCapabilities returns capability metadata for a tenant.
func (v *Vault) ListCapabilities(tenantID string) ([]Capability, error) {
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(
		`SELECT id, tenant_id, scopes, expires_at, max_uses, uses, revoked, created_at FROM enclave_capabilities WHERE tenant_id = ? ORDER BY created_at DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Capability{}
	for rows.Next() {
		var cap Capability
		var scopes string
		if err := rows.Scan(&cap.ID, &cap.TenantID, &scopes, &cap.ExpiresAt, &cap.MaxUses, &cap.Uses, &cap.Revoked, &cap.CreatedAt); err != nil {
			return nil, err
		}
		if scopes != "" {
			cap.Scopes = strings.Split(scopes, ",")
		}
		out = append(out, cap)
	}
	return out, rows.Err()
}

// RevokeCapability disables a capability token.
func (v *Vault) RevokeCapability(capabilityID string) error {
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	res, err := db.Exec(`UPDATE enclave_capabilities SET revoked = 1 WHERE id = ?`, capabilityID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("capability not found: %s", capabilityID)
	}
	v.Audit("system", "capability.revoke", "", capabilityID)
	return nil
}

// Status summarizes vault occupancy per ring plus lockout state.
func (v *Vault) Status() (map[string]any, error) {
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	count := func(query string) int {
		var n int
		_ = db.QueryRow(query).Scan(&n)
		return n
	}
	rings := map[string]int{}
	rows, err := db.Query(`SELECT ring, COUNT(*) FROM enclave_tenants GROUP BY ring`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var ring, n int
			if err := rows.Scan(&ring, &n); err == nil {
				rings[fmt.Sprint(ring)] = n
			}
		}
	}
	v.mu.Lock()
	locked := len(v.lockedUntil)
	v.mu.Unlock()
	return map[string]any{
		"tenants":      count(`SELECT COUNT(*) FROM enclave_tenants`),
		"keys":         count(`SELECT COUNT(*) FROM enclave_keys WHERE is_active = 1`),
		"secrets":      count(`SELECT COUNT(*) FROM enclave_secrets`),
		"capabilities": count(`SELECT COUNT(*) FROM enclave_capabilities WHERE revoked = 0`),
		"rings":        rings,
		"lockedSources": locked,
		"encryption":   "AES-256-GCM envelope (per-secret data key, master-wrapped)",
		"keyStorage":   "SHA-256 hash only; plaintext shown once at issuance",
	}, nil
}

// --- fail-closed lockout (security monitor) ---

const (
	lockoutThreshold = 5
	lockoutWindow    = time.Minute
	lockoutDuration  = 5 * time.Minute
)

func (v *Vault) recordFailure(source string) {
	if source == "" {
		source = "unknown"
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	now := time.Now()
	recent := v.failures[source][:0]
	for _, at := range v.failures[source] {
		if now.Sub(at) < lockoutWindow {
			recent = append(recent, at)
		}
	}
	recent = append(recent, now)
	v.failures[source] = recent
	if len(recent) >= lockoutThreshold {
		v.lockedUntil[source] = now.Add(lockoutDuration)
		v.Audit(source, "auth.lockout", "", fmt.Sprintf("%d failures in %s", len(recent), lockoutWindow))
	}
}

func (v *Vault) clearFailures(source string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.failures, source)
}

// Locked reports whether a source is currently locked out.
func (v *Vault) Locked(source string) bool {
	if source == "" {
		source = "unknown"
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	until, ok := v.lockedUntil[source]
	if !ok {
		return false
	}
	if time.Now().After(until) {
		delete(v.lockedUntil, source)
		delete(v.failures, source)
		return false
	}
	return true
}
