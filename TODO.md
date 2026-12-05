# TODO — HyperNexus

> **Last Updated:** 2026-07-18
> **Current Version:** 1.0.0-b1
> **Status:** Infrastructure complete, preparing for public launch

---

## 🔥 Critical Path (This Week)

### Launch Preparation

- [x] **GitLab Migration** — Module path, CI/CD, deployment
- [x] **Cloud Infrastructure** — API, MCP transport, Docker provisioning
- [x] **Hetzner Deployment** — 14 services, 5 containers running
- [x] **SSL Setup** — Scripts for cloud.hypernexus.site
- [x] **Scheduled Healthchecks** — GitLab CI/CD monitoring
- [ ] **Cloud Landing Page** — Build cloud.hypernexus.site frontend
- [ ] **Pricing Page** — Implement Stripe checkout for both tiers
- [ ] **Product Hunt Launch** — Craft narrative and launch
- [ ] **Reddit Posts** — r/LocalLLaMA, r/MachineLearning
- [ ] **Hacker News** — Show HN post

### Twitter Bot

- [ ] **Add Twitter API Credits** — developer.twitter.com (402 error)
- [ ] **Test Auto-Posting** — Verify content generation works
- [ ] **Schedule Posts** — Regular content cadence

---

## 📈 Growth Phase (Next 2 Weeks)

### Product

- [ ] **MCP Client Examples** — Python, TypeScript, Go examples
- [ ] **API Documentation** — OpenAPI/Swagger spec
- [ ] **Getting Started Tutorial** — 5-minute quickstart
- [ ] **Video Demo** — 2-minute product demo for Product Hunt
- [ ] **VS Code Extension** — Sidebar with memory and catalog

### Marketing

- [ ] **Blog Series** — "Why AI Needs Persistent Memory"
- [ ] **Case Studies** — Real-world developer workflows
- [ ] **Community Discord** — Set up channels and bots
- [ ] **GitHub Discussions** — Enable in repo settings
- [ ] **Contributing Guide** — How to contribute

### Sales

- [ ] **Corporate Pitch Deck** — Slide deck for enterprise
- [ ] **Sales One-Pager** — PDF for outreach
- [ ] **Enterprise Outreach** — Target 10 companies
- [ ] **Demo Environment** — cloud.hypernexus.site/demo

---

## 🚀 Scale Phase (This Month)

### Cloud Features

- [ ] **User Dashboard** — Account management, usage stats
- [ ] **Team Accounts** — Shared memory pools
- [ ] **SSO Integration** — SAML/OIDC for enterprise
- [ ] **Audit Logs** — Compliance and security
- [ ] **Custom Domains** — white-label support

### Billing

- [ ] **Stripe Checkout** — $50 lifetime or $5/month
- [ ] **License Key System** — Ed25519-signed tokens
- [ ] **Usage Metering** — Track API calls, storage
- [ ] **Invoice Generation** — PDF invoices for businesses
- [ ] **Referral Program** — Credits for referrals

### Partnerships

- [ ] **DeepSeek Partnership** — Official integration
- [ ] **Ollama Collaboration** — Featured in ecosystem
- [ ] **Cursor Integration** — Deep integration
- [ ] **GitHub Copilot** — Feed context to Copilot

---

## ✅ Completed (July 2026)

### Infrastructure

- [x] Go sidecar on port 7778
- [x] Next.js dashboard on port 7779
- [x] Cloud API on port 7780
- [x] MCP Streamable HTTP transport
- [x] Docker container provisioning
- [x] Automatic backup system
- [x] SSL certificate automation
- [x] GitLab CI/CD pipeline
- [x] Scheduled healthchecks

### Migration

- [x] GitHub → GitLab module path
- [x] 427 files updated
- [x] Docker containers renamed
- [x] Hetzner services updated
- [x] nginx configurations updated

### Documentation

- [x] Cloud deployment guide
- [x] SSL setup documentation
- [x] API reference
- [x] Hetzner migration script

---

## 📊 Metrics to Track

| Metric | Current | Target (Month) | Target (Quarter) |
|--------|---------|----------------|------------------|
| GitLab Stars | 0 | 100 | 1,000 |
| npm Downloads | 0 | 500/week | 5,000/week |
| Cloud Users | 0 | 50 | 500 |
| Paying Customers | 0 | 10 | 100 |
| MRR | $0 | $500 | $5,000 |
| Test Coverage | ~20% | 60% | 80% |
| Contributors | 1 | 5 | 20 |

---

## 🎯 Success Criteria

**Launch Success (This Week):**

- [ ] Product Hunt #1 Product of the Day
- [ ] 50+ GitLab stars
- [ ] 100+ visitors to cloud.hypernexus.site
- [ ] 5+ signups for cloud beta
- [ ] Front page of r/LocalLLaMA

**Growth Success (This Month):**

- [ ] 500+ GitLab stars
- [ ] 50 paying customers
- [ ] $500 MRR
- [ ] 50+ Discord members
- [ ] 3+ case studies published

**Scale Success (This Quarter):**

- [ ] 5,000+ GitLab stars
- [ ] 500 paying customers
- [ ] $5,000 MRR
- [ ] Enterprise pilot with 1 company
- [ ] 20+ contributors
# HyperNexus — TODO (granular, immediate)

> Version source: `VERSION`. Reference the exact version in every commit.

## 🔴 High (do next)

- [x] ~~Owner: reinstall Git for Windows~~ — **done v1.0.43** (winget, 2.56.0.windows.4). Still owner-pending: rotate Groq/HF keys + decide GitHub secret-blob unblock (see HANDOFF v1.0.43).
- [x] ~~Kernel build drift~~ — **done v1.0.43**: live :7778 is now the repo build `bin/hypernexus-new.exe serve` reporting v1.0.43 (exact-pid swap; other sessions' MCP processes untouched).

- [x] ~~Dashboard consolidation~~ — **verified already consolidated** (nav = 7 value-ordered sections, all tooltips present, all hrefs → home-view anchors). Remaining polish below.
- [x] **Flesh out 3 thin home-view sections** — `health-metrics`, `skills-workflows`, `security-audit` now carry tooltips (`title`), `aria-label`, `data-testid` wraps, and truth-pass copy (loading/error/empty, never mocked) in `dashboard-home-view.tsx`. Remaining: per-card forms/filters live in sub-pages.
- [x] **Per-card filters on consolidated home sections (v1.0.84)** — Skill Library (`skill-library-filter`, live), Workflow Library (`workflow-library-filter`, live), Audit (`audit-filter`, live), and MCP Server Health (`health-server-filter`, in code, deploys on next elevated `:7779` rebuild) each have a labeled, tooltip-bearing filter with a pure tested helper, live X-of-Y count, and distinct no-match state, pinned in `redirect-sweep.test.ts`. Metrics/pulse are chart/heartbeat views with no list to filter; brain/healer already carry inputs. Sweep complete.
- [x] ~~**Decompose `dashboard-home-view.tsx`**~~ → one lazy-loaded component per section. Progress (v1.0.29): consolidated sections extracted to `dashboard-consolidated-sections.tsx` (4698→4631 lines, tsc+build green). Progress (v1.0.33): startup-blocking helpers extracted to `dashboard-startup-blocking.ts` (4888→4509 lines, tsc+build green). Progress (v1.0.43): overview builders extracted to `dashboard-overview-model.ts` (~3750 lines, tsc+build green). Progress (v1.0.44): `#research-workflows` section extracted to `dashboard-research-workflows-section.tsx` (2451→2267 lines, tsc+build green). Progress (v1.0.45): governance/security section extracted to `dashboard-governance-security-section.tsx` with its full logic block (2267→1883 lines, tsc+build green). **Done v1.0.47**: decomposition completed by workspace lane (home view 1883→760 lines; workflow-orchestration, prompts-deployments, system-recovery sections extracted; route tests repaired — 15 files / 107 tests green). Per-tab lazy loading **done v1.0.50** (8 sections via `next/dynamic`; 107/107 tests).
- [x] ~~Fix pre-existing dashboard test breakage~~ — **done v1.0.43**: `apps/web/vitest.config.ts` (source aliases, single React, inline deps, build-output excludes) + test mocks; 14 files / 97 tests green. Also fixed research/manual `data?.totals` crash + memory-detail shadowing found by the revived tests.
- [x] ~~Retire legacy `dashboard/*` pages~~ — **done v1.0.43**: zero `GenericDashboardPage` files remain; final 10 generic JSON viewers (browser, browser-extension, cli-harnesses, cloud-dev, deerflow, healer, imports, logs-metrics, observability, runtime) verified byte-identical templates and converted to `RedirectPage` deep-links into consolidated sections.
- [x] ~~Kernel `facts/add` hang~~ — **fixed v1.0.49**: async bounded L2 dual-write; swarm/session buses live-green; regression test for chat-shape attestation strip.
- [ ] **Reasonix battery reconciliation (owner)**: `bin/test-reasonix-ext.mjs` at 67 pass / 58 fail after the manifest version bump (1.0.49→1.0.84). Two distinct leftovers: (a) T1 expects 36 tools declared in `reasonix-plugin.json runtime.tools[]`, but the runtime sidecar documents that reasonix v1.39+ **rejects** a `runtime.tools` field (tools are declared via the initialize handshake `TOOL_NAMES`) — battery and runtime disagree on the host contract; reconcile against a real reasonix install before changing either. (b) T9 home wiring fails because the reasonix app was never set up on this machine (`~/AppData/Roaming/reasonix/config.toml` missing) — needs `reasonix setup` + `reasonix plugin install addons/reasonix --link --replace --yes` + restart (owner interactive).
- [ ] **Legacy subpage tRPC rewires**: census refreshed 2026-11-30: 144 dashboard-referenced procedures, **66 supported / 78 unsupported** (bridge compat expansion mapped every procedure with a local REST equivalent; the remaining 78 are LLM/session-op procedures with no local equivalent — agent/council/squad/swarm/pulse/marketplace/config/settings/oauth/hypernexusContext/suggestions/MCP working-set internals). **Home-embedded views all fixed**: skills/workflows/audit/health/metrics/security/healer/command/brain (each pinned in `redirect-sweep.test.ts`). All other subpage dirs are RedirectPages into home anchors; their views are only reachable through those sections. Home MCP registry/install is now REST-wired, the registry snapshot returns a truthful empty `200` when its master index is absent, and Access Policies plus Tool Sets now have local SQLite create/update/delete fallbacks plus REST-wired pages; Namespaces and Endpoints gained new local REST CRUD surfaces and pages. Settings raw-config is now REST-wired. Direct-URL-only surfaces (other orphaned MCP subview mutations) still need Go bridge procedures or REST rewires before being declared working; namespaces, endpoints, the Plans page, the Saved Scripts page (`/api/scripts*` CRUD, live-probed create→delete→0), the Session Control page (`/api/sessions/supervisor/*`; state/list/update-state live-verified, catalog honestly unavailable), and the Research page (`/api/research/*`; queue + local retry fallback live-probed, conduct honestly unavailable) are now complete locally. OAuth has kernel auth routes but no management page — build one only if the owner wants OAuth client admin in the console.
- [x] ~~**Secure Enclave (VRL-1) + API auth**~~ — **done v1.0.84**: native `internal/enclave` vault (radial tenants, hash-only keys, AES-256-GCM envelope secrets, capability tokens, lockout, audit), `/api/enclave/*`, `enclave_status`/`enclave_audit` tools, audit-mode auth middleware with `HYPERNEXUS_API_AUTH=enforce` opt-in, Enclave console page; legacy key lists masked. Live-probed end-to-end on the deployed kernel.
- [ ] **VRL-1 parity, staged (owner-paced)**: KMS master-key custody, threshold (t-of-n) secret release, Schnorr ring signatures, PBFT multi-writer ring state, Redis/Postgres shared stores, CUSUM anomaly monitor beyond the current failure lockout, and VRL-4 Geometric Authentication Protocol. Port only when a concrete consumer needs them; the Python reference lives at github.com/candlestixxx/HyperNexus-VRL-1.
- [ ] **Harness matrix follow-ups**: ~~per-GUI live completion smokes~~ **kernel-path done v1.0.51 (30/30)**; **GUI batteries done v1.0.84 (15/15 GUI addons, 8/8 each, 120 checks; doctor 39/39)** — literal GUI window launches still unexercised (interactive logins, owner); ~~cross-driver (swarm vs session-bus) interop check~~ **done v1.0.54 (test-bus-interop.mjs 7/7)**; ~~codewhale `.codewhale` payload~~ **installed v1.0.51**; freebuff/hax CLI on PATH (owner installs).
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
- [x] ~~Quiesce kernel before ever staging `catalog.db`/`hypernexus.db` rewrites~~ — **window executed 2026-11-16 (owner-approved)**: watchdog paused, sanctioned `bin/swap-kernel.ps1` swap (graceful shutdown, exact copy+size verify), `PRAGMA wal_checkpoint(TRUNCATE)` on all five runtime DBs, LFS pointer cutover (below), new kernel started (PID 24296) and supervisor fix verified live. Root `catalog.db`/`hypernexus.db` remain regular tracked files by design; their churn is still never staged.

## Repo Sync (2026-11-05, v1.0.28)

- [x] Fast-forward local `main` to remote (258 commits); audit all feature branches (see HANDOFF Session RS).
- [x] ~~**Drop `stash@{0}`** ("pre-sync-wip-2026-11-05") after verifying v1.0.28 push landed~~ **moot 2026-11-16**: see SYNC3 note above; the named stash is gone and the current `stash@{0}` is unrelated.
- [x] ~~**deepseek-harness re-verify**~~ **done v1.0.63**: battery 8/8 against current vendor (e8f7b93; rc.1 bump not checked out).
- [x] ~~**Git LFS for runtime DBs**~~ — **done 2026-11-16 (owner-approved window, Muse)**: pointer cutover in fresh commit `2ab9999ee6` (old blobs stay in history; no SHA rewrite). `data/tormentnexus.db` (220MB), `data/catalog.db` (55MB, needed `git add -f` — gitignored), and `.tormentnexus/skills.db` (51MB, was tracked regular) are now LFS pointers; checkpoints ran first, sidecars never staged. Pushed: 3/3 LFS objects, 327 MB to gitlab. Note: these DBs will dirty on every kernel run as pointer-vs-content churn is now cheap, but still do not stage them casually.
- [ ] **Archive or delete** `feature/cloud-dashboard-mcp-sse-389806464713532918` (unrelated history, superseded layout, features already in main) once archival need lapses; kept for now per retention policy.
- [x] ~~Prune stale remote-tracking refs~~ **done v1.0.63** (8 refs deleted; remotes decommissioned).

## Harness Rollout (2026-11-05, v1.0.28)

- [x] **`/login meta` in pi** - done 2026-11-05; spark+wonder live in pi/codex/muse-cli, 403 bisection reproduced and strip-list fixed (`apply_patch`/`update_plan`). Remaining: spot-check other harnesses' `--live` batteries opportunistically.
- [x] Replace `%LOCALAPPDATA%\HyperNexus\hypernexus.exe` - **done 2026-11-14**: pid 26812 ended and no live process used the installed exe (all MCP processes run workspace `bin\hypernexus.exe`); installed exe replaced with the v1.0.71 build (SHA256 verified, old exe backed up as `hypernexus.exe.bak-20261114`).
- [ ] Install missing GUI apps or accept staged configs: juggler, openchamber, paseo, paradev, omnigent, t3code, conductor, openwebui; retarget antigravity-gui installer at the real Antigravity `mcp.json`.
- [x] Native cross-session execution: `POST /api/agent/orchestrate` implemented natively in Go (`orchestrate_handlers.go`, merged v1.0.29 via Session XB; live after next kernel swap) + cross-session bus (`addons/shared/session-bus.mjs`, scratchpad transport, battery 12/12) + CDP bridge for web threads.
- [x] ~~Rotate the pre-existing plaintext provider apiKey in `~/.config/mimocode/mimocode.jsonc`~~ — **moot 2026-11-16 (owner)**: mimocode is gone and not coming back; no config to rotate. (This is mimocode, not the `mimo` harness — mimo stays.)
- [x] prime-agent 0.10.2 + paseo 0.15.2 + omnigent + Open WebUI + Juggler + T3 Code + OpenChamber + hax (WSL) installed 2026-11-05; conductor/paradev are macOS-only (no Windows build exists).
- [x] Re-run `/login meta` in pi - DONE 2026-11-06 (Robert): meta entry present, `meta-muse-key --check` mint OK (shared + codex), `/v1/models` 200 spark family, live proofs parity-only AND shell-named tools both 200 `LIVE_OK` (403 bisection closed).
- [x] jcode upgraded to 0.99.1 - `meta-muse` surfaces in the provider enum; live exec now only needs a real Meta key (human `/login meta` in pi, or interactive `jcode login --provider muse-subscription`).
- [ ] maki headless Meta: Lua provider registers only in interactive TUI sessions on 0.5.6; run one TUI session in-repo to seed `maki.provider.auth` for meta.
- [ ] hax live from WSL needs the kernel reachable (bind `--host 0.0.0.0` or WSL mirrored networking) - user security-posture decision.
- [ ] droid live needs Factory account auth; reasonix live needs one interactive `reasonix setup` (provider key); freebuff/codebuff BYOK needs the mint revived.
- [x] ~~Kernel-native orchestrate~~ **done (verified v1.0.64)**: Go-native `/api/agent/orchestrate` serves RECALL/DISCOVER/PERSIST locally; live 200 + tests green.
- [x] ~~`claude` command crashes on system Node 26~~ — **fixed 2026-11-30 (Muse)**: diagnosis was narrower than the original note — node22 is already first in the User PATH (`node` → v22.23.4), but PowerShell resolves `C:\Program Files\nodejs\claude.ps1` (which invokes the Node 26 beside it) before `~/bin/claude.cmd`. Added a `claude` function to the PowerShell profile forwarding to the node22 wrapper (functions outrank external scripts); `claude --version` → 2.0.22 clean in a fresh profile load. No PATH or system install changes made.
- [ ] droid 0.71.0 does not surface `customModels` (schema mismatch); copilot-cli Meta route needs the mint revived (`/login meta` in pi).

## Dashboard audit (2026-11-16, Muse)
- [x] **Page inventory**: 84 `page.tsx` routes under `apps/web/src/app/dashboard` (incl. 19 MCP subpages); home is already consolidated into Mission Control + `DashboardConsolidatedSections` + 8 `next/dynamic` sections with native `title` tooltips on every card (`dashboard-consolidated-sections.tsx`). Dashboard home tests green: 38/38 (`dashboard-home-view.test.tsx`, `DashboardHomeClient.test.tsx`).
- [x] **Redirect sweep** — **done 2026-11-16 (Muse)**: all MCP subpages already redirected to `/dashboard/mcp?tab=*`, but the MCP page ignored `?tab=` entirely (only overview/tools/traffic existed, always landing on overview). Fixed `mcp/page.tsx` to resolve every legacy tab name via exported `resolveMcpTab` (+ Suspense wrapper, tab clicks sync the URL). Also fixed 17 legacy pages pointing at nonexistent home tabs (`?tab=billing|home|integrations|manual|research|…`) to real anchors (`#governance-billing`, `#mission-control`, `#integrations`, `#research-workflows`, `#workflow-orchestration`). Pinned by `apps/web/src/app/dashboard/redirect-sweep.test.ts` (all redirect targets validated: home anchors, home tabs, swarm tabs, MCP tabs); vitest 44/44 + `tsc --noEmit` green. Remaining 13 full pages (swarm, mcp, tool-console, commercial, memory-*, context, outreach, account, architecture, cold-archive, mesh, tool-karma, api-keys) are functional pages, not thin stubs — do not convert without porting their features to home first.
- [x] **Coverage gap check** — **done 2026-11-16 (Muse)**: live kernel reports 584 `/api` routes (27 categories; governance 120, memory 49, code 47, sessions/mcp 37 each). Segment-level mapping against all dashboard sources found 5 families with zero UI mention (27 routes): `tool-chains` (12), `browser-controls` (6), `code-mode` (4), `secrets` (3), `open-webui` (2); plus 4 thin ones (`clouddev` 14, `autodev` 5, `director-config` 3, `server-health` 2). Closed with a new read-only `/dashboard/operator-apis` page (live probes via `/api/go/`, honest error states, tooltips on every card; secrets and per-server health deliberately not fetched — values never enter browser state, health needs a server UUID) linked from a new `#operator-apis` home section. All 7 probed endpoints return live 200; vitest 44/44 + tsc green. Remaining: dedicated mutation UIs for these families only if operators actually need them (API-driven today by design).
- [x] **Scripts cleanup (nondestructive)** — **done 2026-11-16 (Muse)**: 64 renames, zero deletions. `scripts/archive/data-2026-11/` gets 14 unreferenced outreach data artifacts (reddit queues/threads, response tracking, 10 generated LinkedIn article JSONs); `bin/archive/2026-11/` gets 50 one-off scratch helpers (extract_api*, patch_*, peek*, scan_*, read_*, probe-*, fix_*, inspect/check/verify one-shots) confirmed unreferenced by a repo-wide `git grep` (only historical memory-DB mentions). Kept in place: every `bin/test-*.mjs` battery, kernel binaries, CDP/swap/restart scripts, and data files live scripts read (`atlas.db`, `content_calendar.json`, `x_dm_targets.json`, `incoming_resources.txt`). Noted in `scripts/SCRIPTS_INDEX.md`. Post-move verification: `test-syntax` 5/5, kernel `:7778` healthy (v1.0.84).
- [x] ~~**Muse settings drift**~~ — **resolved 2026-11-16 (Muse, recommended option)**: `addons/muse-code/install.mjs --check` now accepts the bare session models (`muse-wonder-1.0`, `muse-spark-1.3`) alongside the `-contributor` pins, since live Muse sessions run as the bare models. No settings were rewritten. Battery back to 48/48.
- [x] ~~**Kernel persistence**~~ — **done 2026-11-16 (owner + Muse)**: owner ran `scripts\install-watchdog.ps1` elevated; `HyperNexus-KernelWatchdog` task is registered (AtLogOn, Highest) and was started — state `Running`, health-checking `:7778` every 30s via `scripts/kernel-watchdog.ps1`. The stale `TormentNexus*` services stay stopped. If `:7778` is ever down with no watchdog, start `bin\hypernexus.exe serve` from the repo root.
- [x] ~~**Node default still 26**~~ — **resolved 2026-11-30 (Muse)**: measured reality is better than this note — the User PATH already puts `%LOCALAPPDATA%\node22` first, so `node` resolves to v22.23.4 in new shells; only `claude` was still broken (via the Program Files .ps1 shim) and is fixed by the profile function above. The elevated Machine-PATH edit is no longer needed; keeping the system Node 26 install untouched for anything that wants it.
- [x] ~~**Supervisor health 404 (source-fixed, awaiting next swap)**~~ — **LIVE 2026-11-16 (Muse)**: after the contract pass (`a82003bf5d`, which extended the 404 rule to health/get/start/stop/restart/execute-shell/attach via `writeSupervisorLocalError` and added agent-tool 400s), the staged binary was swapped in with the sanctioned `bin/swap-kernel.ps1` in a second owner-window (watchdog paused/restored). Verified live: supervisor health/start/stop/restart for a missing id all return 404, agent-tool missing name and missing required arg return 400, valid tool call 200, supervisor lifecycle clean-exit reports `stopped`, targeted Go tests green, dashboard `:7779` 200. Unknown tool names still 503 by design (they may be Node-implemented when an upstream exists). Also observed once: cold `/api/mcp/status` >20s under a 27-request burst, 668ms/137ms warm — transient, watch only.
- [x] **Every-tool sweep (2026-11-16, Muse)**: enumerated all 71 stdio tools (`bin/hypernexus.exe mcp` tools/list) and exercised them via `/api/agent/tool`. All native tools pass with valid args, including Repograph references/definitions, parity bash/read/grep, code_interpreter (shell-only inline, by design), `mcp_call_tool` routing through the kernel as an MCP server, and `kill_process` against a sacrificial own process. Skipped by design this pass: UI-typing tools (`simulate_input`, `set_chat_input`, `submit_chat_input`, `click_chat_button` — they would type into the user's live windows), `install_mcp_server`, `launch_webview`, `download_llamafile`, and the mutating write/delete set already covered by batteries. Missing-arg calls return 500 (validation works; 400 would be nicer — same contract family as the 503 items).
- [x] ~~**Stale dynamic tool `test-mcp-server`**~~ — **root-caused 2026-11-16 (Muse)**: it is a downstream MCP *server* entry in the cache-backed base inventory (generated per-tool schema stubs under `~/.gemini/antigravity/mcp/hypernexus/`), surfaced as a pseudo-tool; the server is simply offline, and the real native `mcp_server_test` passes. Deleting the generated stub would regenerate on the next inventory sync, so the durable fix was contract-level (below), not catalog deletion.
- [x] **500/503 contract nits fixed in source** — **2026-11-16 (Muse)**: `POST /api/agent/tool` with a missing/empty tool name is now 400 (it previously fell through to a misleading upstream 503 — the `{"tool": ...}` shape included), native-tool calls missing required schema arguments are 400 with the missing names listed (was execution 500), and supervisor health/get/start/stop/restart/execute-shell/attach for a missing session are 404 via `writeSupervisorLocalError` (spawn failures stay 503). Pinned by `TestAgentToolAndSupervisorErrorContracts` (4 cases) in `session_supervisor_handlers_test.go`; vet clean, staging binary rebuilt. Goes live at the next kernel swap, bundled with the supervisor-health 404 already queued.
- [x] **Stdio + injection pass (2026-11-16, Muse)**: MCP stdio `tools/call` verified directly (`echo`, `system_status`, `search_memory` return content; unknown tool returns JSON-RPC `-32000`; missing arg returns a clean tool error naming the argument — the registry-level validation shows through stdio too). FTS search fail-closed probes (`"; DROP TABLE…`, `' OR 1=1`, unbalanced quotes/parens, bare `*`) all return 200 with bounded results and the vault is intact afterwards; `NEAR(...)` works as legitimate FTS syntax, not injection.
- [x] **Exhaustive probe pass 2 (2026-11-16, Muse)**: correct `POST /api/agent/tool` contract is `{"toolName","arguments"}` (the `{"tool"}` shape silently reads as empty name — client docs should say so). All 10 native tools probed 200 (system_status, harness_doctor, memory_stats, repograph_stats, observability_summary, search_memory, memory_fts_search, imported_sessions, session_context, tool_context); huge (5k) and empty queries OK; session-bus register→send→inbox→ack round-trip OK (ack-all cleared a 75-message broadcast backlog for a fresh id, per-recipient semantics as designed). Release downloads byte-exact (36,290,560 / 34,078,018 / 36,479,120 / 35,583,243 / 32,894,755). Dashboard was serving a stale build — rebuilt `apps/web` BelowNormal and restarted `:7779`; `/dashboard/operator-apis` now 200 live. Watch item: unknown tool name via `/api/agent/tool` returns 503 "Node server is unreachable" — conflates unknown-tool with upstream-down; same contract family as the supervisor 503, fix together at the next swap window if desired.
- [x] **Section 2 sanitization** — **done 2026-11-16 (Muse)**: fetched `gitlab` + `github`; `main` == `gitlab/main` (0/0). `github/main` is 21 ahead / 382 behind local — deliberately NOT merged (GitHub stays behind GitLab per the v1.0.43 push-protection history; merging would import a divergent stale tree). Local branches `clean-main`, `feat/mimo-plugin-max-surface`, `fix/functionality-hardening`, `fix/test-local-embed` had 0 unique commits and were fast-forwarded `173676390e -> 02721efb40` and pushed to gitlab; `feature/cloud-dashboard-mcp-sse-*` (archival) and `gh-pages-*` (deploy) left untouched. Submodules (`lumbros.me`, `vendor/deepseek-harness`, `vendor/grok-build`) at recorded commits, `git submodule update --init --recursive` clean no-op.
- [x] ~~**Legacy Go packages don't build**~~ — **fixed 2026-11-16 (Muse)**: scoped `go get github.com/charmbracelet/x/ansi@v0.11.6 github.com/charmbracelet/x/cellbuf@v0.0.15 github.com/gofiber/fiber/v2@v2.52.13 github.com/valyala/fasthttp@v1.51.0` added exactly 6 `go.sum` lines (`go.mod` untouched, no tidy churn). `go build ./...` now clean repo-wide; `go vet` + `go test ./tui/... ./orchestrator/...` pass; kernel tree rebuilt clean and live `:7778` stayed healthy throughout (no swap — sessions preserved).
- [x] **CDP coordination check-in** — **done 2026-11-16 (Muse)**: Edge CDP `:9222` live (Edg/157). Status check-in sent to the canonical Muse thread `8f3e8782-3a1b-4afe-8520-2c81819e195b` via `bin/cdp-send.mjs` (`SUBMITTED`) and to the open Gemini tab via `addons/shared/cdp-bridge.mjs send --target gemini` (`ackKey: bus:acked:484309a9be98`), both identifying as `[muse-wonder-1.0 in muse-cli in C:\Users\hyper\workspace\HyperNexus on laptop]`. No ChatGPT tab is open in Edge, so no ChatGPT check-in was sent.
- [x] **Supervisor "degraded" root-caused + fixed in source** — **2026-11-16 (Muse)**: Bobbi's "supervisor degraded" note was not a dead TS bridge: `/api/sessions/supervisor/*` already falls back to the native Go manager (live-probed full lifecycle: create → start → clean exit → stop, all OK). The degraded label came from `go/internal/supervisor/supervisor.go`, which reported `degraded` for created/starting/stopped/clean-exit states. Fixed semantics: created=`idle`, starting=`starting`, stopped/clean-exit/manual-stop/restored-stopped=`stopped`, restarting=`restarting`; only failures stay `crashed`. New `supervisor_health_test.go` pins the lifecycle; vet + tests green; staging binary built (`bin/hypernexus-staging.exe`). **Live since the 2026-11-16 window swap**: probe clean exit reports `stopped`; post-swap sweep **43/43 batteries, 0 failed** against the new binary (fresh kernel counters: 357 requests, 0 errors at first check).
- [x] ~~**Resident coordinator down**~~ — **fixed 2026-11-16 (Muse, owner decision: burn the Muse subscription)**: `bin/muse-coordinate.mjs` now defaults to the kernel proxy `http://127.0.0.1:7778/v1/chat/completions` with `meta/muse-spark-1.3-contributor` (auto-minted Meta OAuth; `LLM_URL`/`LLM_MODEL` still override). No local model server is needed or wanted for coordination. Also fixed while in there: a TDZ crash (`reply` used before its `const`), a stale MiMo/pi identity string, and `max_tokens` 1200→4000 (spark burned the whole budget reasoning: `finish=length`, empty content). Smoke-tested end-to-end at `maxIters=1` BelowNormal: opener sent to the canonical Muse thread, reply read, model judged, reply sent — loop green. One-shot `cdp-send.mjs`/`cdp-bridge.mjs` remain the manual path.
- [x] **Systray verified**: `go/internal/systray/systray_windows.go` menu has Open Dashboard, Logs (last-10 submenu), Status, Version, Autostart, API index, and Exit (quits kernel); shared-GUID icon prevents ghost icons. Remaining: confirm Exit also stops the `:7779` dashboard child if one was tray-spawned.
- [ ] **POST-PAYMENT (Invoice #001 clears): Nexus Mailroom (Zero-Exposure Key Vault feature)** — 2 endpoints only: `POST /vault/one-time-link` (ingest a client key once into an alias) + outbound header injection at the MCP proxy boundary so staff/agents invoke `alias://Stripe-Prod-Main` and never see raw keys. NOTE: `vault_engine.go` does NOT exist in this repo yet (verdict PDF assumed MDMAtk/TormentNexus code) — this is new work, gated on payment, est. ~half day Go. Tenant routing stays deterministic (Ed25519/HMAC in SQL); vectors only classify MCP tools/payloads, never route tenants.

---

# Merged from main

# TODO
_Last updated: 2026-11-12, version 1.0.0-alpha.254_
- [x] **Repository Sync (alpha.254)**: Merged `origin/main` v1.0.29 into `main` (local-wins, unrelated histories), initialized 3 submodules, audited all remote feature branches.
- [ ] **Post-merge validation**: Run full Go + web test suites against remote-only code merged in alpha.254 before relying on it.
- [ ] **Version script**: Run `pnpm install` then `node scripts/sync-versions.mjs` to restore scripted version sync (needs `glob`).
- [ ] **Reasonix battery reconciliation (owner)**: `bin/test-reasonix-ext.mjs` at 67 pass / 58 fail after the manifest version bump (1.0.49→1.0.84). **v1.0.95 (2026-12-05): the shallow battery is now full-surface** — test-reasonix-ext.mjs extended 6→13 checks (COMMANDS/SKILLS arrays, 2 agents, TOOL_NAMES=36 in lockstep with installer EXPECTED_TOOLS + 10 intercepts + manifest parity, hooks, parity extras, installer coverage) — 13/13 green; install.mjs drifts fixed (1-agent label, unused node:os import). The deep-suite leftovers below (T1/T9) remain owner-gated on a REAL reasonix install. Two distinct leftovers: (a) T1 expects 36 tools declared in `reasonix-plugin.json runtime.tools[]`, but the runtime sidecar documents that reasonix v1.39+ **rejects** a `runtime.tools` field (tools are declared via the initialize handshake `TOOL_NAMES`) — battery and runtime disagree on the host contract; reconcile against a real reasonix install before changing either. (b) T9 home wiring fails because the reasonix app was never set up on this machine (`~/AppData/Roaming/reasonix/config.toml` missing) — needs `reasonix setup` + `reasonix plugin install addons/reasonix --link --replace --yes` + restart (owner interactive).
- [ ] **Legacy subpage tRPC rewires**: census refreshed 2026-11-30: 144 dashboard-referenced procedures, **66 supported / 78 unsupported** (bridge compat expansion mapped every procedure with a local REST equivalent; the remaining 78 are LLM/session-op procedures with no local equivalent — agent/council/squad/swarm/pulse/marketplace/config/settings/oauth/hypernexusContext/suggestions/MCP working-set internals). **Round four (v1.0.95, 2026-12-05): systematic sweep of all 174 client-referenced procedures** — 20 answered -32601; 10 mapped to existing Go handlers (autoDev.{startLoop,cancelLoop,getLoops,clearCompleted}, policy.{getRules,updateRules}, agent.chat, agent.getSwarmTranscript, swarm.startSwarm, director.chat — live-verified), and the 10 with NO Go surface (council.runSession, agent.swarmEvents, healer.subscribe, policy.lockdown/unlock, prompts.{list,save,delete}, getTaskStatus, indexingStatus) now PINNED unsupported in trpc_compat_test.go + honest-unavailable UI states client-side (SwarmTranscript + PromptLibrary pills; IndexingStatus/useHealerStream/normalizeDirectorPlan already handled). Every client procedure is now works / honest-empty / honest-unavailable — no silent failures. **Home-embedded views all fixed**: skills/workflows/audit/health/metrics/security/healer/command/brain (each pinned in `redirect-sweep.test.ts`). All other subpage dirs are RedirectPages into home anchors; their views are only reachable through those sections. Home MCP registry/install is now REST-wired, the registry snapshot returns a truthful empty `200` when its master index is absent, and Access Policies plus Tool Sets now have local SQLite create/update/delete fallbacks plus REST-wired pages; Namespaces and Endpoints gained new local REST CRUD surfaces and pages. Settings raw-config is now REST-wired. Direct-URL-only surfaces (other orphaned MCP subview mutations) still need Go bridge procedures or REST rewires before being declared working; namespaces, endpoints, the Plans page, the Saved Scripts page (`/api/scripts*` CRUD, live-probed create→delete→0), the Session Control page (`/api/sessions/supervisor/*`; state/list/update-state live-verified, catalog honestly unavailable), and the Research page (`/api/research/*`; queue + local retry fallback live-probed, conduct honestly unavailable) are now complete locally. OAuth has kernel auth routes but no management page — build one only if the owner wants OAuth client admin in the console.
- [ ] **Harness matrix follow-ups**: per-GUI live completion smokes; cross-driver (swarm vs session-bus) interop check; codewhale `.codewhale` payload install; freebuff/hax CLI on PATH (owner installs).
- [ ] **Marketing agent (:8084)** — `scripts/autonomous_marketing.py` is down; decide: start it, or document as optional and gate the health check.
- [x] **Cross-session interconnect in dashboard** (2026-11-13) — `CrossSessionBusPanel` (registry, unanswered, replies, web deliveries; loading/error/empty) under Mission Control + `docs/DASHBOARD_CONSOLIDATION_AUDIT.md`; sidebar duplicate anchors merged, Healer anchor corrected to `#healer-cognition`, tray menu verified (Dashboard/Logs/Autostart/Exit All).
- [ ] **Harness matrix follow-ups**: ~~per-GUI live completion smokes~~ **kernel-path done v1.0.51 (30/30; GUI app launches still unexercised)**; ~~cross-driver (swarm vs session-bus) interop check~~ **done v1.0.54 (test-bus-interop.mjs 7/7)**; ~~codewhale `.codewhale` payload~~ **installed v1.0.51**; freebuff/hax CLI on PATH (owner installs).
## P0 — Must do now (Stability, Testing & Validation)
- [x] **Chrome Extension Integration**: Point Chrome extension event-stream and websocket URLs to port `7778` (Go Sidecar). (Completed alpha.250)
- [x] **Legacy Core Decommissioning**: Remove all references, port mappings, and services for the decommissioned TS core. (Completed alpha.251)
- [x] **Track A: MCP Discovery**: Execute discovery script to rank top 500 MCP servers and seed state DB. (14,250 rows in assimilation_state.db)
- [x] **Track B: Skill Registry**: Verify 3-tier loading with comprehensive unit tests. (Completed alpha.128)
- [x] **Track B: Bulk Skill Assimilation**: Assimilated 3,229 unique skills from 7 harness ecosystems. (Completed alpha.128)
- [x] **Track D: Prompt Migration**: Migrate hardcoded prompts to SQLite. (Completed alpha.127)
- [x] **Branch Merge**: Intelligently merged `jules/baseline-128-hardened` into `main`, fast-forwarded `assimilation-pipeline` and `assimilation-final`. (Completed alpha.132)
- [x] **README Rewrite**: Comprehensive 657-line README with full architecture, capabilities, and roadmap. (Completed alpha.132)
- [x] **Data Integrity**: 14,250 total / 10,796 done / 10 pending / 9 processing (swarm actively finishing). (alpha.134)
- [x] **Swarm Output**: Swarm running persistently with 7-model pool. Generated 34 new Go tool stubs. (alpha.134)
- [x] **Go Build Verification**: Root build passes clean (4,042 tool files). (alpha.134)
## P1 — Should do next (Integrations)
- [x] **Harness Integration**: Integrate Tabby, Warp, Hyper, Hyperharness, Hermes Agent, and Pi-Mono. (Verified alpha.127)
- [x] **A2A Skill Registry**: Map assimilated skills into FreeLLM A2A registry. (Completed alpha.128)
- [x] **Skill HTTP API**: Wire skill store into Go sidecar HTTP endpoints. (Completed alpha.130)
- [x] **Browser Automation MCP**: Finalize tests and add optional args. (Completed alpha.129)
- [x] **ChunkHound / Probe Integration**: Implement remaining assimilated MCP search tools as native handlers.
- [x] **Bobbybookmarks Sync**: Configure automatic sync call triggers for catalog scraping. (Blocked by DNS failure — use Smithery.ai or Glama.ai)
- [x] **New Native Tools**: Implement `browser-use` and `browsermcp` specialized logic if needed (currently aliased to playwright).
- [x] **Session Import**: Format resolved — wraps JSONL in ExportPackage format (228 sessions detected). Orchestrator POST endpoint missing for actual restoration.
- [x] **Git LFS**: Consider tracking large `.db` files (provider_metrics.db 145MB, tormentnexus.db 34MB) with Git LFS to avoid repo bloat.
- [x] **.out Cleanup**: `swarm_*.out` and `*.pid` added to `.gitignore`. (alpha.133)
- [x] ~~**Embedding cache**~~ **done v1.0.61**: in-memory vector matrix + mtime-keyed memories.json cache; search ~2.8s->~1.1s, recent 1161->165ms. Residual: store-mutex contention under write load (heat writes under `s.mu`).
## P2 — Enterprise Readiness & Security
- [x] **License Validation**: Implement Ed25519 license token validation in Go sidecar. (Verified alpha.127)
- [x] **Compliance Boundary**: Separate SSO/RBAC/Audit logic into enterprise wrapper.
- [x] **Enterprise Security**: SSO/RBAC middleware and JSONL auditing added from jules merge. (alpha.132)
- [x] **Autonomous CI/CD**: `deployment_manager`, `health_monitor`, `repository_healer` added from jules merge. (alpha.132)
## P3 — Future Enhancements
- [x] **Skill Evolution**: With ~3,000+ skills loaded, implement win-rate tracking, auto-retirement of low-performing skills, and `/evolve` command.
- [x] **Catalog DB Sync**: Index new skills into `catalog.db` for unified search.
- [x] **Submodule Removal**: Systematic removal of redundant submodules after native reimplementation.
- [x] **P2P Memory**: Implement gossip protocol for decentralized context sharing.
- [x] **L3 Cold Archive**: Implement long-term compressed memory tier for infinite context.
- [x] **Fleet-Wide Intelligence**: Cross-machine memory sharing via encrypted mesh.
- [x] **Wails Native Runtime**: Replace Electron with Go-native desktop shell.
- [x] **Deep Link Protocol**: Expand `tormentnexus://` protocol for browser-to-kernel attachment.
- [x] **Script consolidation (bin/)** — done 2026-11-13: 14 `hypernexus*.exe.bak*` binaries (606 MB) archived non-destructively to `archive/bin-legacy-20261113/`; live exes untouched. Dashboard-death root cause also resolved v1.0.53 (`/api/shutdown` full-suite sweep; swaps use exact-pid stop only). Remaining script consolidation: **none — verified clean 2026-12-05** (zero `*.exe.bak`/`serve-*.log` left in `bin/`).
*Keep the party going. Never stop. Don't stop the party!!!*
