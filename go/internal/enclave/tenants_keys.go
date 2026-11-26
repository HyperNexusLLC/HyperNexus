package enclave

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/database"
)

// CreateTenant registers a tenant on its tier's ring.
func (v *Vault) CreateTenant(id string, name string, tier string) (*Tenant, error) {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(name) == "" {
		return nil, errors.New("tenant id and name are required")
	}
	if strings.TrimSpace(tier) == "" {
		tier = "guest"
	}
	coord := CoordinateFor(id, RingForTier(tier))
	tenant := &Tenant{
		ID: id, Name: name, Tier: tier, Coordinate: coord,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if _, err := db.Exec(
		`INSERT INTO enclave_tenants (id, name, tier, ring, theta, z, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET name = excluded.name, tier = excluded.tier, ring = excluded.ring, theta = excluded.theta, z = excluded.z`,
		tenant.ID, tenant.Name, tenant.Tier, coord.Ring, coord.Theta, coord.Z, tenant.CreatedAt,
	); err != nil {
		return nil, err
	}
	v.Audit("system", "tenant.create", tenant.ID, "ring "+fmt.Sprint(coord.Ring))
	return tenant, nil
}

// ListTenants returns all tenants with their radial coordinates.
func (v *Vault) ListTenants() ([]Tenant, error) {
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(`SELECT id, name, tier, ring, theta, z, created_at FROM enclave_tenants ORDER BY ring, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Tenant{}
	for rows.Next() {
		var t Tenant
		if err := rows.Scan(&t.ID, &t.Name, &t.Tier, &t.Coordinate.Ring, &t.Coordinate.Theta, &t.Coordinate.Z, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// DeleteTenant removes a tenant that holds nothing: it refuses while
// keys, secrets, or capabilities still reference the tenant so a delete
// can never orphan credentials.
func (v *Vault) DeleteTenant(tenantID string) error {
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	count := func(query string) int {
		var n int
		_ = db.QueryRow(query, tenantID).Scan(&n)
		return n
	}
	// Only live holdings block deletion; revoked keys/capabilities are
	// inert history (the audit log keeps their trail).
	if count(`SELECT COUNT(*) FROM enclave_keys WHERE tenant_id = ? AND is_active = 1`) > 0 ||
		count(`SELECT COUNT(*) FROM enclave_secrets WHERE tenant_id = ?`) > 0 ||
		count(`SELECT COUNT(*) FROM enclave_capabilities WHERE tenant_id = ? AND revoked = 0`) > 0 {
		return fmt.Errorf("tenant %s still holds active keys, secrets, or capabilities; revoke/delete those first", tenantID)
	}
	res, err := db.Exec(`DELETE FROM enclave_tenants WHERE id = ?`, tenantID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("tenant not found: %s", tenantID)
	}
	v.Audit("system", "tenant.delete", tenantID, "")
	return nil
}

func (v *Vault) tenantExists(db *sql.DB, tenantID string) bool {
	var count int
	_ = db.QueryRow(`SELECT COUNT(*) FROM enclave_tenants WHERE id = ?`, tenantID).Scan(&count)
	return count > 0
}

// IssueKey creates an API key for a tenant. The plaintext is returned
// once; only its SHA-256 hash and masked form are stored.
func (v *Vault) IssueKey(tenantID string, name string, scopes []string) (*KeyRecord, string, error) {
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return nil, "", err
	}
	defer db.Close()
	if !v.tenantExists(db, tenantID) {
		return nil, "", fmt.Errorf("tenant not found: %s", tenantID)
	}
	plaintext, err := randomToken("hn_key_", 24)
	if err != nil {
		return nil, "", err
	}
	record := &KeyRecord{
		ID:        newID("key"),
		TenantID:  tenantID,
		Name:      name,
		Masked:    maskKey(plaintext),
		Scopes:    scopes,
		IsActive:  true,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if _, err := db.Exec(
		`INSERT INTO enclave_keys (id, tenant_id, name, key_hash, masked, scopes, is_active, created_at) VALUES (?, ?, ?, ?, ?, ?, 1, ?)`,
		record.ID, record.TenantID, record.Name, hashKey(plaintext), record.Masked,
		strings.Join(scopes, ","), record.CreatedAt,
	); err != nil {
		return nil, "", err
	}
	v.Audit("system", "key.issue", tenantID, record.ID+" "+name)
	return record, plaintext, nil
}

// ListKeys returns masked key records, optionally for one tenant.
func (v *Vault) ListKeys(tenantID string) ([]KeyRecord, error) {
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	query := `SELECT id, tenant_id, name, masked, scopes, is_active, created_at, last_used_at FROM enclave_keys`
	args := []any{}
	if strings.TrimSpace(tenantID) != "" {
		query += ` WHERE tenant_id = ?`
		args = append(args, tenantID)
	}
	query += ` ORDER BY created_at DESC`
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []KeyRecord{}
	for rows.Next() {
		var rec KeyRecord
		var scopes string
		var lastUsed sql.NullString
		if err := rows.Scan(&rec.ID, &rec.TenantID, &rec.Name, &rec.Masked, &scopes, &rec.IsActive, &rec.CreatedAt, &lastUsed); err != nil {
			return nil, err
		}
		if scopes != "" {
			rec.Scopes = strings.Split(scopes, ",")
		}
		if lastUsed.Valid {
			rec.LastUsedAt = lastUsed.String
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// RevokeKey deactivates a key permanently.
func (v *Vault) RevokeKey(keyID string) error {
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	res, err := db.Exec(`UPDATE enclave_keys SET is_active = 0 WHERE id = ?`, keyID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("key not found: %s", keyID)
	}
	v.Audit("system", "key.revoke", "", keyID)
	return nil
}

// ValidateKey resolves a presented plaintext key in O(1) by hash lookup.
// Failures are counted toward the per-source lockout.
func (v *Vault) ValidateKey(plaintext string, source string) (*KeyRecord, error) {
	if v.Locked(source) {
		return nil, errors.New("source temporarily locked after repeated auth failures")
	}
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var rec KeyRecord
	var scopes string
	var lastUsed sql.NullString
	err = db.QueryRow(
		`SELECT id, tenant_id, name, masked, scopes, is_active, created_at, last_used_at FROM enclave_keys WHERE key_hash = ?`,
		hashKey(plaintext),
	).Scan(&rec.ID, &rec.TenantID, &rec.Name, &rec.Masked, &scopes, &rec.IsActive, &rec.CreatedAt, &lastUsed)
	if err != nil {
		v.recordFailure(source)
		v.Audit(source, "key.validate.fail", "", "unknown key")
		return nil, errors.New("invalid api key")
	}
	if !rec.IsActive {
		v.recordFailure(source)
		v.Audit(source, "key.validate.fail", rec.TenantID, rec.ID+" revoked")
		return nil, errors.New("api key revoked")
	}
	if scopes != "" {
		rec.Scopes = strings.Split(scopes, ",")
	}
	_, _ = db.Exec(`UPDATE enclave_keys SET last_used_at = ? WHERE id = ?`, time.Now().UTC().Format(time.RFC3339), rec.ID)
	v.clearFailures(source)
	return &rec, nil
}

// HasScope reports whether any of the record's scopes grants the need.
// A "*" scope grants everything; an empty scope list grants read only.
func HasScope(scopes []string, need string) bool {
	if need == "read" && len(scopes) == 0 {
		return true
	}
	for _, s := range scopes {
		if s == "*" || s == need {
			return true
		}
	}
	return false
}
