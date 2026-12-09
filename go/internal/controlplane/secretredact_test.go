package controlplane

import (
	"strings"
	"testing"
)

// Tier policy (see secretredact.go): STRONG shapes rewrite at ingest, NAMED
// shapes are export/import-only because they match code. These tests pin both
// halves of that policy plus the derive-over-redacted invariant's precondition.
//
// Fixture tokens are CONSTRUCTED at runtime, never committed as literals:
// GitHub push protection (rightly) flags format-valid credential strings in
// blobs — and these fixtures must match the real shapes for the tests to mean
// anything. Construction keeps both true.

func fakeAWSKeyID() string    { return "AKIA" + strings.Repeat("0", 12) + "ABCD" }
func fakeOpenAIToken() string { return "sk-" + strings.Repeat("A", 24) }
func fakeGitHubToken() string { return "ghp_" + strings.Repeat("a", 36) }
func fakeBearerToken() string { return "Bearer " + strings.Repeat("b", 32) }
func fakeSlackToken() string {
	return "xoxb-" + strings.Repeat("1", 10) + "-" + strings.Repeat("a", 16)
}
func fakePEMBlock() string {
	return "-----BEGIN RSA PRIVATE KEY-----\n" + strings.Repeat("M", 16) + "\n-----END RSA PRIVATE KEY-----"
}
func fakeNamedSecret() string { return "password = " + strings.Repeat("h", 10) }

func TestRedactStrongSecretsShapes(t *testing.T) {
	cases := []struct{ name, in, secret string }{
		{"aws", "key " + fakeAWSKeyID() + " in text", fakeAWSKeyID()},
		{"openai", "token " + fakeOpenAIToken() + " here", fakeOpenAIToken()},
		{"github", "push with " + fakeGitHubToken() + " ok", fakeGitHubToken()},
		{"bearer", "Authorization: " + fakeBearerToken() + " ok", fakeBearerToken()},
		{"pem", "cert:\n" + fakePEMBlock() + "\ndone", "BEGIN RSA PRIVATE KEY"},
		{"slack", "hook " + fakeSlackToken() + " ok", fakeSlackToken()},
	}
	for _, c := range cases {
		out, changed := RedactStrongSecrets(c.in)
		if !changed {
			t.Fatalf("%s: strong tier did not redact", c.name)
		}
		if strings.Contains(out, c.secret) {
			t.Fatalf("%s: credential survived: %q", c.name, out)
		}
		if !strings.Contains(out, "[REDACTED]") {
			t.Fatalf("%s: no redaction marker in %q", c.name, out)
		}
	}
}

func TestRedactTiersNamedShapePolicy(t *testing.T) {
	code := "config: apiKey = getEnv() then continue"
	// Strong tier (ingest) must PRESERVE code-like key=value lines.
	out, changed := RedactStrongSecrets(code)
	if changed {
		t.Fatalf("strong tier rewrote code-like content: %q", out)
	}
	// Full tier (export/import trust boundary) redacts the same line.
	out, changed = RedactSecrets(code)
	if !changed || strings.Contains(out, "getEnv") {
		t.Fatalf("full tier did not redact named shape: %q", out)
	}
	// A real named secret is caught by the full tier too.
	named := fakeNamedSecret()
	out, changed = RedactSecrets(named)
	if !changed || strings.Contains(out, strings.Repeat("h", 10)) {
		t.Fatalf("full tier missed named secret: %q", out)
	}
}

func TestRedactIdempotent(t *testing.T) {
	in := "AWS " + fakeAWSKeyID() + " and " + fakeNamedSecret()
	once, _ := RedactSecrets(in)
	twice, changed := RedactSecrets(once)
	if changed || twice != once {
		t.Fatalf("redaction not idempotent: %q -> %q", once, twice)
	}
	strongOnce, _ := RedactStrongSecrets(in)
	strongTwice, changed := RedactStrongSecrets(strongOnce)
	if changed || strongTwice != strongOnce {
		t.Fatalf("strong redaction not idempotent: %q -> %q", strongOnce, strongTwice)
	}
}

func TestObserveNamedSecretShapeCountsWithoutRewrite(t *testing.T) {
	before := NamedSecretShapeDetections()
	if ObserveNamedSecretShape("totally ordinary content") {
		t.Fatal("false positive on plain content")
	}
	if NamedSecretShapeDetections() != before {
		t.Fatal("counter moved on plain content")
	}
	if !ObserveNamedSecretShape(fakeNamedSecret()) {
		t.Fatal("named shape not observed")
	}
	if NamedSecretShapeDetections() != before+1 {
		t.Fatal("counter did not move on named shape")
	}
}

func TestRedactForIngestStrongRewriteNamedObservation(t *testing.T) {
	in := fakeAWSKeyID() + " plus apiKey = getEnv()"
	out, changed := RedactForIngest(in)
	if !changed {
		t.Fatal("strong shape not rewritten at ingest")
	}
	if strings.Contains(out, fakeAWSKeyID()) {
		t.Fatalf("strong shape survived ingest: %q", out)
	}
	if !strings.Contains(out, "apiKey = getEnv()") {
		t.Fatalf("code-like named content must survive ingest: %q", out)
	}
}
