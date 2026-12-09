//go:build portability

package httpapi

// The six acceptance tests of MEMORY_PORTABILITY.md §6 — the executable
// specification for hn-memory-export/1. They run RED against the seam stubs
// (portability.go) and turn green as spec §8.2-8.3 lands. Run with:
//
//	go test -tags portability ./internal/httpapi/ -run Portability -v
//
// The build tag keeps the DEFAULT suite green (workspace norm) without
// skipping the contract: `go test` stays honest about shipped code, `-tags
// portability` is honest about the spec.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/memorystore"
)

func portabilitySeed(t *testing.T) *memorystore.VectorStore {
	t.Helper()
	vs, err := memorystore.NewVectorStore(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatalf("NewVectorStore: %v", err)
	}
	t.Cleanup(func() { _ = vs.Close() })
	return vs
}

func seedMoveRow(t *testing.T, vs *memorystore.VectorStore, id, content string) {
	t.Helper()
	if err := vs.Commit(context.Background(), controlplane.L2VaultRecord{
		ID: id, Type: controlplane.MemoryType("working"), Kind: "fact", Content: content,
	}); err != nil {
		t.Fatalf("Commit %s: %v", id, err)
	}
}

func parseExport(t *testing.T, data []byte) (ExportManifest, []ExportRecord) {
	t.Helper()
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(lines) < 1 {
		t.Fatalf("empty export")
	}
	var m ExportManifest
	if err := json.Unmarshal(lines[0], &m); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	var recs []ExportRecord
	for _, ln := range lines[1:] {
		var r ExportRecord
		if err := json.Unmarshal(ln, &r); err != nil {
			t.Fatalf("record: %v", err)
		}
		recs = append(recs, r)
	}
	return m, recs
}

// §6.1 Round-trip: export -> import into an empty instance -> the search
// surface answers the same thing for probe queries.
func TestPortability_RoundTrip(t *testing.T) {
	src := portabilitySeed(t)
	seedMoveRow(t, src, "p1", "detroit jazz festival lineup")
	seedMoveRow(t, src, "p2", "detroit lions schedule notes")
	seedMoveRow(t, src, "p3", "portland trail loop mapping")
	seedMoveRow(t, src, "mem-add-1796757809709873600", "detroit weather memory")

	data, err := ExportMemories(context.Background(), src.DB(), "test-src")
	if err != nil {
		t.Fatalf("ExportMemories: %v", err)
	}

	dst := portabilitySeed(t)
	if _, err := ImportMemories(context.Background(), dst.DB(), data); err != nil {
		t.Fatalf("ImportMemories: %v", err)
	}

	for _, probe := range []string{"detroit", "portland"} {
		want := ftsIDs(t, src.DB(), probe)
		got := ftsIDs(t, dst.DB(), probe)
		if strings.Join(want, ",") != strings.Join(got, ",") {
			t.Fatalf("probe %q: src=%v dst=%v", probe, want, got)
		}
	}
}

// §6.2 Idempotence: importing twice is a byte-level no-op.
func TestPortability_ImportIdempotent(t *testing.T) {
	src := portabilitySeed(t)
	seedMoveRow(t, src, "p1", "idempotence content one")
	data, err := ExportMemories(context.Background(), src.DB(), "s")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	dst := portabilitySeed(t)
	first, err := ImportMemories(context.Background(), dst.DB(), data)
	if err != nil {
		t.Fatalf("import 1: %v", err)
	}
	second, err := ImportMemories(context.Background(), dst.DB(), data)
	if err != nil {
		t.Fatalf("import 2: %v", err)
	}
	if second.Inserted != 0 || first.Inserted == 0 {
		t.Fatalf("second import must insert nothing: first=%+v second=%+v", first, second)
	}
	if countRows(t, dst.DB(), "l2_vault") != int64(first.Inserted) {
		t.Fatalf("row count drifted after double import")
	}
}

// §6.3 Merge: two exports with intentional overlap merge to the UNION with
// zero duplicate contents — concatenation + id-collision drop (spec §5).
func TestPortability_MergeUnionNoDuplicates(t *testing.T) {
	a := portabilitySeed(t)
	seedMoveRow(t, a, "a1", "shared fact alpha")
	seedMoveRow(t, a, "a2", "shared fact beta")
	seedMoveRow(t, a, "a3", "unique to a gamma")
	b := portabilitySeed(t)
	seedMoveRow(t, b, "b1", "shared fact alpha") // 33% overlap
	seedMoveRow(t, b, "b2", "unique to b delta")
	seedMoveRow(t, b, "b3", "unique to b epsilon")

	dataA, err := ExportMemories(context.Background(), a.DB(), "a")
	if err != nil {
		t.Fatalf("export a: %v", err)
	}
	dataB, err := ExportMemories(context.Background(), b.DB(), "b")
	if err != nil {
		t.Fatalf("export b: %v", err)
	}

	c := portabilitySeed(t)
	if _, err := ImportMemories(context.Background(), c.DB(), dataA); err != nil {
		t.Fatalf("import a: %v", err)
	}
	if _, err := ImportMemories(context.Background(), c.DB(), dataB); err != nil {
		t.Fatalf("import b: %v", err)
	}

	if n := countRows(t, c.DB(), "l2_vault"); n != 5 {
		t.Fatalf("merged union = %d rows, want 5 (|A∪B|)", n)
	}
	dupes := countRowsWhere(t, c.DB(), "SELECT COUNT(*) FROM (SELECT content FROM l2_vault GROUP BY content HAVING COUNT(*) > 1)")
	if dupes != 0 {
		t.Fatalf("%d duplicate contents survived the merge", dupes)
	}
}

// §6.4 Re-key safety: a time-minted id exports under its content-derived id
// and re-imports idempotently.
func TestPortability_RekeyTimeMinted(t *testing.T) {
	src := portabilitySeed(t)
	content := "rekey target content"
	seedMoveRow(t, src, "mem-add-1796757809709873600", content)

	data, err := ExportMemories(context.Background(), src.DB(), "s")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	_, recs := parseExport(t, data)
	found := false
	for _, r := range recs {
		if r.Content == content {
			found = true
			if want := deriveMemID(content); r.ID != want {
				t.Fatalf("re-key: id=%q want %q", r.ID, want)
			}
		}
	}
	if !found {
		t.Fatalf("time-minted row missing from export")
	}
}

// §6.5 Redaction gate: a secret-shaped token must not survive into the bytes.
func TestPortability_RedactionGate(t *testing.T) {
	leak := "sk-abcdef0123456789ghijklmnopqrstuv"
	src := portabilitySeed(t)
	seedMoveRow(t, src, "p1", "note to self: rotate "+leak+" later")

	data, err := ExportMemories(context.Background(), src.DB(), "s")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if bytes.Contains(data, []byte(leak)) {
		t.Fatalf("secret token leaked into export bytes")
	}
}

// §6.6 Derived rebuild: every moved row is embedded after import — no silent
// unembedded gaps (the 369-row gap TODO's acceptance).
func TestPortability_DerivedRebuild(t *testing.T) {
	src := portabilitySeed(t)
	seedMoveRow(t, src, "p1", "derived rebuild one")
	seedMoveRow(t, src, "p2", "derived rebuild two")
	data, err := ExportMemories(context.Background(), src.DB(), "s")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	dst := portabilitySeed(t)
	res, err := ImportMemories(context.Background(), dst.DB(), data)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	embedded := countRows(t, dst.DB(), "vec_l2_vault")
	if embedded != int64(res.Inserted) {
		t.Fatalf("vec rows=%d, moved=%d — derived rebuild left gaps", embedded, res.Inserted)
	}
}

func ftsIDs(t *testing.T, db *sql.DB, probe string) []string {
	t.Helper()
	rows, err := db.Query(`SELECT id FROM l2_vault_fts WHERE content MATCH ? ORDER BY id`, probe)
	if err != nil {
		t.Fatalf("fts query: %v", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

func countRows(t *testing.T, db *sql.DB, table string) int64 {
	t.Helper()
	return countRowsWhere(t, db, `SELECT COUNT(*) FROM `+table)
}

func countRowsWhere(t *testing.T, db *sql.DB, q string) int64 {
	t.Helper()
	var n int64
	if err := db.QueryRow(q).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

// §6.1 + §5 with SECRET content — the latent order bug regression: the
// export loop used to derive the id from RAW content and redact after, so a
// secret-bearing row shipped id=H(raw) alongside content=redacted. Merge
// dedupe (concatenation + id collision drop, §5) compares those ids, so the
// same memory from two machines landed as two rows. The invariant
// (controlplane/secretredact.go): every id derives over REDACTED content.
func TestPortability_RoundTrip_SecretContent(t *testing.T) {
	// Constructed, never literal (GitHub push protection flags format-valid
	// credential strings in blobs; the fixture must still match the shape).
	awsID := "AKIA" + strings.Repeat("0", 12) + "ABCD"
	secret := "deploy key " + awsID + " rotated today"
	redacted := "deploy key [REDACTED] rotated today"

	src := portabilitySeed(t)
	seedMoveRow(t, src, "mem-add-1796757809709873600", secret)

	data, err := ExportMemories(context.Background(), src.DB(), "test-src")
	if err != nil {
		t.Fatalf("ExportMemories: %v", err)
	}
	_, recs := parseExport(t, data)
	if len(recs) != 1 {
		t.Fatalf("want 1 record, got %d", len(recs))
	}
	r := recs[0]
	if strings.Contains(string(data), awsID) {
		t.Fatalf("export leaked the credential: %s", data)
	}
	if r.Content != redacted {
		t.Fatalf("exported content = %q, want %q", r.Content, redacted)
	}
	// THE pin: the derived id must be the redacted content's id.
	if want := deriveMemID(redacted); r.ID != want {
		t.Fatalf("exported id = %s, want deriveMemID(redacted) = %s (derived over raw?)", r.ID, want)
	}

	dst := portabilitySeed(t)
	res, err := ImportMemories(context.Background(), dst.DB(), data)
	if err != nil {
		t.Fatalf("ImportMemories: %v", err)
	}
	if res.Inserted != 1 {
		t.Fatalf("imported %d, want 1 (%+v)", res.Inserted, res)
	}

	// Re-export from the second machine: same derived id (merge dedupe key).
	data2, err := ExportMemories(context.Background(), dst.DB(), "test-dst")
	if err != nil {
		t.Fatalf("re-export: %v", err)
	}
	_, recs2 := parseExport(t, data2)
	if len(recs2) != 1 || recs2[0].ID != r.ID {
		t.Fatalf("re-export derived id %v != %s — merge dedupe would fork", recs2, r.ID)
	}
}

// KG rows ride the export as additive kg-* kinds — without them "what moves
// between machines" would leave the knowledge graph behind. Contract:
// content-addressed ids derived over REDACTED values (rule 1 + the derive-
// over-redacted invariant), row-level no-op on re-import, and cross-machine
// merge = concatenation + collision drop through the kg_* UNIQUE keys.
func TestPortability_RoundTrip_KnowledgeGraph(t *testing.T) {
	src := portabilitySeed(t)
	kg, err := memorystore.OpenKGStore(src.DB())
	if err != nil {
		t.Fatalf("open kg: %v", err)
	}
	if _, err := kg.AddEntities([]memorystore.KGEntity{
		{Name: "grace-hopper", Type: "person"},
		{Name: "cobol", Type: "concept"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := kg.AddObservations([]memorystore.KGObservation{
		{Entity: "grace-hopper", Type: "person", Content: "invented the first compiler"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := kg.AddRelations([]memorystore.KGRelation{
		{From: "grace-hopper", To: "cobol", Type: "authored"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := src.DB().Exec(`INSERT INTO l2_vault (id, session_id, memory_type, memory_kind, category, tags, content, importance, created_at)
		VALUES ('p1', 'seed', 'long_term', 'fact', 'people', 'kg', 'kg portability is the travel story', 0.60, '2026-12-09 12:00:00')`); err != nil {
		t.Fatalf("seed memory: %v", err)
	}

	data, err := ExportMemories(context.Background(), src.DB(), "kg-src")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	man, recs := parseExport(t, data)
	if man.Counts.Move != 1 || man.Counts.KG != 4 {
		t.Fatalf("manifest counts: move=%d kg=%d, want 1/4", man.Counts.Move, man.Counts.KG)
	}
	var kgSeen int
	for _, r := range recs {
		switch r.Kind {
		case "kg-entity", "kg-observation", "kg-relation":
			kgSeen++
			if !strings.HasPrefix(r.ID, "mem-") {
				t.Errorf("%s id not content-addressed: %q", r.Kind, r.ID)
			}
			if r.Subject == "" {
				t.Errorf("%s record missing subject: %+v", r.Kind, r)
			}
		}
	}
	if kgSeen != 4 {
		t.Fatalf("kg records in file: %d, want 4", kgSeen)
	}

	dst := portabilitySeed(t)
	res, err := ImportMemories(context.Background(), dst.DB(), data)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if res.Inserted != 1 || res.KGInserted != 4 {
		t.Fatalf("import: inserted=%d kg=%d, want 1/4", res.Inserted, res.KGInserted)
	}

	dkg, err := memorystore.OpenKGStore(dst.DB())
	if err != nil {
		t.Fatal(err)
	}
	if ent, rel, obs, err := dkg.Stats(); err != nil || ent != 2 || rel != 1 || obs != 1 {
		t.Fatalf("dst kg stats: %d/%d/%d err=%v, want 2/1/1", ent, rel, obs, err)
	}
	if nodes, edges, err := dkg.Graph("grace-hopper", 2); err != nil || len(nodes) != 2 || len(edges) != 1 {
		t.Fatalf("dst graph: nodes=%d edges=%d err=%v, want 2/1", len(nodes), len(edges), err)
	}

	// Re-import is a row-level no-op everywhere (spec §5).
	res2, err := ImportMemories(context.Background(), dst.DB(), data)
	if err != nil {
		t.Fatalf("re-import: %v", err)
	}
	if res2.Inserted != 0 || res2.KGInserted != 0 || res2.Skipped != 1 {
		t.Fatalf("re-import: %+v, want full no-op", res2)
	}

	// Cross-machine merge: the overlapping entity collides, novel rows arrive.
	dst2 := portabilitySeed(t)
	d2, err := memorystore.OpenKGStore(dst2.DB())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d2.AddEntities([]memorystore.KGEntity{
		{Name: "grace-hopper", Type: "person"}, // overlap: collision drop
		{Name: "alan-turing", Type: "person"},  // novel row
	}); err != nil {
		t.Fatal(err)
	}
	res3, err := ImportMemories(context.Background(), dst2.DB(), data)
	if err != nil {
		t.Fatalf("merge import: %v", err)
	}
	if res3.KGInserted != 3 {
		t.Fatalf("merge: kg=%d, want 3 (entity collision drops)", res3.KGInserted)
	}
	if ent, _, _, err := d2.Stats(); err != nil || ent != 3 {
		t.Fatalf("merge entities: %d err=%v, want 3 (grace+alan+cobol)", ent, err)
	}
}
