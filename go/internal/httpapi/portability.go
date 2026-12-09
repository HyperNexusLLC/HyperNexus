package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/memorystore"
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
	ID string `json:"id"`
	// Stored carries the pre-re-key vault id. Rule 1 (spec §4) re-keys
	// time-minted ids to content-derived ones — the MERGE identity — but §6.1
	// pins round-trip id parity (the search surface must answer id-for-id
	// after import), so the file must also carry the RESTORE identity.
	Stored     string  `json:"stored,omitempty"`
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

// moveKinds is the spec §3 MOVE whitelist: the durable human-curated set.
// "superseded" rides along because §5 imports supersede relations as links —
// dropping the link carrier would silently dissolve the pair.
var moveKinds = map[string]bool{
	"fact": true, "decision": true, "convention": true,
	"insight": true, "correction": true, "gotcha": true,
	"superseded": true,
}

// isMoveRow applies the spec §3 export filter: curated kinds plus every
// .memdb row (provenance-marked in source_url by the .memdb contract). The
// DISCARD classes (memory-trace-* ids, scratchpad, turn captures) fall
// outside this whitelist by construction.
func isMoveRow(kind, sourceURL string) bool {
	return moveKinds[kind] || strings.HasPrefix(sourceURL, ".memdb:")
}

// ExportMemories writes the MOVE set (spec §3) as hn-memory-export/1 NDJSON:
// manifest line first, then one record per line sorted by exported id
// (spec §4). Re-keys time-minted ids through exportRecordID (rule 1) and runs
// RedactSecrets before serialization (rule 4) — the export file is the single
// most leak-prone artifact the stack produces.
func ExportMemories(ctx context.Context, db *sql.DB, source string) ([]byte, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, memory_kind, category, COALESCE(tags, ''), COALESCE(source_url, ''),
		       content, importance, created_at
		FROM l2_vault ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("portability export: %w", err)
	}
	defer rows.Close()

	var recs []ExportRecord
	for rows.Next() {
		var r ExportRecord
		var sourceURL, storedAt string
		if err := rows.Scan(&r.Stored, &r.Kind, &r.Category, &r.Tags, &sourceURL,
			&r.Content, &r.Importance, &storedAt); err != nil {
			return nil, fmt.Errorf("portability export scan: %w", err)
		}
		if !isMoveRow(r.Kind, sourceURL) {
			continue // DERIVE/DISCARD classes never reach the file
		}
		r.ID = exportRecordID(r.Stored, r.Content) // rule 1: content-addressed ids only
		r.Content, _ = RedactSecrets(r.Content)    // rule 4: gate BEFORE serialization
		if strings.HasPrefix(sourceURL, ".memdb:") {
			r.Origin = sourceURL // provenance without binding the file to a project
		} else {
			r.Origin = "vault"
		}
		r.CreatedAt = storedAt
		if t, err := time.Parse("2006-01-02 15:04:05", storedAt); err == nil {
			r.CreatedAt = t.UTC().Format(time.RFC3339) // spec §4 wire format
		}
		recs = append(recs, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("portability export rows: %w", err)
	}
	sort.Slice(recs, func(i, j int) bool { return recs[i].ID < recs[j].ID })

	man := ExportManifest{
		Schema:     "hn-memory-export/1",
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		Source:     source,
		Redaction:  "applied",
	}
	man.Counts.Move = len(recs)

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf) // Encode appends '\n' — NDJSON-native
	if err := enc.Encode(man); err != nil {
		return nil, fmt.Errorf("portability export manifest: %w", err)
	}
	for _, r := range recs {
		if err := enc.Encode(r); err != nil {
			return nil, fmt.Errorf("portability export record: %w", err)
		}
	}
	return buf.Bytes(), nil
}

// ImportMemories reads hn-memory-export/1 NDJSON into the vault (spec §5).
// Merge semantics, per record, in order:
//   - id exists, same content  -> Skipped (byte-level no-op on re-import)
//   - id exists, other content -> Rejected (malformed export; never pick a
//     winner — spec §5)
//   - content already present  -> Skipped (cross-machine merge is
//     concatenation + collision drop)
//   - otherwise                -> insert + synchronous derived rebuild
//
// FTS needs no write here: l2_vault_fts is trigger-maintained from l2_vault.
// The vec row is written synchronously so §6.6 holds with zero gaps (the
// 369-row gap class is exactly rows that shipped without this step).
func ImportMemories(ctx context.Context, db *sql.DB, export []byte) (ImportResult, error) {
	var res ImportResult
	lines := bytes.Split(bytes.TrimSpace(export), []byte("\n"))
	if len(lines) == 0 || len(bytes.TrimSpace(lines[0])) == 0 {
		return res, fmt.Errorf("portability import: empty export")
	}
	var man ExportManifest
	if err := json.Unmarshal(lines[0], &man); err != nil {
		return res, fmt.Errorf("portability import manifest: %w", err)
	}
	if man.Schema != "hn-memory-export/1" {
		return res, fmt.Errorf("portability import: unknown schema %q", man.Schema)
	}

	for _, ln := range lines[1:] {
		if len(bytes.TrimSpace(ln)) == 0 {
			continue
		}
		var r ExportRecord
		if err := json.Unmarshal(ln, &r); err != nil {
			res.Rejected++ // unparseable line: refuse loudly, never half-import
			continue
		}
		// Restore identity: stored id when present (round-trip parity, §6.1),
		// else the content-derived id the file carries (§5).
		target := r.Stored
		if target == "" {
			target = r.ID
		}
		if target == "" || r.Content == "" {
			res.Rejected++
			continue
		}

		var existing string
		err := db.QueryRowContext(ctx, `SELECT content FROM l2_vault WHERE id = ?`, target).Scan(&existing)
		switch {
		case err == nil && existing == r.Content:
			res.Skipped++
			continue
		case err == nil:
			res.Rejected++ // same id, different content: malformed file
			continue
		case err != sql.ErrNoRows:
			return res, fmt.Errorf("portability import lookup: %w", err)
		}

		var dup int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM l2_vault WHERE content = ?`, r.Content).Scan(&dup); err != nil {
			return res, fmt.Errorf("portability import dedup: %w", err)
		}
		if dup > 0 {
			res.Skipped++
			continue
		}

		kind := r.Kind
		if kind == "" {
			kind = "fact"
		}
		var sourceURL string
		if strings.HasPrefix(r.Origin, ".memdb:") {
			sourceURL = r.Origin // provenance round-trips through source_url
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO l2_vault (id, session_id, memory_type, memory_kind, category, tags, source_url, content, importance, created_at)
			VALUES (?, 'portability-import', 'long_term', ?, ?, ?, ?, ?, ?, ?)`,
			target, kind, r.Category, r.Tags, sourceURL, r.Content, r.Importance, r.CreatedAt); err != nil {
			return res, fmt.Errorf("portability import insert: %w", err)
		}
		if _, err := db.ExecContext(ctx,
			`INSERT INTO vec_l2_vault (id, embedding) VALUES (?, ?)`,
			target, memorystore.DerivedVecBlob(r.Content)); err != nil {
			return res, fmt.Errorf("portability import derived rebuild: %w", err)
		}
		res.Inserted++
	}
	return res, nil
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

