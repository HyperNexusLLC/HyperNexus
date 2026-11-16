# HyperNexus — TODO (granular, immediate)

> Version source: `VERSION`. Reference the exact version in every commit.

## 🔴 High (do next)

- [x] ~~Owner: reinstall Git for Windows~~ — **done v1.0.43** (winget, 2.56.0.windows.4). Still owner-pending: rotate Groq/HF keys + decide GitHub secret-blob unblock (see HANDOFF v1.0.43).
- [x] ~~Kernel build drift~~ — **done v1.0.43**: live :7778 is now the repo build `bin/hypernexus-new.exe serve` reporting v1.0.43 (exact-pid swap; other sessions' MCP processes untouched).

- [x] ~~Dashboard consolidation~~ — **verified already consolidated** (nav = 7 value-ordered sections, all tooltips present, all hrefs → home-view anchors). Remaining polish below.
- [x] **Flesh out 3 thin home-view sections** — `health-metrics`, `skills-workflows`, `security-audit` now carry tooltips (`title`), `aria-label`, `data-testid` wraps, and truth-pass copy (loading/error/empty, never mocked) in `dashboard-home-view.tsx`. Remaining: per-card forms/filters live in sub-pages.
- [x] ~~**Decompose `dashboard-home-view.tsx`**~~ → one lazy-loaded component per section. Progress (v1.0.29): consolidated sections extracted to `dashboard-consolidated-sections.tsx` (4698→4631 lines, tsc+build green). Progress (v1.0.33): startup-blocking helpers extracted to `dashboard-startup-blocking.ts` (4888→4509 lines, tsc+build green). Progress (v1.0.43): overview builders extracted to `dashboard-overview-model.ts` (~3750 lines, tsc+build green). Progress (v1.0.44): `#research-workflows` section extracted to `dashboard-research-workflows-section.tsx` (2451→2267 lines, tsc+build green). Progress (v1.0.45): governance/security section extracted to `dashboard-governance-security-section.tsx` with its full logic block (2267→1883 lines, tsc+build green). **Done v1.0.47**: decomposition completed by workspace lane (home view 1883→760 lines; workflow-orchestration, prompts-deployments, system-recovery sections extracted; route tests repaired — 15 files / 107 tests green). Per-tab lazy loading **done v1.0.50** (8 sections via `next/dynamic`; 107/107 tests).
- [x] ~~Fix pre-existing dashboard test breakage~~ — **done v1.0.43**: `apps/web/vitest.config.ts` (source aliases, single React, inline deps, build-output excludes) + test mocks; 14 files / 97 tests green. Also fixed research/manual `data?.totals` crash + memory-detail shadowing found by the revived tests.
- [x] ~~Retire legacy `dashboard/*` pages~~ — **done v1.0.43**: zero `GenericDashboardPage` files remain; final 10 generic JSON viewers (browser, browser-extension, cli-harnesses, cloud-dev, deerflow, healer, imports, logs-metrics, observability, runtime) verified byte-identical templates and converted to `RedirectPage` deep-links into consolidated sections.
- [x] ~~Kernel `facts/add` hang~~ — **fixed v1.0.49**: async bounded L2 dual-write; swarm/session buses live-green; regression test for chat-shape attestation strip.
- [ ] **Harness matrix follow-ups**: ~~per-GUI live completion smokes~~ **kernel-path done v1.0.51 (30/30; GUI app launches still unexercised)**; ~~cross-driver (swarm vs session-bus) interop check~~ **done v1.0.54 (test-bus-interop.mjs 7/7)**; ~~codewhale `.codewhale` payload~~ **installed v1.0.51**; freebuff/hax CLI on PATH (owner installs).
- [x] ~~**Marketing agent (:8084)**~~ **audited v1.0.60**: optional/non-critical (`watchdog.py` critical:False; health checks for it target the VPS service). Documented optional; not started locally.
- [x] ~~Watchdog as scheduled task~~ — **verified done 2026-10-23**: `HyperNexus-KernelWatchdog` is registered and Running (spawns the kernel with an elevated token — see HANDOFF session 9 for the swap implications).
- [x] **Port pi tools to opencode** — `hypernexus_workflow`, `hypernexus_orchestrate`, `hypernexus_browser` added to the OpenCode plugin (33 tools total; gauntlet 10/10). **mimo port done (33 tools incl. workflow/orchestrate/browser; battery v1.0.55).**

## 🟡 Medium

- [x] ~~**Embedding cache**~~ **done v1.0.61 + v1.0.72**: in-memory vector matrix + mtime-keyed memories.json cache (`v1.0.61`), pre-embed outside `s.mu` (`v1.0.62`), and batched heat updates outside `s.mu` + column-scoped FTS5 `AFTER UPDATE OF` triggers eliminating FTS re-tokenization on heat/decay writes (`v1.0.72`).
- [x] ~~**Ollama install**~~ **audited v1.0.60**: optional - embeddings use bundled MiniLM; Ollama (:11434) not required locally.
- [x] ~~**Port pi tools** to mimo + opencode~~ **done (opencode v1.0.43-era, mimo verified v1.0.55, 33 tools + battery 7/7)**.
- [x] ~~**`codebase_search` docs**~~ **done v1.0.59**: pi tool now advertises `symbols|definitions|references` (default symbols); battery-guarded.
- [x] ~~**Gossip (:7878)**~~ **audited v1.0.60**: no local expectation found; treated as optional, not started.

## 🟢 Low / cleanup

- [x] **Script consolidation (bin/)** — done 2026-11-13: 14 `hypernexus*.exe.bak*` binaries (606 MB) archived non-destructively to `archive/bin-legacy-20261113/`; live exes untouched. Dashboard-death root cause also resolved v1.0.53 (`/api/shutdown` full-suite sweep; swaps use exact-pid stop only). Remaining script consolidation: — `bin/` has many one-off `hypernexus-*.exe.bak` binaries + old `serve-*.log`; archive (non-destructively) to an `archive/` dir. (binaries already `.gitignore`d.)
- [x] **`bin/_pitest*.txt` + `_mcpall*.txt`** test artifacts — deleted; added to `.gitignore` (2026-11-14).
- [x] **Docs sweep** - VISION/MEMORY/IDEAS refreshed (`v1.0.71`) and `ROADMAP.md` refreshed from `v1.0.52` through `v1.0.72` (2026-11-14).
- [x] **RepoGraph API & Memory SQL hardening** - `/api/repograph/search` accepts `?q=` and `?query=` with deterministic exact-first symbol ranking; `/api/repograph/stats` + `/api/repograph/definitions` added; `GetAllVaultRecords` missing `LIMIT ?` bind fixed (`v1.0.72`, 2026-11-14).
- [x] **33-harness × 2-model Meta OAuth auto-mint & fleet swarm control** - Multi-store OAuth cascade (`pi`/`muse`/`prime`/`jcode`) + kernel auto-mint/retry (`v1.0.73`), `antigravity-gui` wired to real `.agents/mcp_config.json` + rules + hooks, `/api/harness/doctor` `39/39 ok` (`partial: 0`, `matrix33: 33/33`), `fleet-ctl.mjs` + `test-33-harnesses.mjs` (`106/106` checks green, 2026-11-14).
- [x] **L2 FTS5 identifier search, indexed `/api/sessions/bus/*`, RepoGraph MCP tools & `mcp_server.go` hardening** - `NormalizeFTS5Query` + `rows.Err()` + BM25 `OR` fallback, 7 new native/MCP tools (`repograph_*`, `memory_fts_search`, `session_bus`, `harness_doctor`), `--parity-only` mode, 16MB stdio buffer, `bin/hypernexus.exe` refresh, and `cdp-bridge.mjs` `cleanMuseThreadText` (`v1.0.74`, 2026-11-14).
- [x] **Milestone 2 cache/latency telemetry, durable `/api/memory/add` & RepoGraph `code_search` across `pi`/`hax`/`maki`/`mimo`** - `/api/observability/latency` (`p50`/`p95`/`p99`), `vecCache`/`embedCache`/`memories.json` hit counters in `/api/agent-memory/stats`, 44MB post-write cache populate, `POST /api/memory/add` L2+FTS5 indexing, and real RepoGraph `code_search` across all extensions (`v1.0.75`, 2026-11-15).
- [x] **9 native compatibility/observability routes, enriched `system_status` & remaining extension `code_search` + `NO_PROXY` hardening** - `/api/routes`, `/api/observability/summary`, `/api/memory/{stats,update,delete,extract-relations,handoff}`, `/api/code/{symbols,repomap}`, live `memory`/`repograph`/`caches`/`latency` in `/api/system/overview` & MCP `system_status`, RepoGraph `code_search` across `opencode`/`reasonix`/`mimo`/`mini-swe-agent`, and loopback `NO_PROXY` guard (`v1.0.76`, 2026-11-15).
- [x] **7 more compatibility routes (`763` exact routes, `0` 404s), `handleWorkflowStart` `"<nil>"` fix, VS Code extensions overhaul, cached Meta key fast-path & `MetricsPage` observability UI** - `/api/memory/{scratchpad,store,status,purge}`, `/api/agent/session/context`, `/api/workflows/run`, `/api/tasks`, all 3 VS Code extensions fixed & recompiled, `<15ms` `meta-muse-key.mjs` cache + retry, and live `MetricsPage` latency/cache panels (`v1.0.77`, 2026-11-15).
- [x] **10x–100x pre-indexed 61MB `memories.json` search & incremental `rawJSON` writer, `SemanticSearch`/L3 FTS5 punctuation fix, `embedCache` telemetry & `PUT`/`DELETE` `/api/go` proxy** - zero-copy `localAgentMemoriesView()`, `O(1)` `sortTime`, cached stats, incremental `rawJSON` writes, `NormalizeFTS5Query` in `SemanticSearch` fallback & `SearchCold`, `embedCache.modelLoaded`, and `GET`/`POST`/`PUT`/`PATCH`/`DELETE` + auth-header fix in `apps/web/src/app/api/go/[...path]/route.ts` (`v1.0.78`, 2026-11-15).
- [x] **Sub-15ms Go-native L1/L2 session bootstrap & RepoGraph JIT tool context, `PredictTools` circuit breaker + lexical predictor, `/api/memory/context/save` `{goal,objective}` fix & Antigravity/`pi` hook upgrades** - `buildLocalSessionBootstrap` + `buildLocalToolContext`, `150ms`-dial + `60s` cooldown + `LexicalPredictTools`, `os.Stat` + `cacheService` guards, `{goal,objective}` scratchpad sync, and `.agents/hooks/hn-hook.mjs` + `addons/pi/hypernexus.ts` fixes (`v1.0.79`, 2026-11-15).
- [x] **Lossless `memories.json` deduplication & 15x compaction, Go-native `POST /api/memory/maintenance`, boot cache pre-warming, Muse/MiMo hook spam fix & RepoGraph observability alignment** - `localCompactAgentMemories(true)` + in-place hook dedup + ephemeral noise short-circuit, `PreWarmCaches()` RAM + predictor cooldown warming, `hn-hook-lib.mjs` & `mimo` streaming filter, and `GraphSummary` + `/api/observability/summary` alignment (`v1.0.80`, 2026-11-15).
- [x] **4 new MCP stdio/native parity tools (`session_context`, `tool_context`, `memory_maintenance`, `observability_summary`), `0ms` fingerprinted `LoadInventoryWithCache` RAM cache, `add_memory`/`search_memory`/`harness_doctor` upgrades & Muse `--check` fix** - eliminated per-request SQLite opens & `mcp_inventory_cache.json` rewrites on `/api/mcp/tools`, cached `/api/harness/doctor`, coerced array `tags` + unwrapped `title: content` in `search_memory`, matched `harness_doctor` aliases, and normalized `meta/` model prefix in `addons/muse-code/install.mjs` (`v1.0.81`, 2026-11-15).
- [x] **Binary-stat CLI detector cache, lazy `.txt.gz` archive hydration, single-pass bounded `sessionimport` scanner (`pi`/`codex`/`muse-code`), dual-envelope `/api/observability/latency` & `imported_sessions` MCP tool** - `.hypernexus/cli_detector_cache.json` + 8-worker semaphore (`0` boot `--version` subprocesses on unchanged binaries), metadata-only archive RAM index + lazy `GET /api/sessions/imported/get` `.txt.gz` hydration + `archiveLoadMu` singleflight, `ScanWithCandidates()` + `256 KB` sampling for `>4 MB` files, `imported_sessions` (`71` default / `69` `--parity-only` stdio tools), and Windows `.git/objects` test cleanup fix (`v1.0.82`, 2026-11-15).
- [x] **Version bump** - VERSION 1.0.82 + CHANGELOG entry for this batch (2026-11-15).

## ✅ Done this session
- [x] Merged `clean-main` into `feat/mimo-plugin-max-surface` (resolved 6 conflicts, kept both reliability + features).
- [x] Started the dashboard (:7779) — was down.
- [x] Systray: no more ghost icons (NIM_DELETE on shutdown) + survives explorer restarts (TaskbarCreated).
- [x] Watchdog activated (stall-vs-death aware, won't thrash).
- [x] Verified tray menu is feature-complete (Dashboard / Logs / Auto-Start / Exit All Processes).

## Repo Sync (2026-11-07, v1.0.30)

- [x] Re-audit all feature branches (0 unique commits each, fully merged) and fast-forward `clean-main`, `feat/mimo-plugin-max-surface`, `fix/functionality-hardening`, `fix/test-local-embed` to `main` (see HANDOFF Session SYNC3).
- [x] Repair working-tree regression to 1.0.28-era content (version refs, CHANGELOG/HANDOFF/ROADMAP/TODO/SUBMODULES, dashboard decomposition, supervisor mapping); keep `DashboardConsolidatedSections` as canonical.
- [x] ~~**Drop `stash@{0}`** ("pre-sync-wip-2026-11-05")~~ **moot 2026-11-16**: that stash no longer exists (`stash@{0}` is now "memories-ff"); push verified landed (v1.0.84, f3380569e4). Do not drop the current `stash@{0}` under this item.
- [ ] Quiesce kernel before ever staging `catalog.db`/`hypernexus.db` rewrites or session-archive pruning (live churn left unstaged in SYNC3); `data/tormentnexus.db` (210MB) still needs Git LFS.

## Repo Sync (2026-11-05, v1.0.28)

- [x] Fast-forward local `main` to remote (258 commits); audit all feature branches (see HANDOFF Session RS).
- [x] ~~**Drop `stash@{0}`** ("pre-sync-wip-2026-11-05") after verifying v1.0.28 push landed~~ **moot 2026-11-16**: see SYNC3 note above; the named stash is gone and the current `stash@{0}` is unrelated.
- [x] ~~**deepseek-harness re-verify**~~ **done v1.0.63**: battery 8/8 against current vendor (e8f7b93; rc.1 bump not checked out).
- [ ] **Git LFS for runtime DBs**: `data/tormentnexus.db` (210MB), `data/catalog.db` (52MB), `.tormentnexus/skills.db` (49MB) exceed GitHub's 100MB file limit and stay untracked until LFS is adopted. Gemini lane cautions (2026-11-13): run `PRAGMA wal_checkpoint(TRUNCATE)` in the quiesced window so `-wal`/`-shm` sidecars are flushed, keep sidecars untracked, and weigh `git lfs migrate import` (rewrites SHAs across main) vs pointer cutover in a fresh commit (leaves old blobs in history).
- [ ] **Archive or delete** `feature/cloud-dashboard-mcp-sse-389806464713532918` (unrelated history, superseded layout, features already in main) once archival need lapses; kept for now per retention policy.
- [x] ~~Prune stale remote-tracking refs~~ **done v1.0.63** (8 refs deleted; remotes decommissioned).

## Harness Rollout (2026-11-05, v1.0.28)

- [x] **`/login meta` in pi** - done 2026-11-05; spark+wonder live in pi/codex/muse-cli, 403 bisection reproduced and strip-list fixed (`apply_patch`/`update_plan`). Remaining: spot-check other harnesses' `--live` batteries opportunistically.
- [x] Replace `%LOCALAPPDATA%\HyperNexus\hypernexus.exe` - **done 2026-11-14**: pid 26812 ended and no live process used the installed exe (all MCP processes run workspace `bin\hypernexus.exe`); installed exe replaced with the v1.0.71 build (SHA256 verified, old exe backed up as `hypernexus.exe.bak-20261114`).
- [ ] Install missing GUI apps or accept staged configs: juggler, openchamber, paseo, paradev, omnigent, t3code, conductor, openwebui; retarget antigravity-gui installer at the real Antigravity `mcp.json`.
- [x] Native cross-session execution: `POST /api/agent/orchestrate` implemented natively in Go (`orchestrate_handlers.go`, merged v1.0.29 via Session XB; live after next kernel swap) + cross-session bus (`addons/shared/session-bus.mjs`, scratchpad transport, battery 12/12) + CDP bridge for web threads.
- [ ] Rotate the pre-existing plaintext provider apiKey in `~/.config/mimocode/mimocode.jsonc` to an env ref.
- [x] prime-agent 0.10.2 + paseo 0.15.2 + omnigent + Open WebUI + Juggler + T3 Code + OpenChamber + hax (WSL) installed 2026-11-05; conductor/paradev are macOS-only (no Windows build exists).
- [x] Re-run `/login meta` in pi - DONE 2026-11-06 (Robert): meta entry present, `meta-muse-key --check` mint OK (shared + codex), `/v1/models` 200 spark family, live proofs parity-only AND shell-named tools both 200 `LIVE_OK` (403 bisection closed).
- [x] jcode upgraded to 0.99.1 - `meta-muse` surfaces in the provider enum; live exec now only needs a real Meta key (human `/login meta` in pi, or interactive `jcode login --provider muse-subscription`).
- [ ] maki headless Meta: Lua provider registers only in interactive TUI sessions on 0.5.6; run one TUI session in-repo to seed `maki.provider.auth` for meta.
- [ ] hax live from WSL needs the kernel reachable (bind `--host 0.0.0.0` or WSL mirrored networking) - user security-posture decision.
- [ ] droid live needs Factory account auth; reasonix live needs one interactive `reasonix setup` (provider key); freebuff/codebuff BYOK needs the mint revived.
- [x] ~~Kernel-native orchestrate~~ **done (verified v1.0.64)**: Go-native `/api/agent/orchestrate` serves RECALL/DISCOVER/PERSIST locally; live 200 + tests green.
- [ ] `claude` command still crashes on system Node 26 - either downgrade global Node to 22/24 LTS or put `%LOCALAPPDATA%\node22` first in PATH; `~/bin/claude.cmd` wrapper does not shadow in PowerShell.
- [ ] droid 0.71.0 does not surface `customModels` (schema mismatch); copilot-cli Meta route needs the mint revived (`/login meta` in pi).

## Dashboard audit (2026-11-16, Muse)
- [x] **Page inventory**: 84 `page.tsx` routes under `apps/web/src/app/dashboard` (incl. 19 MCP subpages); home is already consolidated into Mission Control + `DashboardConsolidatedSections` + 8 `next/dynamic` sections with native `title` tooltips on every card (`dashboard-consolidated-sections.tsx`). Dashboard home tests green: 38/38 (`dashboard-home-view.test.tsx`, `DashboardHomeClient.test.tsx`).
- [ ] **Redirect sweep**: convert remaining thin legacy subpages to `RedirectPage` deep-links into home anchors (start with MCP subpages already covered by `dashboard-mcp-section.tsx`: agent, ai-tools, always-on, namespaces, policies, tool-sets), one battery at a time, keeping URLs working.
- [ ] **Coverage gap check**: cross-check the 22 `apps/web/src/app/api` routes + Go `/api/*` surface against home sections; add a home card (with tooltip) for any backend feature with no UI representation.
- [ ] **Scripts cleanup (nondestructive)**: `scripts/` (~110 files, incl. outreach data JSON and 23MB `atlas.db`) and `bin/` (148 files) — archive one-off outreach/scrape scripts to `scripts/archive/` with a note in `scripts/SCRIPTS_INDEX.md`; do not delete.
- [x] **Systray verified**: `go/internal/systray/systray_windows.go` menu has Open Dashboard, Logs (last-10 submenu), Status, Version, Autostart, API index, and Exit (quits kernel); shared-GUID icon prevents ghost icons. Remaining: confirm Exit also stops the `:7779` dashboard child if one was tray-spawned.
- [ ] **POST-PAYMENT (Invoice #001 clears): Nexus Mailroom (Zero-Exposure Key Vault feature)** — 2 endpoints only: `POST /vault/one-time-link` (ingest a client key once into an alias) + outbound header injection at the MCP proxy boundary so staff/agents invoke `alias://Stripe-Prod-Main` and never see raw keys. NOTE: `vault_engine.go` does NOT exist in this repo yet (verdict PDF assumed MDMAtk/TormentNexus code) — this is new work, gated on payment, est. ~half day Go. Tenant routing stays deterministic (Ed25519/HMAC in SQL); vectors only classify MCP tools/payloads, never route tenants.
