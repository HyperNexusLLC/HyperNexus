# HyperNexus — ROADMAP (structural, long-term)

> Version source of truth: `VERSION` (`1.0.74`). Every milestone bump commits + pushes with the exact version in the message.

## Current State Snapshot (2026-11-14, v1.0.74)

> **Recent milestones (v1.0.46 -> v1.0.74)**:
> - **v1.0.46–v1.0.47**: Repo sync `SYNC5`; `dashboard-home-view.tsx` decomposition completed (`4,958` -> `760` lines across modular section components; `15/15` Vitest files / `107/107` tests green; `122/122` Next.js standalone pages built).
> - **v1.0.48–v1.0.55**: Systray menu polish + exact-PID swap protocol (never `POST /api/shutdown`); async bounded `facts/add` L2 dual-write; attestation strip regression coverage; `next/dynamic` lazy loading across 8 below-fold dashboard sections; GUI live smoke (`30/30`); `/api/harness/doctor` (`40` addons); cross-driver bus interop (`7/7`); Mimo battery (`7/7`).
> - **v1.0.56–v1.0.65**: CDP bridge Enter-key fallback + 3-way web-lane sync (`muse.ai`, `gemini`, `chatgpt`); `.gitattributes` LFS prep for `>50 MB` DBs; `pi` `code_search` mode alignment (`symbols|definitions|references`); mtime-cached `memories.json` + in-memory L2 vector matrix + pre-embed outside `s.mu`; Go-native `/api/agent/orchestrate` verified live; `DEPLOY.md` ops hardening.
> - **v1.0.66–v1.0.70**: **Nexus Mailroom** Zero-Exposure Key Vault scoped in `IDEAS.md` (gated **POST-PAYMENT** on Invoice #001); `scripts/sync-skills.ps1` (`16` skills x `2` user roots); `.gitlab-ci.yml` cloud healthcheck fix; shared `trayIconGUID` + `NIF_GUID` + startup `NIM_DELETE` eliminating ghost tray icons across kernel swaps.
> - **v1.0.71–v1.0.74**: RepoGraph full-workspace indexing (`2,500`-file cap, `1,606` files / `5,618` functions / `906` types), deterministic symbol ranking, `/api/repograph/stats` & `/api/repograph/definitions`, and 4 dedicated `repograph_*` MCP tools; L2 `SemanticSearch` heat updates batched outside `s.mu` + column-scoped SQLite FTS5 triggers + `NormalizeFTS5Query` punctuation/identifier fix + unified synchronous bounded `facts/add` dual-write; native indexed `/api/sessions/bus/*` (`GetScratchpadPrefix`); 24-hour Meta OAuth cliff eliminated via multi-store auto-mint (`pi`/`muse`/`prime`/`jcode`); 33-harness × 2-model (`wonder` + `spark`) parity verified (`106/106` checks, `/api/harness/doctor` `39/39 ok`, `fleet-ctl.mjs` multi-session controller).

| Layer | Status |
|---|---|
| Go kernel (`:7778`) | ✅ Running (`v1.0.74` repo build, `BelowNormal`), 56 native tools, indexed `/api/sessions/bus/*`, auto-minting Meta `/v1` shims, shared-GUID systray, native `/api/agent/orchestrate` |
| Dashboard (`:7779`) | ✅ Running (Next.js standalone, `BelowNormal`) — decomposed `760`-line home view + 8 `next/dynamic` lazy sections, legacy routes deep-linked, `107/107` tests green |
| RepoGraph | ✅ Full workspace indexed (`1,606` files, `5,618` functions, `906` types), deterministic ranked search, `/api/repograph/*` + `repograph_*` MCP tools |
| L2 / L3 Memory | ✅ `NormalizeFTS5Query` identifier/BM25 search + in-memory vector matrix + mtime-cached `memories.json` + column-scoped FTS5 triggers + bounded sync dual-write |
| MCP server (stdio) | ✅ 65 merged tools (56 built-in + 9 dynamic), 16MB frame buffer, `--parity-only` direct-Meta mode, `bin/hypernexus.exe` synced |
| Harness ecosystem | ✅ 39/39 addons `ok` (`partial: 0`), 33-harness × 2-model matrix (`106/106`), `fleet-ctl.mjs` + `session-bus.mjs` + CDP `9222` bridge |
| Watchdog | ✅ Active (`HyperNexus-KernelWatchdog` scheduled task, stall-vs-death aware) |
| Optional local daemons | ℹ️ Ollama (`:11434`), Gossip (`:7878`), Marketing (`:8084`) audited optional locally (bundled MiniLM handles local embeddings; marketing runs on VPS) |

---

## Milestone 1 — Dashboard Consolidation & Lazy Decomposition (✅ COMPLETED v1.0.43–v1.0.53)
- Consolidated single-page Mission Control architecture (`nav-config.ts` -> 7 value-ordered sections with descriptive native tooltips).
- Decomposed `dashboard-home-view.tsx` (`4,958` -> `760` lines) into dedicated section modules lazy-loaded via `next/dynamic`.
- Retired all generic legacy `dashboard/*` JSON viewer pages into `RedirectPage` deep-links; `15/15` Vitest files (`107/107` tests) and `122/122` Next.js standalone pages green.

## Milestone 2 — Kernel Resilience, Retrieval Speed & Observability (✅ MOSTLY DONE — telemetry polish open)
- [x] In-memory L2 vector matrix (`vecCache`) + `memories.json` mtime snapshot cache (`v1.0.61`) + query pre-embed outside `s.mu` (`v1.0.62`).
- [x] Batched heat updates outside `s.mu` + column-scoped SQLite FTS5 `AFTER UPDATE OF ...` triggers (`v1.0.72`).
- [x] Full-workspace RepoGraph build within 2m budget (`v1.0.71`) + deterministic exact-first symbol ranking & lightweight `/api/repograph/stats` (`v1.0.72`).
- [x] Shared-GUID Windows systray icon preventing ghost icons on force-killed swaps (`v1.0.70`) + `HyperNexus-KernelWatchdog` scheduled task.
- [ ] Per-endpoint latency histogram + `vecCache` / `memories.json` hit-counter telemetry in `/api/agent-memory/stats` (tracked in `IDEAS.md`).

## Milestone 3 — Extension Ecosystem & Multi-Agent Bus Parity (✅ COMPLETED v1.0.49–v1.0.68)
- [x] Ported `workflow`, `orchestrate`, and `browser` tools across `pi`, `opencode`, and `mimo` (batteries green).
- [x] Go-native `POST /api/agent/orchestrate` (`RECALL -> DISCOVER -> PERSIST`) verified live (`v1.0.64`).
- [x] Cross-session scratchpad bus (`addons/shared/session-bus.mjs`, `12/12`) + `swarm.mjs` interop (`7/7`) + Edge CDP `9222` web-thread bridge (`muse`, `gemini`, `chatgpt`).
- [x] Workspace-to-user skill synchronization (`scripts/sync-skills.ps1`, `v1.0.68`).

## Milestone 4 — Data Integrity & Git LFS Quiesced Snapshot (⏳ OWNER-WINDOW GATED)
- [x] Active vs `archive` ranking semantics (`archiveRankPenalty = 0.55`) + L3 cold-archive auto-promotion verified in `memorystore` tests.
- [x] `.gitattributes` LFS rules staged (`v1.0.58`) for `data/tormentnexus.db` (210 MB), `data/catalog.db` (52 MB), and `.tormentnexus/skills.db` (49 MB).
- [ ] Owner-timed quiesced window: stop kernel + sibling MCP stdio processes, run `PRAGMA wal_checkpoint(TRUNCATE)`, stage LFS pointers, push, and restart.

## Milestone 5 — Production Hardening & Nexus Mailroom (⏳ POST-PAYMENT GATED)
- [x] Exact-PID WMI kernel swap discipline (`DEPLOY.md`, `v1.0.65`) keeping `:7779` dashboard uninterrupted across deploys; cloud CI healthcheck fixed (`v1.0.69`).
- [ ] **Nexus Mailroom (Zero-Exposure Key Vault — gated on Invoice #001 clearing)**: `POST /vault/one-time-link` + MCP proxy outbound header injection (`alias://...`), deterministic Ed25519/HMAC tenant routing in SQL (~half-day Go build once payment lands).

## Milestone 6 — Repository Consolidation (✅ COMPLETED & MAINTAINED THROUGH v1.0.72)
- Single-line `main` kept synchronized with `clean-main`, `feat/mimo-plugin-max-surface`, `fix/functionality-hardening`, and `fix/test-local-embed` on `gitlab`; divergent `feature/cloud-dashboard-mcp-sse-*` retained unmerged as historical archive; stale remote refs pruned (`v1.0.63`).
