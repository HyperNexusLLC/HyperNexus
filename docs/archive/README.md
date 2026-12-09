# docs/archive/ — Explicit Archive Index

> Created 2026-12-03 as part of the root/dashboard consolidation audit (master
> directive §5.1: *"Keep legacy router-cleanup reference material archived or
> explicitly documented, preserving the large-patch decision records rather
> than burying them."*). Nothing here is deleted — every file is a `git mv` of a
> tracked file, recoverable in place and in history.

## Canonical-file rule

**Root is canonical.** The agent protocols (`AGENTS.md`, session start) read the
root `MEMORY.md`, `HANDOFF.md`, `CHANGELOG.md` etc. The `docs/` copies were
stale shadows from earlier eras (branding drift `tormentnexus` ↔ `hypernexus`,
pre-cleanup snapshots) and reading them could revive superseded facts.

| Canonical (root) | Archived shadow | Divergence |
|---|---|---|
| `MEMORY.md` (489L) | `docs/archive/duplicate-root-shadows-2026-12-03/MEMORY.md` (336L) | old snapshot — missing later gotchas |
| `HANDOFF.md` (2181L) | `…/HANDOFF.md` (39L) | severely stale snapshot |
| `CHANGELOG.md` (1466L) | `…/CHANGELOG.md` (1302L) | pre-dates later entries |
| `AGENTS.md` (514L) | `…/AGENTS.md` (140L) | pre-mandates version |
| `DEPLOY.md` (416L) | `…/DEPLOY.md` (192L) | pre-consolidation deploy steps |
| `TODO.md`, `ROADMAP.md`, `VISION.md`, `IDEAS.md` | same names | branding-era drift |
| `PORTING_MAP.md`, `MCP_ASSIMILATION_REPORT.md`, `TORMENTNEXUS_FEATURE_ASSESSMENT.md`, `SUBMODULES_INDEX.md`, `ANALYSIS_MISSING_FEATURES.md`, `future_memory_spec.md`, `plan.md` | same names | snapshot drift (2 byte-identical) |

## Where the large-patch decision records live (NOT buried)

These are the "large-patch decision records" — preserved in the canonical root
files, listed here so they are findable:

- **Router cleanup / stale-route history** (the legacy router-cleanup reference
  material): root `CHANGELOG.md` (2026-12-01 and 2026-11-11 entries: the 109
  stale-route verification, admin-segment pass, app-router-transition),
  root `MEMORY.md` ("Audit All Marketing/Content Systems", "Next.js 16"),
  root `HANDOFF.md` (dashboard audit entries, ghost-navigation reviews).
- **Consolidation decisions**: root `README.md` top note (2026-10-23
  consolidation), root `CHANGELOG.md` "Unified all dashboards into a single
  consolidated dashboard."
- **Escaped-artifact cleanup wave** (the literal-`\n`/`\"` fixes): root
  `CHANGELOG.md` 2026-12-02 entries — the largest one-shot cleanup record.
- **AI support swaps** (Picovoice→SenseVoice, RetroMix→GNU Radio,
  GameFace→ComfyUI): root `MEMORY.md` + `CHANGELOG.md`.
- **Review-bot regime evolution** (pre-PR loop, the hard-freeze then
  human-boss-gate readjustment): root `MEMORY.md` "Review Bot Discipline".

## Raw exports archived here

- `freebuff-chat-2026-10-28T15-46-04.866Z.md` (12,839L raw Freebuff chat export, 2026-10-28) — moved out of the project root during the consolidation audit. Raw export data, kept intact.

## What stays out of the archive

- `docs/` working docs (127 files pre-archive) are live references — the
  duplicates archived here were same-named root shadows only.
- Dashboard-associated material that is *used* stays where the build expects
  it (`scripts/dashboard-smoke.cjs`, `packages/ui/`, `apps/web/`); the
  consolidation audit documented them rather than moving code that builds and
  deployments reference.
