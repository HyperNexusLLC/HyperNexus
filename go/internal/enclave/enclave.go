// Package enclave implements the HyperNexus secure enclave: the native
// Go port of the HyperNexus-VRL-1 "Radial Vector Secret Vault" concept
// (candlestixxx/HyperNexus-VRL-1), adapted to this kernel's conventions.
//
// Tenants live on concentric rings (core/enterprise/pro/guest); every
// secret is envelope-encrypted (per-secret data key wrapped by a master
// key) and every API key is stored only as a SHA-256 hash, so a database
// leak yields neither usable keys nor readable secrets. Capability
// tokens add scope/expiry/max-use caveats, and repeated authentication
// failures trip a fail-closed lockout that is written to the audit log.
package enclave

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/database"
)

// RingForTier maps a tenant tier to its vault ring (VRL-1 radial model).
func RingForTier(tier string) int {
	switch strings.ToLower(strings.TrimSpace(tier)) {
	case "core":
		return 0
	case "enterprise":
		return 1
	case "pro":
		return 2
	default:
		return 3
	}
}

// Coordinate is a tenant's radial address (r, theta, z).
type Coordinate struct {
	Ring  int     `json:"ring"`
	Theta float64 `json:"theta"`
	Z     int     `json:"z"`
}

// CoordinateFor derives a deterministic radial coordinate from a tenant
// id: theta comes from the SHA-256 of the id, z is a shard index.
func CoordinateFor(tenantID string, ring int) Coordinate {
	sum := sha256.Sum256([]byte(tenantID))
	theta := float64(uint64(sum[0])<<8|uint64(sum[1])) / 65535.0 * 2 * math.Pi
	return Coordinate{Ring: ring, Theta: theta, Z: int(sum[2]) % 16}
}

// Tenant is an enclave tenant record.
type Tenant struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Tier       string     `json:"tier"`
	Coordinate Coordinate `json:"coordinate"`
	CreatedAt  string     `json:"createdAt"`
}

// KeyRecord is the masked view of an issued API key. The plaintext key is
// returned exactly once, at issuance.
type KeyRecord struct {
	ID         string   `json:"id"`
	TenantID   string   `json:"tenantId"`
	Name       string   `json:"name"`
	Masked     string   `json:"masked"`
	Scopes     []string `json:"scopes"`
	IsActive   bool     `json:"isActive"`
	CreatedAt  string   `json:"createdAt"`
	LastUsedAt string   `json:"lastUsedAt,omitempty"`
}

// SecretRecord is the masked view of a stored tenant secret.
type SecretRecord struct {
	ID        string `json:"id"`
	TenantID  string `json:"tenantId"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// Capability is a scoped, expiring, use-limited token.
type Capability struct {
	ID        string   `json:"id"`
	TenantID  string   `json:"tenantId"`
	Scopes    []string `json:"scopes"`
	ExpiresAt string   `json:"expiresAt"`
	MaxUses   int      `json:"maxUses"`
	Uses      int      `json:"uses"`
	Revoked   bool     `json:"revoked"`
	CreatedAt string   `json:"createdAt"`
}

// Vault is the enclave store.
type Vault struct {
	dbPath    string
	masterKey []byte

	mu           sync.Mutex
	failures     map[string][]time.Time
	lockedUntil  map[string]time.Time
}

// New opens (creating when needed) the enclave vault in the kernel's
// SQLite database. The master key comes from HYPERNEXUS_ENCLAVE_KEY
// (base64, 32 bytes) or a generated key persisted next to the config.
func New(dbPath string, configDir string) (*Vault, error) {
	master, err := loadMasterKey(configDir)
	if err != nil {
		return nil, err
	}
	v := &Vault{
		dbPath:      dbPath,
		masterKey:   master,
		failures:    map[string][]time.Time{},
		lockedUntil: map[string]time.Time{},
	}
	if err := v.migrate(); err != nil {
		return nil, err
	}
	return v, nil
}

func loadMasterKey(configDir string) ([]byte, error) {
	if encoded := strings.TrimSpace(os.Getenv("HYPERNEXUS_ENCLAVE_KEY")); encoded != "" {
		key, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(key) != 32 {
			return nil, errors.New("HYPERNEXUS_ENCLAVE_KEY must be base64-encoded 32 bytes")
		}
		return key, nil
	}
	keyPath := filepath.Join(configDir, "enclave.master.key")
	if raw, err := os.ReadFile(keyPath); err == nil {
		key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
		if err == nil && len(key) == 32 {
			return key, nil
		}
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return nil, err
	}
	encoded := base64.StdEncoding.EncodeToString(key)
	if err := os.WriteFile(keyPath, []byte(encoded), 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

func (v *Vault) migrate() error {
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS enclave_tenants (
			id TEXT PRIMARY KEY, name TEXT NOT NULL, tier TEXT NOT NULL,
			ring INTEGER NOT NULL, theta REAL NOT NULL, z INTEGER NOT NULL,
			created_at TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS enclave_keys (
			id TEXT PRIMARY KEY, tenant_id TEXT NOT NULL, name TEXT NOT NULL,
			key_hash TEXT NOT NULL UNIQUE, masked TEXT NOT NULL,
			scopes TEXT NOT NULL DEFAULT '', is_active INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL, last_used_at TEXT
		);
		CREATE TABLE IF NOT EXISTS enclave_secrets (
			id TEXT PRIMARY KEY, tenant_id TEXT NOT NULL, name TEXT NOT NULL,
			wrapped_key BLOB NOT NULL, nonce BLOB NOT NULL, ciphertext BLOB NOT NULL,
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL,
			UNIQUE(tenant_id, name)
		);
		CREATE TABLE IF NOT EXISTS enclave_capabilities (
			id TEXT PRIMARY KEY, tenant_id TEXT NOT NULL, token_hash TEXT NOT NULL UNIQUE,
			scopes TEXT NOT NULL DEFAULT '', expires_at TEXT NOT NULL,
			max_uses INTEGER NOT NULL DEFAULT 0, uses INTEGER NOT NULL DEFAULT 0,
			revoked INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS enclave_audit (
			id INTEGER PRIMARY KEY AUTOINCREMENT, ts TEXT NOT NULL,
			actor TEXT, action TEXT NOT NULL, tenant_id TEXT, detail TEXT
		);
	`)
	return err
}

// Audit appends an entry to the enclave audit log.
func (v *Vault) Audit(actor string, action string, tenantID string, detail string) {
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return
	}
	defer db.Close()
	_, _ = db.Exec(
		`INSERT INTO enclave_audit (ts, actor, action, tenant_id, detail) VALUES (?, ?, ?, ?, ?)`,
		time.Now().UTC().Format(time.RFC3339), actor, action, tenantID, detail,
	)
}

// AuditEntries returns the most recent audit entries.
func (v *Vault) AuditEntries(limit int) ([]map[string]any, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	db, err := database.Open("sqlite", v.dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(
		`SELECT ts, actor, action, tenant_id, detail FROM enclave_audit ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var ts, actor, action, tenantID, detail string
		if err := rows.Scan(&ts, &actor, &action, &tenantID, &detail); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"ts": ts, "actor": actor, "action": action, "tenantId": tenantID, "detail": detail,
		})
	}
	return out, rows.Err()
}

// --- crypto helpers ---

func hashKey(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}

func randomToken(prefix string, bytesLen int) (string, error) {
	buf := make([]byte, bytesLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(buf), nil
}

func newID(prefix string) string {
	id, err := randomToken(prefix+"_", 8)
	if err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return id
}

func maskKey(plaintext string) string {
	if len(plaintext) <= 8 {
		return "****"
	}
	return plaintext[:7] + "…" + plaintext[len(plaintext)-4:]
}

func (v *Vault) seal(plaintext []byte) (wrappedKey []byte, nonce []byte, ciphertext []byte, err error) {
	dataKey := make([]byte, 32)
	if _, err = rand.Read(dataKey); err != nil {
		return nil, nil, nil, err
	}
	dataGCM, err := newGCM(dataKey)
	if err != nil {
		return nil, nil, nil, err
	}
	nonce = make([]byte, dataGCM.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return nil, nil, nil, err
	}
	ciphertext = dataGCM.Seal(nil, nonce, plaintext, nil)

	masterGCM, err := newGCM(v.masterKey)
	if err != nil {
		return nil, nil, nil, err
	}
	wrapNonce := make([]byte, masterGCM.NonceSize())
	if _, err = rand.Read(wrapNonce); err != nil {
		return nil, nil, nil, err
	}
	wrappedKey = append(wrapNonce, masterGCM.Seal(nil, wrapNonce, dataKey, nil)...)
	return wrappedKey, nonce, ciphertext, nil
}

func (v *Vault) unseal(wrappedKey []byte, nonce []byte, ciphertext []byte) ([]byte, error) {
	masterGCM, err := newGCM(v.masterKey)
	if err != nil {
		return nil, err
	}
	nonceSize := masterGCM.NonceSize()
	if len(wrappedKey) < nonceSize {
		return nil, errors.New("wrapped key too short")
	}
	dataKey, err := masterGCM.Open(nil, wrappedKey[:nonceSize], wrappedKey[nonceSize:], nil)
	if err != nil {
		return nil, err
	}
	dataGCM, err := newGCM(dataKey)
	if err != nil {
		return nil, err
	}
	return dataGCM.Open(nil, nonce, ciphertext, nil)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// HashEquals is a constant-time comparison of two hex-encoded hashes.
func HashEquals(a string, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
