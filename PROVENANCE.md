# TormentNexus Legacy — recovery branch

**Branch:** `recovery/tormentnexus-legacy-2026-12-07`
**Created:** 2026-12-07, per Robert's directive (tormentnexus -> recovery branch; duplicate
copies preserved as both trees under archive-refs ruling — never delete).
**Host repo:** HyperNexus (the lineage descendant; the kernel's TN_* naming is TormentNexus's
fingerprint).

## What this is

The TormentNexus control-plane legacy: the multi-harness adapter suite and runtime that
predates HyperNexus. Preserved from two merge-workdir trees in the workspace:

- `tree-hn-merge-tmp/`      <- source: `workspace/.hn-merge-tmp/` (30M)
- `tree-tmp-hypernexus-push/` <- source: `workspace/.tmp-hypernexus-push/` (194M)

**The two trees DIFFER and both carry uniques** (adapters' package.json differ;
`landing/tormentnexus.site` is 117K in one tree vs 21M in the other) — hence both preserved
whole, matching the archive-refs ruling for duplicates.

## Contents (8,575 files)

- `.tormentnexus/` + `go/.tormentnexus/` — runtime/memory dirs (session-grade content; the
  Protocol says never gitignore memory/session material)
- Harness adapters (~15): antigravity, claude (+marketplace), claude-desktop, codewhale,
  codex, copilot, cursor (+rules), gemini (extensions+skills), goose, hermes (optional-mcps +
  skills), kimi-code, vscode
- `go/tormentnexus-linux-amd64` — the compiled legacy kernel binary (built binaries are never
  purged)
- `landing/tormentnexus.site` — the TormentNexus site landing
- `archive/` — tormentnexus.mjs dispatcher, go_enterprise_sales_bot, cleanup-20260726, bin/
- `docs/TORMENTNEXUS_ATLAS_CROSS_SYSTEM_INTELLIGENCE.md` + `TORMENTNEXUS_MASTER_INDEX.jsonc`
- `apps/tormentnexus-extension`, `addons/opencode`

## Doctrine

Heal-forward, preserve-everything (the wipe-saga lesson). This branch is a RECOVERY artifact —
never merged into main, never deleted. See `unitedbeats/docs/RECOVERY-bobmani-2026-12-07.md`
for the sibling recovery and `unitedbeats/docs/ABSORPTION-PLAN-2026-12-07.md` for the estate
context.
