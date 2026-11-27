# HyperNexus — ROADMAP (structural, long-term)

> Version source of truth: `VERSION` (`1.0.88`). Every milestone bump commits + pushes with the exact version in the message.

## Current State Snapshot (2026-11-16, v1.0.84)

> **Recent work (2026-11-16, v1.0.84 session series)**:
>
> - **Tool-search ranking fix** (`fe656e95f0`): once-per-token scoring + exact name-token bonus, merged results sorted by score — `search_memory` ranks first live on `:7778`.
> - **Dashboard per-card filter sweep**: Skill, Workflow, Audit filters live on `:7779`; MCP Server Health filter (`cbda8f259e`) pending owner's elevated rebuild. Consolidated sections all carry `aria-label`/`data-testid`/tooltips, pinned by `redirect-sweep.test.ts`.
> - **Watchdog started** (`HyperNexus-KernelWatchdog` Running), **GUI harness batteries 15/15 green** (120 checks, doctor 39/39), **combined Go test timeout root-caused** as load contention (combined suite passes 34.6s).
> - **Milestone 4 LFS quiesced window executed**: WAL checkpoint + pointer cutover `2ab9999ee6`, documented `d1a5df6b00`.

> **Recent milestones (v1.0.46 -> v1.0.75)**:
>
> - **v1.0.46–v1.0.47**: Repo sync `SYNC5`; `dashboard-home-view.tsx` decomposition completed (`4,958` -> `760` lines across modular section components; `15/15` Vitest files / `107/107` tests green; `122/122` Next.js standalone pages built).
> - **v1.0.48–v1.0.55**: Systray menu polish + exact-PID swap protocol (never `POST /api/shutdown`); async bounded `facts/add` L2 dual-write; attestation strip regression coverage; `next/dynamic` lazy loading across 8 below-fold dashboard sections; GUI live smoke (`30/30`); `/api/harness/doctor` (`40` addons); cross-driver bus interop (`7/7`); Mimo battery (`7/7`).
> - **v1.0.56–v1.0.65**: CDP bridge Enter-key fallback + 3-way web-lane sync (`muse.ai`, `gemini`, `chatgpt`); `.gitattributes` LFS prep for `>50 MB` DBs; `pi` `code_search` mode alignment (`symbols|definitions|references`); mtime-cached `memories.json` + in-memory L2 vector matrix + pre-embed outside `s.mu`; Go-native `/api/agent/orchestrate` verified live; `DEPLOY.md` ops hardening.
> - **v1.0.66–v1.0.70**: **Nexus Mailroom** Zero-Exposure Key Vault scoped in `IDEAS.md` (gated **POST-PAYMENT** on Invoice #001); `scripts/sync-skills.ps1` (`16` skills x `2` user roots); `.gitlab-ci.yml` cloud healthcheck fix; shared `trayIconGUID` + `NIF_GUID` + startup `NIM_DELETE` eliminating ghost tray icons across kernel swaps.
> - **v1.0.71–v1.0.75**: RepoGraph full-workspace indexing (`2,500`-file cap, `1,609` files / `8,823` nodes), deterministic symbol ranking, real call-site `FindReferences`, `/api/repograph/*` & 4 `repograph_*` MCP tools, and real RepoGraph `code_search` wired across `pi`/`hax`/`maki`/`mimo`; L2 `NormalizeFTS5Query` identifier/BM25 search, post-write 44MB `memories.json` cache populate, durable `/api/memory/add` L2+FTS5 indexing, per-endpoint HTTP latency histogram (`/api/observability/latency`) & cache hit-counter telemetry (completing Milestone 2); native indexed `/api/sessions/bus/*`; multi-store Meta OAuth auto-mint (`pi`/`muse`/`prime`/`jcode`) & 33-harness × 2-model parity (`106/106`, `/api/harness/doctor` `39/39 ok`).

| Layer | Status |
|---|---|
| Go kernel (`:7778`) | ✅ Running (`v1.0.84` repo build, `BelowNormal`), native tools, `/api/observability/latency`, indexed `/api/sessions/bus/*`, auto-minting Meta `/v1` shims, shared-GUID systray, score-ranked tool search |
| Dashboard (`:7779`) | ✅ Running (Next.js standalone, watchdog-supervised) — consolidated Mission Control home + lazy sections, per-card filters (Skill/Workflow/Audit live, Health pending elevated rebuild), `redirect-sweep.test.ts` pins |
| RepoGraph | ✅ Full workspace indexed (`1,627` files, `6,774` symbols / `6,160` edges at last build), deterministic ranked search, lock-free call-site `FindReferences`, `/api/repograph/*` + `repograph_*` MCP tools |
| L2 / L3 Memory | ✅ `NormalizeFTS5Query` + in-memory `vecCache` + post-write populated `memories.json` cache + `embedCache` + durable `/api/memory/add` & `facts/add` + hit-counter telemetry |
| MCP server (stdio) | ✅ 83 native-registered tools (verified live over stdio, incl. enclave_status/enclave_audit), 16MB frame buffer, `--parity-only` direct-Meta mode, `bin/hypernexus.exe` synced |
| Harness ecosystem | ✅ 39/39 addons `ok` (`partial: 0`), 33-harness × 2-model matrix (`106/106`), `fleet-ctl.mjs` + `session-bus.mjs` + CDP `9222` bridge |
| Watchdog | ✅ Active (`HyperNexus-KernelWatchdog` scheduled task, stall-vs-death aware) |
| Optional local daemons | ℹ️ Ollama (`:11434`), Gossip (`:7878`), Marketing (`:8084`) audited optional locally (bundled MiniLM handles local embeddings; marketing runs on VPS) |

---

## Milestone 1 — Dashboard Consolidation & Lazy Decomposition (✅ COMPLETED v1.0.43–v1.0.53)

- Consolidated single-page Mission Control architecture (`nav-config.ts` -> 7 value-ordered sections with descriptive native tooltips).
- Decomposed `dashboard-home-view.tsx` (`4,958` -> `760` lines) into dedicated section modules lazy-loaded via `next/dynamic`.
- Retired all generic legacy `dashboard/*` JSON viewer pages into `RedirectPage` deep-links; `15/15` Vitest files (`107/107` tests) and `122/122` Next.js standalone pages green.

## Milestone 2 — Kernel Resilience, Retrieval Speed & Observability (✅ COMPLETED v1.0.61–v1.0.75)

- [x] In-memory L2 vector matrix (`vecCache`) + `memories.json` mtime snapshot cache (`v1.0.61`) + query pre-embed outside `s.mu` (`v1.0.62`) + post-write cache populate (`v1.0.75`).
- [x] Batched heat updates outside `s.mu` + column-scoped SQLite FTS5 `AFTER UPDATE OF ...` triggers (`v1.0.72`) + `NormalizeFTS5Query` identifier/BM25 search (`v1.0.74`–`v1.0.75`).
- [x] Full-workspace RepoGraph build within 2m budget (`v1.0.71`), deterministic exact-first symbol ranking & `/api/repograph/stats` (`v1.0.72`), and real call-site `FindReferences` (`v1.0.74`).
- [x] Shared-GUID Windows systray icon preventing ghost icons on force-killed swaps (`v1.0.70`) + `HyperNexus-KernelWatchdog` scheduled task.
- [x] Per-endpoint latency histogram (`/api/observability/latency`) + `vecCache` / `embedCache` / `memories.json` hit-counter telemetry in `/api/agent-memory/stats` (`v1.0.75`).

## Milestone 3 — Extension Ecosystem & Multi-Agent Bus Parity (✅ COMPLETED v1.0.49–v1.0.68)

- [x] Ported `workflow`, `orchestrate`, and `browser` tools across `pi`, `opencode`, and `mimo` (batteries green).
- [x] Go-native `POST /api/agent/orchestrate` (`RECALL -> DISCOVER -> PERSIST`) verified live (`v1.0.64`).
- [x] Cross-session scratchpad bus (`addons/shared/session-bus.mjs`, `12/12`) + `swarm.mjs` interop (`7/7`) + Edge CDP `9222` web-thread bridge (`muse`, `gemini`, `chatgpt`).
- [x] Workspace-to-user skill synchronization (`scripts/sync-skills.ps1`, `v1.0.68`).

## Milestone 4 — Data Integrity & Git LFS Quiesced Snapshot (✅ COMPLETED 2026-11-16, v1.0.84)

- [x] Active vs `archive` ranking semantics (`archiveRankPenalty = 0.55`) + L3 cold-archive auto-promotion verified in `memorystore` tests.
- [x] `.gitattributes` LFS rules staged (`v1.0.58`) for `data/tormentnexus.db` (210 MB), `data/catalog.db` (52 MB), and `.tormentnexus/skills.db` (49 MB).
- [x] Owner-timed quiesced window **executed 2026-11-16**: watchdog paused, sanctioned kernel swap, `PRAGMA wal_checkpoint(TRUNCATE)` on all five runtime DBs, LFS pointer cutover committed `2ab9999ee6` (3 objects) and pushed, kernel + dashboard restarted and verified live (`d1a5df6b00`). Root `catalog.db`/`hypernexus.db` remain regular tracked files by design; their churn is never staged.

## Milestone 5 — Production Hardening & Nexus Mailroom (⏳ POST-PAYMENT GATED)

- [x] Exact-PID WMI kernel swap discipline (`DEPLOY.md`, `v1.0.65`) keeping `:7779` dashboard uninterrupted across deploys; cloud CI healthcheck fixed (`v1.0.69`).
- [ ] **Nexus Mailroom (Zero-Exposure Key Vault — gated on Invoice #001 clearing)**: `POST /vault/one-time-link` + MCP proxy outbound header injection (`alias://...`), deterministic Ed25519/HMAC tenant routing in SQL (~half-day Go build once payment lands).

## Milestone 7 — Dashboard Surface Rationalization (2026-11-16 audit, Muse) — ✅ COMPLETED 2026-11-16

- Home is the single Mission Control page (consolidated sections + 8 lazy sections, tooltips on all cards, 44/44 dashboard tests green); the long tail is 84 route files, mostly legacy deep-links.
- ✅ Redirect sweep fixed: `mcp/page.tsx` now honors `?tab=` via `resolveMcpTab`; 17 dead home-tab redirects retargeted to real anchors; pinned by `redirect-sweep.test.ts` (`26b1459b90`).
- ✅ Coverage check: 584 live kernel routes audited; 9 zero/thin-UI families closed with the read-only `/dashboard/operator-apis` page + `#operator-apis` home section (`96b64ca578`).
- ✅ Scripts archive: 64 renames, 0 deletions (`scripts/archive/data-2026-11/`, `bin/archive/2026-11/`); batteries/kernel/CDP scripts and live-read data kept in place.
- Systray (Dashboard/Logs/Status/Autostart/Exit) verified present and sensible. Remaining: dedicated mutation UIs for operator-API families only if operators need them.

## Milestone 6 — Repository Consolidation (✅ COMPLETED & MAINTAINED THROUGH v1.0.72)

- Single-line `main` kept synchronized with `clean-main`, `feat/mimo-plugin-max-surface`, `fix/functionality-hardening`, and `fix/test-local-embed` on `gitlab`; divergent `feature/cloud-dashboard-mcp-sse-*` retained unmerged as historical archive; stale remote refs pruned (`v1.0.63`).
