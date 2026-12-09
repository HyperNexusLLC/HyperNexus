package httpapi

import (
	"strings"
	"testing"
)

// Pure contract pins for the portability seam — these run in the DEFAULT
// suite (no build tag) because they are real, shipped logic. The six spec §6
// acceptance tests live behind `//go:build portability` in portability_test.go.

func TestExportRecordID_RekeysTimeMinted(t *testing.T) {
	content := "same content must merge across machines"
	want := deriveMemID(content)

	// Every clock-minted shape the write paths have used gets re-keyed.
	for _, minted := range []string{
		"mem-add-1796757809709873600", // handleMemoryAdd
		"mem-1796757809707873100",     // memorystore SystemNowUnixNano
		"memory-trace-abc123",         // harvester rows
	} {
		if got := exportRecordID(minted, content); got != want {
			t.Fatalf("exportRecordID(%q) = %q, want content-derived %q", minted, got, want)
		}
	}

	// Content-derived ids pass through: they already ARE the content hash.
	if got := exportRecordID(want, content); got != want {
		t.Fatalf("content-derived id must pass through, got %q", got)
	}
	// Unknown id shapes pass through (spec §4 rule 1 only re-keys clock mints).
	if got := exportRecordID("fact-abc", "x"); got != "fact-abc" {
		t.Fatalf("non-minted id must pass through, got %q", got)
	}
}

func TestRedactSecrets_Gates(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		wantLeak string
	}{
		{"openai", "key is sk-abc123def456ghi789jkl012mno345pqr", "sk-abc123def456ghi789jkl012mno345pqr"},
		{"aws", "id AKIAIOSFODNN7EXAMPLE leaked", "AKIAIOSFODNN7EXAMPLE"},
		{"github", "token ghp_abcdefghijklmnopqrstuvwxyz0123456789", "ghp_abcdefghijklmnopqrstuvwxyz0123456789"},
		{"named", `api_key = "hunter2hunter2"`, "hunter2hunter2"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, changed := RedactSecrets(c.in)
			if !changed {
				t.Fatalf("secret shape not detected in %q", c.in)
			}
			if out == c.in || strings.Contains(out, c.wantLeak) {
				t.Fatalf("token leaked into output: %q", out)
			}
		})
	}

	// Ordinary prose must pass through untouched — the gate is not a shredder.
	plain := "the weather in detroit is fine; password policies vary by org"
	out, _ := RedactSecrets(plain)
	if out != plain {
		t.Fatalf("plain prose mangled: %q", out)
	}
}
