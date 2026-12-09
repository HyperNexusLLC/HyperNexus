package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
)

// Portability seam — the API surface of MEMORY_PORTABILITY.md (2026-12-08).
//
// Contract-first: the six acceptance tests of spec §6 live in
// portability_test.go behind `//go:build portability` and run RED against the
// stubs below (`go test -tags portability ./internal/httpapi/ -run Portability`).
// The default suite stays green — the workspace norm — while the acceptance
// suite is an executable specification the implementation turns green one by
// one. The pure helpers here (re-key + redaction) are real from day one and
// pinned untagged in portability_pure_test.go.
//
// WHY A STUB AND NOT A SKIP: a skipped test hides the contract; a failing one
// names the gap. ErrNotImplemented is the honest state until spec §8.2-8.3.

// ErrNotImplemented marks spec-mandated surface that does not exist yet.
var ErrNotImplemented = errors.New("portability: not implemented (MEMORY_PORTABILITY.md §8)")

// ExportManifest is the first line of every hn-memory-export/1 file (spec §4).
type ExportManifest struct {
	Schema     string `json:"schema"` // "hn-memory-export/1"
	ExportedAt string `json:"exported_at"`
	Source     string `json:"source"`
	Counts     struct {
		Move int `json:"move"`
	} `json:"counts"`
	Redaction string `json:"redaction"` // "applied"
}

// ExportRecord is one memory per NDJSON line (spec §4). Note what is ABSENT by
// design: embeddings, heat, access times — all derive-and-rebuild (spec §3).
type ExportRecord struct {
	ID         string  `json:"id"`
	Kind       string  `json:"kind"`
	Category   string  `json:"category"`
	Tags       string  `json:"tags"`
	Content    string  `json:"content"`
	Importance float64 `json:"importance"`
	CreatedAt  string  `json:"created_at"`
	Origin     string  `json:"origin"` // ".memdb:<project>" | "vault"
}

// ImportResult reports what an import did. Double import must be a no-op
// (Skipped == everything, Inserted == 0) — spec §5.
type ImportResult struct {
	Inserted int `json:"inserted"`
	Skipped  int `json:"skipped"`
	Rejected int `json:"rejected"`
}

// ExportMemories writes the MOVE set (spec §3) as hn-memory-export/1 NDJSON.
// Stub: contract only. Implementation must (spec §4): re-key time-minted ids
// through exportRecordID, run RedactSecrets before serialization, and exclude
// every DERIVE/DISCARD class row.
func ExportMemories(ctx context.Context, db *sql.DB, source string) ([]byte, error) {
	return nil, ErrNotImplemented
}

// ImportMemories reads hn-memory-export/1 NDJSON into the vault. Stub:
// contract only. Implementation must (spec §5): INSERT OR IGNORE on the
// content-derived id, reject same-id-different-content files loudly (never
// pick a winner), import supersede links as links, and rebuild derived
// artifacts (embed batch + FTS for touched rows).
func ImportMemories(ctx context.Context, db *sql.DB, export []byte) (ImportResult, error) {
	return ImportResult{}, ErrNotImplemented
}

// timeMintedID matches the id shapes the write paths mint from the clock —
// exactly the ids spec §4 rule 1 requires re-keying at export. The shapes are
// load-bearing history: mem-add-<unixnano> (handleMemoryAdd), mem-<unixnano>
// (memorystore SystemNowUnixNano), memory-trace-* (harvester rows).
var timeMintedID = regexp.MustCompile(`^(mem-add-\d+|mem-\d+|memory-trace-.+)$`)

// exportRecordID implements spec §4 rule 1: time-minted ids are re-keyed
// through deriveMemID(content) so merge becomes concatenation + id collision
// drop (spec §5). Content-derived ids (deriveMemID's own mem-%016x output,
// .memdb ids) pass through untouched — they already ARE the content hash.
func exportRecordID(storedID, content string) string {
	if timeMintedID.MatchString(storedID) {
		return deriveMemID(content)
	}
	return storedID
}

// secretShape matches credential-shaped tokens. We match SHAPES, not names,
// plus a key=value fallback for named secrets — because the export file is the
// single most leak-prone artifact the stack produces (spec §4 rule 4).
var secretShape = regexp.MustCompile(
	`(AKIA[0-9A-Z]{16})` + // AWS access key id
		`|(sk-[A-Za-z0-9_-]{20,})` + // OpenAI/Anthropic-style
		`|(gh[pousr]_[A-Za-z0-9]{20,})` + // GitHub tokens
		`|(?i)(bearer\s+[A-Za-z0-9._~+/=-]{20,})` + // bearer headers
		`|(-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z ]*PRIVATE KEY-----)` + // PEM
		`|(?i)((?:api[_-]?key|apikey|access[_-]?token|auth[_-]?token|secret|password|passwd)["']?\s*[=:]\s*["']?[^\s"']{8,})`, // named
)

// RedactSecrets strips credential-shaped tokens from text. Real now (spec
// §6.5 pins it before Export exists). Policy: tokens are REPLACED, never
// merely flagged — an export that "warns and includes" leaks anyway.
func RedactSecrets(content string) (string, bool) {
	out := secretShape.ReplaceAllString(content, "[REDACTED]")
	return out, out != content
}

// ensure the spec's export vocabulary stays referenced from the seam docs
var _ = strings.TrimSpace
var _ = ExportManifest{Schema: "hn-memory-export/1"}
