package httpapi

import (
	"os"
	"path/filepath"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/database"
)

func TestMigrateLegacyAPIKeysHashAtRest(t *testing.T) {
	dir, err := os.MkdirTemp("", "legacy-keys-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	dbPath := filepath.Join(dir, "hypernexus.db")
	db, err := database.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE api_keys (uuid TEXT PRIMARY KEY, name TEXT NOT NULL, key TEXT NOT NULL UNIQUE, user_id TEXT, created_at INTEGER NOT NULL, is_active INTEGER NOT NULL DEFAULT 1)`); err != nil {
		t.Fatal(err)
	}
	plaintext := "hn_key-1234567890abcdef"
	if _, err := db.Exec(`INSERT INTO api_keys (uuid, name, key, created_at, is_active) VALUES ('key-1', 'legacy', ?, 1, 1)`, plaintext); err != nil {
		t.Fatal(err)
	}

	migrateLegacyAPIKeys(db)

	var storedKey, storedHash string
	if err := db.QueryRow(`SELECT key, key_hash FROM api_keys WHERE uuid = 'key-1'`).Scan(&storedKey, &storedHash); err != nil {
		t.Fatal(err)
	}
	if storedKey == plaintext {
		t.Fatal("plaintext key survived migration")
	}
	if storedHash != hashLegacyAPIKey(plaintext) {
		t.Fatalf("key_hash = %q, want sha256 of plaintext", storedHash)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM api_keys WHERE key_hash = ? AND is_active = 1`, hashLegacyAPIKey(plaintext)).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatal("hash validation would fail after migration")
	}

	// Idempotent: a second migration changes nothing.
	migrateLegacyAPIKeys(db)
	var again string
	if err := db.QueryRow(`SELECT key FROM api_keys WHERE uuid = 'key-1'`).Scan(&again); err != nil {
		t.Fatal(err)
	}
	if again != storedKey {
		t.Fatalf("second migration changed key: %q vs %q", again, storedKey)
	}
	_ = db.Close()
}

func TestNewLegacyAPIKeyPlaintextIsRandom(t *testing.T) {
	a := newLegacyAPIKeyPlaintext()
	b := newLegacyAPIKeyPlaintext()
	if a == b {
		t.Fatal("generated keys are predictable/identical")
	}
	if len(a) < 20 {
		t.Fatalf("generated key too short: %q", a)
	}
}
