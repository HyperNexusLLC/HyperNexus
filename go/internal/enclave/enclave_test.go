package enclave

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestVault(t *testing.T) *Vault {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HYPERNEXUS_ENCLAVE_KEY", "")
	v, err := New(filepath.Join(dir, "test.db"), dir)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTenantRadialCoordinateDeterministic(t *testing.T) {
	a := CoordinateFor("tenant-alpha", 1)
	b := CoordinateFor("tenant-alpha", 1)
	if a != b {
		t.Fatalf("coordinate not deterministic: %+v vs %+v", a, b)
	}
	if a.Ring != 1 || a.Theta < 0 || a.Theta > 6.29 || a.Z < 0 || a.Z > 15 {
		t.Fatalf("coordinate out of range: %+v", a)
	}
	if RingForTier("core") != 0 || RingForTier("enterprise") != 1 || RingForTier("pro") != 2 || RingForTier("other") != 3 {
		t.Fatal("ring mapping wrong")
	}
}

func TestKeyLifecycleHashOnly(t *testing.T) {
	v := newTestVault(t)
	if _, err := v.CreateTenant("acme", "Acme", "enterprise"); err != nil {
		t.Fatal(err)
	}
	record, plaintext, err := v.IssueKey("acme", "ci", []string{"read"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(plaintext, "hn_key_") {
		t.Fatalf("unexpected key format: %s", plaintext)
	}
	if strings.Contains(record.Masked, plaintext[8:20]) {
		t.Fatal("masked key leaks plaintext")
	}

	got, err := v.ValidateKey(plaintext, "test")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != record.ID {
		t.Fatal("validated wrong key")
	}
	if _, err := v.ValidateKey("hn_key_wrong", "test"); err == nil {
		t.Fatal("wrong key validated")
	}
	if err := v.RevokeKey(record.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := v.ValidateKey(plaintext, "test"); err == nil {
		t.Fatal("revoked key validated")
	}
}

func TestSecretEnvelopeRoundtripAndIsolation(t *testing.T) {
	v := newTestVault(t)
	_, _ = v.CreateTenant("acme", "Acme", "enterprise")
	_, _ = v.CreateTenant("globex", "Globex", "pro")
	if _, err := v.PutSecret("acme", "db-uri", "postgres://secret"); err != nil {
		t.Fatal(err)
	}
	got, err := v.GetSecret("acme", "db-uri")
	if err != nil {
		t.Fatal(err)
	}
	if got != "postgres://secret" {
		t.Fatalf("secret roundtrip = %q", got)
	}
	if _, err := v.GetSecret("globex", "db-uri"); err == nil {
		t.Fatal("cross-tenant secret leak")
	}
	// Tamper-evidence: a second vault with a different master key (via a
	// different config dir) cannot decrypt the first vault's secrets.
	other, err := New(v.dbPath, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.GetSecret("acme", "db-uri"); err == nil {
		t.Fatal("wrong master key decrypted secret")
	}
}

func TestCapabilityCaveats(t *testing.T) {
	v := newTestVault(t)
	_, _ = v.CreateTenant("acme", "Acme", "core")
	capability, token, err := v.IssueCapability("acme", []string{"read"}, time.Hour, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.ValidateCapability(token, "read", "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := v.ValidateCapability(token, "write", "test"); err == nil {
		t.Fatal("capability exceeded its scope")
	}
	if _, err := v.ValidateCapability(token, "read", "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := v.ValidateCapability(token, "read", "test"); err == nil {
		t.Fatal("capability exceeded max uses")
	}
	if err := v.RevokeCapability(capability.ID); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteTenantRefusesLiveHoldings(t *testing.T) {
	v := newTestVault(t)
	_, _ = v.CreateTenant("acme", "Acme", "core")
	record, _, err := v.IssueKey("acme", "ci", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.DeleteTenant("acme"); err == nil {
		t.Fatal("deleted tenant with an active key")
	}
	if err := v.RevokeKey(record.ID); err != nil {
		t.Fatal(err)
	}
	if err := v.DeleteTenant("acme"); err != nil {
		t.Fatalf("delete after revoke failed: %v", err)
	}
	if err := v.DeleteTenant("acme"); err == nil {
		t.Fatal("deleted missing tenant without error")
	}
}

func TestLockoutAfterRepeatedFailures(t *testing.T) {
	v := newTestVault(t)
	_, _ = v.CreateTenant("acme", "Acme", "core")
	_, plaintext, err := v.IssueKey("acme", "ci", nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < lockoutThreshold; i++ {
		_, _ = v.ValidateKey("hn_key_wrong", "attacker")
	}
	if !v.Locked("attacker") {
		t.Fatal("source not locked after repeated failures")
	}
	if _, err := v.ValidateKey(plaintext, "attacker"); err == nil {
		t.Fatal("locked source validated with the correct key")
	}
	if _, err := v.ValidateKey(plaintext, "honest"); err != nil {
		t.Fatalf("unrelated source blocked: %v", err)
	}
}
