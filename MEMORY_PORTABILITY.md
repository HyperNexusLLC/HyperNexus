# Memory-Stack Portability Spec (2026-12-08)

Status: **SPEC — first deliverable of the memory-first pivot.** Companion to
the pivot backlog in `TODO.md` (2026-12-08 entries). No implementation lands
against this spec until the acceptance tests in §6 are written first.

## 1. Why this exists

The memory stack grew three separate persistence surfaces plus a harvester,
each writing on its own schedule. Nothing today answers: *if this machine
dies, what memory survives, and how does it come back?* This spec defines
exactly what moves, what is derived, and how two machines' memories merge.

## 2. Surface inventory (ground truth, verified 2026-12-08)

| Surface | Path | Portable today? | Contents |
| --- | --- | --- | --- |
| Vault | `~/.hypernexus/memory.db` | **No** | `l2_vault` (~65k rows), `vec_l2_vault` (embeddings), `l2_vault_fts` (FTS5), `l2_relations`, supersede tags |
| Cold archive | `~/.hypernexus/l3_cold_archive.db` | **No** | Bury-orphaned / dream-cycle history |
| File store | `~/.hypernexus/memory.json` | **No** | `memorystore.Manager` records (`mem-<unixnano>` ids) |
| Project memdb | `<project>/.memdb` | **Yes — via git** | Curated per-project memories; ids now content-derived (`deriveMemID`, FNV-1a → `mem-%016x`) so re-import is idempotent |
| Harvester rows | inside `memory.db` | **No** | `mem-add-<unixnano>` / `memory-trace-*` turn captures (known 2-3-rows-per-fact duplication — see TODO ingest-side idempotency) |

## 3. Move / derive / discard policy

- **MOVE (the export set):** human-curated and decision-class rows:
  `kind ∈ {fact, decision, convention, insight, correction, gotcha}` plus all
  `.memdb` rows. These are the durable understanding.
- **DERIVE (rebuildable, never exported):** embeddings (`vec_l2_vault`), FTS
  index, heat scores, `last_accessed_at`, WAL/checkpoint state. Embeddings are
  re-derivable through the existing embedder seam (`ANGELAGENT_EMBEDDER`);
  exporting them would couple the format to the model version for zero gain.
- **DISCARD (session residue):** `memory-trace-*` rows, scratchpad, turn
  captures. The harvester's job is to promote the durable subset into MOVE;
  today it does not — that is the ingest-side TODO and the real blocker to a
  *small* portable set.

### Knowledge-graph rows (added 2026-12-09)

The knowledge-graph layer (`kg_entities` / `kg_observations` /
`kg_relations`, one file with the vault) **moves** with everything else, as
additive record kinds — `kg-entity`, `kg-observation`, `kg-relation` — in the
same NDJSON stream. Identity is the canonical tuple (entity `name`+`type`;
observation `entity`+`type`+`content`; relation `from`+`to`+`type`),
content-addressed through `deriveMemID` over REDACTED values, so merge is
concatenation + collision drop exactly like memories: the `kg_*` UNIQUE keys
make re-import a row-level no-op. A vault that never used the graph has no
`kg_*` tables and exports as before (an empty graph is not an error).

## 4. Export format: `hn-memory-export` NDJSON + manifest

One memory per line, UTF-8, LF, sorted by id; first line is the manifest.

```jsonc
{"schema":"hn-memory-export/1","exported_at":"2026-12-08T21:00:00Z","source":"machine-a","counts":{"move":1234},"redaction":"applied"}
{"id":"mem-5e625dbb185ea9be","kind":"fact","category":"pattern","tags":["project:AngelAgent"],"content":"...","importance":0.6,"created_at":"2026-12-08T19:23:29Z","origin":".memdb:AngelAgent"}
```

Rules:

1. **Content-addressed ids only.** Rows with time-minted ids (`mem-add-*`,
   `mem-<unixnano>`) are re-keyed through `deriveMemID(content)` at export
   time. This is the single decision that makes merging trivial (§5) and
   makes the `.memdb` idempotence guarantee apply vault-wide.
2. **No embeddings, no heat, no access times** (§3 DERIVE).
3. **`origin`** keeps provenance (`.memdb:<project>` / `vault`) without
   making the file project-bound.
4. **Redaction gate runs before serialization** (see §6.5) — the export file
   is the single most leak-prone artifact the stack produces. Policy
   (`controlplane/secretredact.go`, 2026-12-09): STRONG credential shapes
   (AWS/sk-/GitHub/bearer/PEM/Slack) are stripped at INGEST as well, and
   every id derives over REDACTED content — the **derive-over-redacted
   invariant**. The old export order derived ids from raw content and
   redacted after, so secret rows forked merge dedupe across machines
   (H(raw) vs H(redacted)); `TestPortability_RoundTrip_SecretContent` pins
   the fix. NAMED key=value shapes (`password = ...`) are export/import-
   only — they match code (`apiKey = getEnv()`), so ingest preserves them
   (observation counter only) and the trust boundaries redact.

### Additive fields for kg records (2026-12-09)

`ExportRecord` gains `subject` (omitempty — pre-existing files are
unaffected):

| kind | `subject` | `content` | `category` |
|---|---|---|---|
| `kg-entity` | entity name | — | entity type |
| `kg-observation` | entity name | observation text | entity type |
| `kg-relation` | `from` name | `to` name | relation type |

`counts` gains `kg`; `ImportResult` gains `kg_inserted`. Old importers
reading a new file see unknown kinds and reject those lines (loud, not
silent); new importers read old files unchanged. Typed entities round-trip
exactly; untyped references bind by name on import — the same semantic the
live store uses.

## 5. Import & merge semantics

- Import = `INSERT OR IGNORE` on the content-derived id + regenerate derived
  artifacts (embed batch via the embedder seam, FTS rebuild for the touched
  rows). **Double import must be a byte-level no-op** — same acceptance test
  shape as `TestDeriveMemID_Stable`.
- **Cross-machine merge = concatenation + id collision drop.** Because ids
  are content-derived, two machines holding the same fact produce the same
  id; different facts never collide. No sync daemon, no CRDTs, no clocks.
- **Supersede relations** (`memory_kind='superseded'`, `superseded-by:` tag)
  are imported as *links*, not as re-ordering: if both sides of a supersede
  pair are present the relation holds; if only the superseded row arrives, it
  imports as a normal row (honest loss — we do not invent the winner).
- **Conflicts of same-id-different-content cannot occur** by construction
  (the id IS the content hash). An export containing one is malformed and
  the importer must reject it loudly, not pick a winner.

## 6. Acceptance tests (write these BEFORE the implementation)

1. **Round-trip:** export vault-curated rows → import into an empty instance
   → keyword + semantic search return the same top-k for N probe queries.
2. **Idempotence:** import twice → row count identical, second import no-op.
3. **Merge:** two exports with an intentional 30% content overlap → merged
   import has `|A∪B|` rows and zero duplicate contents (GROUP BY content
   HAVING COUNT(*)>1 returns empty).
4. **Re-key safety:** a vault row with a time-minted id exports under its
   `deriveMemID` id and re-imports idempotently.
5. **Redaction gate:** a fixture row containing a secret-shaped token
   (API-key regex) must either block the export or be redacted per policy —
   and the test asserts the token string is absent from the file bytes.
6. **Derived rebuild:** after import, `vec_l2_vault` row count for moved ids
   equals the moved-row count (no silent unembedded gaps — ties to the
   369-row gap TODO).

## 7. Non-goals (this iteration)

- Live sync between machines (export/import is batch; a daemon is a later
  decision built on the same content-addressed core).
- Compressing the 65k-row vault into the portable set — the harvester
  promotion policy is its own work item (ingest-side idempotency TODO first).
- Encrypting the export at rest — the redaction gate (§6.5) is the minimum
  bar for v1; `age`-style encryption is listed in the pivot security item.

## 8. Sequencing

1. Tests §6.1–6.6 as a failing suite (the house style: contract tests first).
   **Landed 2026-12-08** — the six acceptance tests live in
   `go/internal/httpapi/portability_test.go` behind `//go:build portability`
   (`go test -tags portability ./internal/httpapi/ -run Portability` runs them
   RED against the seam stubs in `portability.go`). The default suite stays
   green per the workspace norm; the pure pins (re-key + redaction) run
   untagged and are already green. The stubs return `ErrNotImplemented` —
   skipped tests would hide the contract, failing ones name the gap.
2. `deriveMemID` refactor export-side (re-key on write — already half-built
   for `.memdb`, commit `3c79149144`). **Landed 2026-12-08** in
   `ExportMemories` (rule-1 re-key via `exportRecordID`, with the pre-re-key
   id carried as `stored` for §6.1 round-trip id parity).
3. Export command (`hypernexus export --out file.ndjson`) + import command.
   **Core landed 2026-12-08**: `ExportMemories`/`ImportMemories` implement
   the format, the MOVE whitelist, and the §5 merge semantics — the six
   acceptance tests run GREEN (`go test -tags portability ./internal/httpapi/
   -run Portability`). **CLI landed 2026-12-08**: `hypernexus export [--out
   f] [--db p] [--source s]` and `hypernexus import [--db p] <file.ndjson>`
   (go/cmd/nexus/export_import.go; exit 2 = partial, records rejected).
   Note: Go's flag stdlib parses flags BEFORE positionals — the import file
   comes last.
4. ~~Only then: the dashboard button~~ **Landed 2026-12-08** — the
   Portability card in `dashboard-memory-section.tsx` (export download +
   file-picker import + inserted/skipped/rejected status) over
   `/api/memory/portability/export|import` (portability_handlers.go;
   export read-style, import behind write-auth, 207 = partial). Deliberately
   distinct from the `/api/memory/export` tRPC-bridge interchange family —
   same names would double-register the ServeMux pattern.
