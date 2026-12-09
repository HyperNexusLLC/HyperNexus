package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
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
		KG   int `json:"kg,omitempty"`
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
	// Subject carries the kg-* kinds' endpoints (additive, spec §3):
	// kg-entity Subject=name; kg-observation Subject=entity name (Content =
	// the observation, Category = the entity type); kg-relation Subject=from
	// (Content=to, Category=the relation). Empty for memory rows — files
	// written before the kinds existed are unaffected.
	Subject string `json:"subject,omitempty"`
}

// ImportResult reports what an import did. Double import must be a no-op
// (Skipped == everything, Inserted == 0) — spec §5.
type ImportResult struct {
	Inserted int `json:"inserted"`
	Skipped  int `json:"skipped"`
	// KGInserted counts kg-* rows actually committed through the
	// knowledge-graph store (additive kinds, spec §3) — separate from the
	// vault Inserted count. Re-import reports 0 (identity-keyed no-op).
	KGInserted int `json:"kg_inserted,omitempty"`
	Rejected   int `json:"rejected"`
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
		// Rule 4 BEFORE rule 1: IDs must derive over REDACTED content
		// (controlplane/secretredact.go invariant). The old order derived the
		// id from raw content and redacted after, so a secret-bearing row got
		// id = H(raw) while shipping content = redacted — cross-machine merge
		// dedupe compares ids and would keep both copies.
		r.Content, _ = RedactSecrets(r.Content)    // rule 4: gate BEFORE serialization
		r.ID = exportRecordID(r.Stored, r.Content) // rule 1: content-addressed ids only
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
	moveCount := len(recs)
	// Knowledge-graph rows ride the same file as additive kg-* kinds (spec
	// §3): without them "what moves between machines" leaves the graph
	// behind. Identity is the canonical tuple — content-addressed over
	// REDACTED values (rule 1 + the derive-over-redacted invariant) — so
	// merge stays concatenation + collision drop (spec §5): the kg_* UNIQUE
	// keys make re-import a row-level no-op.
	kgRecs, err := exportKGRecords(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("portability export kg: %w", err)
	}
	recs = append(recs, kgRecs...)
	sort.Slice(recs, func(i, j int) bool { return recs[i].ID < recs[j].ID })

	man := ExportManifest{
		Schema:     "hn-memory-export/1",
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		Source:     source,
		Redaction:  "applied",
	}
	man.Counts.Move = moveCount
	man.Counts.KG = len(kgRecs)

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

// exportKGRecords renders the knowledge-graph tables (memorystore/kg.go) as
// additive kg-* records. Redaction runs BEFORE id derivation (the
// derive-over-redacted invariant) at the FULL tier — an export file is a
// trust boundary for graph rows exactly as for memory rows. Identity strings
// use \x1f separators so field values cannot forge a different tuple.
// Round-trip fidelity note: TYPED entities round-trip exactly; untyped
// references bind by name on import (the same semantic the live store uses).
func exportKGRecords(ctx context.Context, db *sql.DB) ([]ExportRecord, error) {
	// A vault that never used the knowledge graph has no kg_* tables — that
	// is not an error, it is an empty graph. (Without this guard every plain
	// memory export would fail on "no such table" — caught when the first
	// draft broke the pre-existing round-trip suite.)
	var tables int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='kg_entities'`).Scan(&tables); err != nil || tables == 0 {
		return nil, nil
	}
	var out []ExportRecord

	ents, err := db.QueryContext(ctx, `SELECT name, entity_type FROM kg_entities ORDER BY name, entity_type`)
	if err != nil {
		return nil, err
	}
	for ents.Next() {
		var name, typ string
		if err := ents.Scan(&name, &typ); err != nil {
			ents.Close()
			return nil, err
		}
		name, _ = RedactSecrets(name)
		typ, _ = RedactSecrets(typ)
		out = append(out, ExportRecord{
			ID:       deriveMemID("kg-entity\x1f" + name + "\x1f" + typ),
			Kind:     "kg-entity",
			Subject:  name,
			Category: typ,
			Origin:   "knowledge-graph",
		})
	}
	ents.Close()

	obs, err := db.QueryContext(ctx, `SELECT e.name, e.entity_type, o.content
		FROM kg_observations o JOIN kg_entities e ON e.id = o.entity_id
		ORDER BY e.name, e.entity_type, o.content`)
	if err != nil {
		return nil, err
	}
	for obs.Next() {
		var name, typ, content string
		if err := obs.Scan(&name, &typ, &content); err != nil {
			obs.Close()
			return nil, err
		}
		name, _ = RedactSecrets(name)
		typ, _ = RedactSecrets(typ)
		content, _ = RedactSecrets(content)
		out = append(out, ExportRecord{
			ID:       deriveMemID("kg-observation\x1f" + name + "\x1f" + typ + "\x1f" + content),
			Kind:     "kg-observation",
			Subject:  name,
			Category: typ,
			Content:  content,
			Origin:   "knowledge-graph",
		})
	}
	obs.Close()

	rels, err := db.QueryContext(ctx, `SELECT f.name, t.name, r.relation
		FROM kg_relations r
		JOIN kg_entities f ON f.id = r.from_id
		JOIN kg_entities t ON t.id = r.to_id
		ORDER BY f.name, t.name, r.relation`)
	if err != nil {
		return nil, err
	}
	for rels.Next() {
		var from, to, typ string
		if err := rels.Scan(&from, &to, &typ); err != nil {
			rels.Close()
			return nil, err
		}
		from, _ = RedactSecrets(from)
		to, _ = RedactSecrets(to)
		typ, _ = RedactSecrets(typ)
		out = append(out, ExportRecord{
			ID:       deriveMemID("kg-relation\x1f" + from + "\x1f" + to + "\x1f" + typ),
			Kind:     "kg-relation",
			Subject:  from,
			Content:  to,
			Category: typ,
			Origin:   "knowledge-graph",
		})
	}
	rels.Close()
	return out, nil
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

	var kgRecs []ExportRecord
	for _, ln := range lines[1:] {
		if len(bytes.TrimSpace(ln)) == 0 {
			continue
		}
		var r ExportRecord
		if err := json.Unmarshal(ln, &r); err != nil {
			res.Rejected++ // unparseable line: refuse loudly, never half-import
			continue
		}
		// Trust boundary: foreign files may smuggle credentials. Full tier
		// (strong + named) matches the export gate so round-trips are
		// idempotent — already-redacted content is unchanged here.
		r.Content, _ = RedactSecrets(r.Content)
		r.Subject, _ = RedactSecrets(r.Subject) // kg endpoints ride in Subject
		// Additive kg-* kinds (spec §3) route to the KG commit path below —
		// identity-keyed upserts, so cross-machine merge is collision drop.
		switch r.Kind {
		case "kg-entity", "kg-observation", "kg-relation":
			kgRecs = append(kgRecs, r)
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

	// kg-* rows commit through the KG store (memorystore/kg.go): identity-
	// keyed INSERT OR IGNORE, so a double import is a row-level no-op and two
	// machines' exports concatenate without duplicates (spec §5).
	if len(kgRecs) > 0 {
		kg, err := memorystore.OpenKGStore(db)
		if err != nil {
			return res, fmt.Errorf("portability import kg: %w", err)
		}
		var ents []memorystore.KGEntity
		var obs []memorystore.KGObservation
		var rels []memorystore.KGRelation
		for _, r := range kgRecs {
			switch r.Kind {
			case "kg-entity":
				ents = append(ents, memorystore.KGEntity{Name: r.Subject, Type: r.Category})
			case "kg-observation":
				obs = append(obs, memorystore.KGObservation{Entity: r.Subject, Type: r.Category, Content: r.Content})
			case "kg-relation":
				rels = append(rels, memorystore.KGRelation{From: r.Subject, To: r.Content, Type: r.Category})
			}
		}
		n1, err := kg.AddEntities(ents)
		if err != nil {
			return res, fmt.Errorf("portability import kg entities: %w", err)
		}
		n2, err := kg.AddObservations(obs)
		if err != nil {
			return res, fmt.Errorf("portability import kg observations: %w", err)
		}
		n3, err := kg.AddRelations(rels)
		if err != nil {
			return res, fmt.Errorf("portability import kg relations: %w", err)
		}
		res.KGInserted += int(n1 + n2 + n3)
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

// RedactSecrets strips credential-shaped tokens from text (export/import
// tier: strong shapes + the named key=value fallback). Delegates to the
// canonical implementation in controlplane — one pattern set, one policy;
// ingest uses controlplane.RedactForIngest (strong tier only).
func RedactSecrets(content string) (string, bool) {
	return controlplane.RedactSecrets(content)
}
