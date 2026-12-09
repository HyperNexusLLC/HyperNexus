package controlplane

import (
	"regexp"
	"sync/atomic"
)

// Secret redaction — the other half of the identity contract in memid.go.
//
// INVARIANT: every ID derivation in the stack runs over REDACTED plaintext.
// DeriveMemID hashes content; if one site derives over raw content and another
// over redacted content, the same memory mints two different ids and the
// cross-machine merge dedupe (concatenation + id collision drop, spec §5)
// silently duplicates. So redaction happens BEFORE derivation, everywhere.
//
// Two tiers, deliberately:
//
//   - STRONG shapes (RedactStrongSecrets) run at INGEST. These patterns
//     (AWS key ids, sk- tokens, GitHub tokens, bearer headers, PEM blocks,
//     Slack tokens) are near-zero false-positive: replacing them costs
//     nothing and keeps secrets out of the vault entirely.
//
//   - NAMED shapes (key=value fallback like `password = ...`) run only at
//     EXPORT and IMPORT trust boundaries (RedactSecrets). They match code
//     too (`apiKey = getEnv()`), so ingesting them redacted would corrupt
//     legitimate memories about code. Over-redacting the one artifact that
//     leaves the machine is the right trade; silently rewriting what the
//     user's vault remembers is not.
//
// HasNamedSecretShape lets ingest OBSERVE named-shape content without
// rewriting it (counter only) — the leak surface stays visible without
// damaging recall.

// secretShapeStrong: unambiguous credential shapes. Keep in sync with
// RedactSecrets' full tier (which is strong + named).
var secretShapeStrong = regexp.MustCompile(
	`(AKIA[0-9A-Z]{16})` + // AWS access key id
		`|(sk-[A-Za-z0-9_-]{20,})` + // OpenAI/Anthropic-style
		`|(gh[pousr]_[A-Za-z0-9]{20,})` + // GitHub tokens
		`|(?i)(bearer\s+[A-Za-z0-9._~+/=-]{20,})` + // bearer headers
		`|(-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z ]*PRIVATE KEY-----)` + // PEM
		`|(?i)(xox[baprs]-[A-Za-z0-9-]{10,})`, // Slack tokens
)

// secretShapeNamed: key=value fallback for named secrets. False-positives on
// code — EXPORT/IMPORT tier only (see the tier policy above).
var secretShapeNamed = regexp.MustCompile(
	`(?i)((?:api[_-]?key|apikey|access[_-]?token|auth[_-]?token|secret|password|passwd)["']?\s*[=:]\s*["']?[^\s"']{8,})`,
)

// RedactStrongSecrets strips unambiguous credential shapes (ingest tier).
// Policy: tokens are REPLACED, never merely flagged — a vault that "warns and
// stores" leaks anyway. Idempotent: redacting redacted text is a no-op.
func RedactStrongSecrets(content string) (string, bool) {
	out := secretShapeStrong.ReplaceAllString(content, "[REDACTED]")
	return out, out != content
}

// RedactSecrets strips credential shapes of BOTH tiers (export/import tier).
// The export file is the single most leak-prone artifact the stack produces
// (spec §4 rule 4): anything shaped like a credential leaves as [REDACTED],
// including code-like key=value lines the ingest tier deliberately preserves.
func RedactSecrets(content string) (string, bool) {
	out, _ := RedactStrongSecrets(content)
	out = secretShapeNamed.ReplaceAllString(out, "[REDACTED]")
	return out, out != content
}

// HasNamedSecretShape reports key=value shaped secrets WITHOUT rewriting —
// for ingest-side observability (see the tier policy above).
func HasNamedSecretShape(content string) bool {
	return secretShapeNamed.MatchString(content)
}

// namedSecretShapeDetections counts ingest-side observations of named-shape
// content that was preserved (not rewritten). Served by the httpapi runtime
// stats so the leak surface stays visible without a content rewrite.
var namedSecretShapeDetections atomic.Uint64

// ObserveNamedSecretShape bumps the detection counter and reports whether a
// named shape was present. Cheap enough to call on every ingest.
func ObserveNamedSecretShape(content string) bool {
	if !HasNamedSecretShape(content) {
		return false
	}
	namedSecretShapeDetections.Add(1)
	return true
}

// NamedSecretShapeDetections returns the observation count (never content).
func NamedSecretShapeDetections() uint64 {
	return namedSecretShapeDetections.Load()
}

// RedactForIngest is THE ingest entry point: strong-tier rewrite plus
// named-tier observation. Returns the content to store (strong-redacted) and
// whether anything was rewritten. Every write path should call this before
// DeriveMemID so identity and vault contents agree.
func RedactForIngest(content string) (string, bool) {
	ObserveNamedSecretShape(content)
	return RedactStrongSecrets(content)
}
