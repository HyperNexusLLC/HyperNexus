# ROADMAP — HyperNexus

> **Vision:** Make HyperNexus the "WordPress of AI" — easy to install, infinitely extensible, and the default choice for anyone who wants to give their AI persistent memory and tools.

---

## 💰 Pricing Strategy

### One Package: $50/Seat/Year

| | Details |
|---|---|
| **Price** | $50/seat/year |
| **Includes** | Local license + cloud hosting |
| **Local License** | Lifetime (never expires) |
| **Cloud Hosting** | 1 year included |
| **Cloud Renewal** | $25/year (optional) |

### Why This Pricing Works

1. **Simple** — One price, everything included
2. **Affordable** — $4.17/month, less than coffee
3. **No lock-in** — Local license works forever
4. **Low risk** — 30-day money-back guarantee
5. **Predictable** — No surprise charges

### Revenue Projections

| Milestone | Users | MRR | ARR |
|-----------|-------|-----|-----|
| Launch (Month 1) | 50 | $250 | $3,000 |
| Growth (Month 3) | 500 | $2,500 | $30,000 |
| Scale (Month 6) | 2,000 | $10,000 | $120,000 |
| Maturity (Year 1) | 10,000 | $50,000 | $600,000 |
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

## 🎯 Strategic Pillars

### 1. **Distribution** — Be Everywhere

- GitLab (primary), GitHub (mirror)
- Docker Hub, npm, Homebrew
- VS Code Marketplace
- One-click install on any platform

### 2. **Community** — Build the Ecosystem

- MCP tool marketplace
- Discord community
- Open contribution model
- Plugin/extension system

### 3. **Product** — Solve Real Problems

- Persistent AI memory (L1/L2)
- 20,000+ MCP tool routing
- Multi-agent coordination
- Cloud sync and collaboration

### 4. **Monetization** — Sustainable Growth

- **Local License:** $50 lifetime
- **Cloud Subscription:** $5/month
- **Enterprise:** Custom pricing (SSO, RBAC, SLA)
- **Training:** Certification program

---

## 📅 Timeline

### **Phase 1: Launch** — July 2026

**Goal:** Public launch, first paying customers

| Week | Task | Status |
|------|------|--------|
| 1 | Cloud infrastructure deployed | ✅ |
| 1 | GitLab CI/CD pipeline | ✅ |
| 1 | SSL and monitoring | ✅ |
| 2 | Cloud landing page | 🔄 |
| 2 | Pricing page + Stripe | ⏳ |
| 2 | Product Hunt launch | ⏳ |
| 2 | Reddit/HN posts | ⏳ |

**Deliverables:**

- [x] Cloud API running at cloud.hypernexus.site
- [x] 14 services on Hetzner
- [x] CI/CD with auto-deploy
- [ ] Landing page with pricing
- [ ] Stripe checkout flow
- [ ] Product Hunt page

---

### **Phase 2: Growth** — August 2026

**Goal:** Build community, improve product, scale

| Task | Priority | Impact |
|------|----------|--------|
| MCP client examples | P0 | High |
| API documentation | P0 | High |
| VS Code extension | P0 | High |
| Community Discord | P1 | Medium |
| Video tutorials | P1 | Medium |
| Blog series | P1 | Medium |
| Enterprise outreach | P2 | High |

**Metrics:**

- 500+ GitLab stars
- 50 paying customers
- $500 MRR
- 50+ Discord members

---

### **Phase 3: Scale** — Q4 2026

**Goal:** Enterprise adoption, team features

| Task | Priority | Impact |
|------|----------|--------|
| Team accounts | P0 | High |
| SSO/SAML integration | P0 | High |
| Audit logs | P0 | Medium |
| Custom domains | P1 | Medium |
| White-label support | P1 | High |
| Mobile companion app | P2 | Medium |

**Metrics:**

- 5,000+ GitLab stars
- 500 paying customers
- $5,000 MRR
- 1+ enterprise pilot

---

### **Phase 4: Maturity** — 2027

**Goal:** Market leader, sustainable business

| Task | Priority | Impact |
|------|----------|--------|
| Plugin marketplace | P0 | High |
| Training certification | P0 | Medium |
| International expansion | P1 | Medium |
| Acquisition readiness | P2 | High |

**Metrics:**

- 20,000+ GitLab stars
- 2,000 paying customers
- $20,000 MRR
- Profitable operations

---

## 🏢 Enterprise Value Proposition

### Why Corporations Should Pay

**Problem:** Every developer using AI tools (Cursor, Claude, Copilot) has:

- No persistent memory between sessions
- No shared knowledge across team
- No audit trail of AI actions
- No sandboxing of tool execution
- No compliance controls

**Solution:** HyperNexus provides:

- ✅ Persistent memory that survives sessions
- ✅ Team-wide knowledge sharing
- ✅ Full audit logs of all AI actions
- ✅ Sandboxed MCP tool execution
- ✅ SSO/RBAC for compliance

### ROI for Enterprises

| Metric | Without HyperNexus | With HyperNexus | Improvement |
|--------|-------------------|-----------------|-------------|
| Context setup time | 15 min/session | 0 min (automatic) | 100% |
| Knowledge reuse | 0% (lost each session) | 80%+ | ∞ |
| Debugging time | 2 hours/issue | 30 min/issue | 75% |
| Onboarding new devs | 2 weeks | 3 days | 70% |
| AI tool compliance | None | Full audit trail | 100% |

### Corporate Pricing (Custom)

| Tier | Users | Price | Includes |
|------|-------|-------|----------|
| **Team** | 5-20 | $500/month | SSO, shared memory, audit logs |
| **Business** | 20-100 | $2,000/month | + RBAC, custom domains, SLA |
| **Enterprise** | 100+ | Custom | + On-prem, air-gapped, dedicated support |

---

## 🔧 Technical Roadmap

### Memory System (Stable)

- [x] L1 Session Memory (ephemeral)
- [x] L2 Semantic Vault (SQLite + vectors)
- [ ] L3 Cloud Sync (encrypted)
- [ ] L4 Team Knowledge Graph

### MCP Ecosystem (Stable)

- [x] 20,000+ servers indexed
- [x] Semantic tool routing
- [ ] Tool marketplace
- [ ] Custom tool builder

### Cloud Platform (Beta)

- [x] User accounts
- [x] Docker provisioning
- [x] MCP Streamable HTTP
- [ ] Memory sync
- [ ] Team collaboration
- [ ] Usage metering

### Agent Coordination (Beta)

- [x] A2A protocol
- [x] Role rotation
- [ ] Persistent agent identities
- [ ] Cross-session learning
- [ ] Agent marketplace

---

## 📊 Key Metrics

### Product Metrics

| Metric | Current | Target (6mo) |
|--------|---------|--------------|
| MCP Servers Indexed | 20,000+ | 50,000+ |
| Native Tools | 50+ | 200+ |
| Supported Agents | 38+ | 50+ |
| Test Coverage | 20% | 80% |
| API Latency (p95) | 50ms | 20ms |

### Business Metrics

| Metric | Current | Target (6mo) |
|--------|---------|--------------|
| Total Users | ~10 | 5,000 |
| Paying Customers | 0 | 500 |
| MRR | $0 | $5,000 |
| Churn Rate | N/A | <5% |
| NPS | N/A | 50+ |

---

## 🎯 Decision Log

| Date | Decision | Rationale |
|------|----------|-----------|
| 2026-07-18 | Migrate to GitLab | Better CI/CD, avoid GitHub vendor lock-in |
| 2026-07-18 | $50 lifetime + $5/month cloud | Impulse-buy pricing, both options available |
| 2026-07-18 | Hetzner for hosting | Cost-effective, good performance |
| 2026-07-18 | MCP Streamable HTTP | Standard protocol, broad compatibility |
| 2026-07-18 | Sandboxed cloud containers | Security, isolation, compliance |
## Milestone 7 — Dashboard Surface Rationalization (2026-11-16 audit, Muse) — ✅ COMPLETED 2026-11-16

- Home is the single Mission Control page (consolidated sections + 8 lazy sections, tooltips on all cards, 44/44 dashboard tests green); the long tail is 84 route files, mostly legacy deep-links.
- ✅ Redirect sweep fixed: `mcp/page.tsx` now honors `?tab=` via `resolveMcpTab`; 17 dead home-tab redirects retargeted to real anchors; pinned by `redirect-sweep.test.ts` (`26b1459b90`).
- ✅ Coverage check: 584 live kernel routes audited; 9 zero/thin-UI families closed with the read-only `/dashboard/operator-apis` page + `#operator-apis` home section (`96b64ca578`).
- ✅ Scripts archive: 64 renames, 0 deletions (`scripts/archive/data-2026-11/`, `bin/archive/2026-11/`); batteries/kernel/CDP scripts and live-read data kept in place.
- Systray (Dashboard/Logs/Status/Autostart/Exit) verified present and sensible. Remaining: dedicated mutation UIs for operator-API families only if operators need them.

## Milestone 6 — Repository Consolidation (✅ COMPLETED & MAINTAINED THROUGH v1.0.72)

- Single-line `main` kept synchronized with `clean-main`, `feat/mimo-plugin-max-surface`, `fix/functionality-hardening`, and `fix/test-local-embed` on `gitlab`; divergent `feature/cloud-dashboard-mcp-sse-*` retained unmerged as historical archive; stale remote refs pruned (`v1.0.63`).
# ROADMAP: TormentNexus Kernel & TormentNexus Dashboard

> Version source of truth: `VERSION`. Every milestone bump commits + pushes with the version in the message.

_Last updated: 2026-11-12, version 1.0.0-alpha.254_

## Completed (v1.0.0-alpha.254)

> SYNC4 (2026-11-11, v1.0.32): all feature branches merged or retained-as-archive; deepseek-harness at v0.2.2-rc.2; live kernel is the installed v1.0.0-b1 build (drift from repo version — see TODO). v1.0.33: dashboard startup-blocking helpers extracted to `dashboard-startup-blocking.ts`; v1.0.34: overview model extracted to `dashboard-overview-model.ts`; v1.0.35: dashboard test suite repaired (97/97 green) + research/manual totals crash fix; v1.0.36: final legacy dashboard pages retired to redirects; v1.0.37: embedding cache for semantic search; v1.0.38: mission-control header extracted to its own component; v1.0.39: integrations section extracted; v1.0.43: docs governance refresh + kernel swap to repo build; v1.0.44: `#research-workflows` section extracted to `dashboard-research-workflows-section.tsx` (home view 2451→2267 lines); v1.0.45: governance/security section + logic extracted to `dashboard-governance-security-section.tsx` (2267→1883 lines); v1.0.47: decomposition completed (760-line home view, 107/107 tests); v1.0.48: systray polish (version header, API-index item, CIM cleanup) + kernel swap to repo build; v1.0.49: harness-matrix fix pass (facts/add hang, attestation strip coverage, wonder in /v1/models, 10 new harness batteries, session-bus swarm floor); v1.0.50: dashboard below-fold sections lazy-loaded via `next/dynamic` (107/107 tests); v1.0.51: GUI kernel-path live smoke 30/30 across all 15 GUI pins; v1.0.52: harness-doctor endpoint (`/api/harness/doctor`, 37 ok / 3 partial of 40 addons).

| Layer | Status |
|---|---|
| Go kernel (:7778) | ✅ running, 49+ tools, systray (fixed ghost + TaskbarCreated) |
| Dashboard (:7779) | ✅ running (Next.js standalone) — **60 legacy page dirs / 4631-line home view (decomposition started v1.0.29: consolidated sections extracted)** |
| MCP server (stdio) | ✅ 58 tools, exposure:direct in pi/mimo |
| pi extension | ✅ 22 tools + 7 commands + 17 hooks (robust, honest, fast) |
| mimo plugin | ✅ 22 tools + 26 hooks (reliability + our features merged) |
| Watchdog | ✅ active (stall-vs-death aware) |
| Ollama | ⚠️ running but `llama-server` binary missing → native embeds dead (we use bundled MiniLM) |
| Marketing agent (:8084) | ❌ not running |

---

## Milestone 1 — Dashboard Consolidation (mostly DONE — polish remains)

**Actual state (verified 2026-10-21):** The dashboard navigation is **already
consolidated** into the single-page model. `nav-config.ts` has 7 value-ordered
sections (Core/Agents/Tools/Knowledge/Infra/Data/Admin), every nav item has a
tooltip, and all hrefs point to `dashboard-home-view.tsx` section anchors
(`#mission-control`, `#memory-graphrag`, `#mcp-registry`, …) — not to the 99
standalone pages. Those 99 `dashboard/*` pages are **legacy/dead** (not linked
from the nav).

`dashboard-home-view.tsx` (4958 lines) has 10 sections; 7 are substantive
(research-workflows 42KB, mcp-registry 18KB, governance-billing 18KB,
memory-graphrag 15KB, healer-cognition 10KB, integrations 8KB, mission-control
7KB) but **3 are thin stubs**:
- `health-metrics` (~676 chars)
- `skills-workflows` (~562 chars)
- `security-audit` (~550 chars)

**Remaining work (narrowed):**
1. Flesh out the 3 thin sections (health-metrics, skills-workflows, security-audit)
   with real content, forms, and tooltips.
2. Decompose `dashboard-home-view.tsx` (4958 lines) → one lazy component per
   section for maintainability.
3. Retire the 99 legacy `dashboard/*` pages (redirect to their home anchors) to
   remove dead weight and stop them reappearing in future navigation work.

## Milestone 2 — Kernel Resilience & Observability
- Embedding cache (in-memory vector matrix) for sub-second semantic search under load.
- Per-endpoint latency histogram exposed to the dashboard.
- Watchdog as a **scheduled task** (survives reboot) — currently a background process only.

## Milestone 3 — Extension Ecosystem Parity
- Port pi's `tn-orchestrate` + `workflow` + `browser` tools to mimo/opencode.
- Autonomous orchestration across harnesses via `addons/shared/hypernexus.manifest.json`.

## Milestone 4 — Data Integrity
- Memory `archive` vs `long_term` semantics — document + expose in UI (search now covers 100%, ranked).
- Backup/restore story for `memory.db` (currently ad-hoc `.bak` binaries, now gitignored).

## Milestone 5 — Production Hardening
- Replace the per-restart kernel deploys with a graceful, zero-downtime reload where possible.
- Full `DEPLOY.md` parity for Hetzner + local.

## Milestone 6 - Repository Consolidation (v1.0.28, 2026-11-05; re-verified v1.0.30, 2026-11-07)
- Single-line `main` reconciled across GitHub + GitLab (258-commit fast-forward); all feature branches audited - the one divergent branch (`feature/cloud-dashboard-mcp-sse-*`) is an unrelated-history archive, retained unmerged. Re-audit 2026-11-07: 0 unique commits on all active branches; all 4 fast-forwarded to `main` (v1.0.30).
- Submodules pinned to latest upstream (`vendor/deepseek-harness` dsh 0.2.2-rc.1); structural map in `docs/SUBMODULES.md`.
- Memory/session state tracked in git (`.hypernexus/`, `.tormentnexus/` state, `.memory/branches/`); runtime DBs pending a Git LFS decision (see TODO.md). Live-kernel DB/archive churn left unstaged until a quiesced snapshot (SYNC3).

### Repository Synchronization & Upstream Merge
- Merged upstream `origin/main` (v1.0.29) into local `main` with local-wins conflict strategy; 22,092 remote-only files integrated, zero conflicts.
- Activated submodules `lumbros.me`, `vendor/deepseek-harness`, `vendor/grok-build` (see `docs/SUBMODULES.md`).
- Audited all remote feature branches: `clean-main`, `feat/mimo-plugin-max-surface`, `fix/functionality-hardening`, `fix/test-local-embed` fully contained upstream.

## Status Legend

- **Stable** — Production-intended, tested, maintained
- **Beta** — Usable, still evolving
- **Experimental** — Active R&D, not dependable
- **Vision** — Directional only

## Completed (v1.0.0-alpha.252)

### 1. Advanced OS Deep Link Schemes
- Implemented `focus`, `search-memory`, and `trigger-tool` protocol routing inside the Go sidecar.
- Wired interactive testing button anchors to the Next.js dashboard UI.

### 2. Configurable Gossip P2P Encryption Override
- Enabled custom shared key configuration via `TORMENTNEXUS_GOSSIP_SHARED_KEY` env overrides.
- Verified all Gossip mesh unit tests pass successfully.

### 3. Multi-Tenant Isolated Compose Realignment
- Configured docker compose and tenant provisioning scripts to deploy isolated companion sidecars and Next.js dashboards on port `7779`.

## Completed (v1.0.0-alpha.251)

### 1. Legacy Core Decommissioning
- Removed all active health checks, service descriptions, and port (`4100`) references in scripts (`verify_dev_readiness.mjs`, `dev_tabby_ready.mjs`), CLI status code, Docker compose files, and dashboard components.

### 2. Browser Extension SSE/WS Re-Targeting
- Re-aligned Chrome extension background connection URLs to point directly to the native Go Sidecar (`7778`) SSE/WS transport.

### 3. Readiness Suite Optimizations
- Implemented tRPC route pre-warming checks to prevent Next.js cold start timeouts during service evaluation.

## Completed (v1.0.0-alpha.132)

### 1. Comprehensive Documentation & Merge (STABLE)

- **README.md Rewrite**: Expanded from 82 lines to 657 lines covering full architecture, capabilities, monorepo structure, Go sidecar, dashboard, MCP ecosystem, memory model, swarm, and API surface.
- **Branch Reconciliation**: Intelligently merged `jules/baseline-128-hardened` into `main`, fast-forwarded `assimilation-pipeline` and `assimilation-final` to merged tip.
- **All Branches Synchronized**: `main`, `jules`, `feat/assimilation-pipeline`, `feature/assimilation-final` all point to `988ec114a`.

### 2. Autonomous Engineering & Orchestration (STABLE)

- **CI/CD Pipeline**: Integrated multi-stage `deployment_manager` (lint, build, test, containerize) via `.github/workflows/autonomous-deploy.yml`.
- **Repository Sync**: Automated dependency management and version alignment via `go/cmd/repo_sync`.
- **Self-Healing**: Native Go `health_monitor` and `repository_healer` for autonomous kernel maintenance.
- **Enterprise Security**: SSO/RBAC middleware and structured JSONL auditing in `go/internal/enterprise/`.

### 3. Dashboard Widgets (BETA)

- **BrowserToolWidget**: Real-time browser automation control panel.
- **VibeCheckWidget**: Code quality and pattern analysis widget.

### 4. Assimilation Scale (STABLE)

- **14,250+ MCP Servers Tracked**: In `assimilation_state.db` with 3,270 pending, 10,796 implemented.
- **3,900+ Native Go Tools**: Replacing external MCP server dependencies.
- **11,024+ Populated Catalog**: In `catalog.db` with verified metadata.

## Completed (v1.0.0-alpha.131)

- **Swarm v7 Recovery**: Generated ~130 new MCP server Go tool wrappers, removed 2,268 lines of obsolete files.
- **Session Import Pipeline**: Validated 49 candidates from `~/.claude` and `~/.aider` artifacts, 586 imported sessions tracked.
- **Version Sync**: All 35 workspace packages synchronized to `1.0.0-alpha.131`.

## Completed (v1.0.0-alpha.130)

- **Skill HTTP API**: Implemented `/api/skills/list`, `/api/skills/get`, `/api/skills/search` with 10 passing unit tests.
- **API Documentation**: Updated `docs/API_ENDPOINTS.md` with skill endpoints.

## Completed (v1.0.0-alpha.129)

- **Browser Automation**: Native `chromedp` handlers (navigate, screenshot, evaluate, click, fill) replacing 5+ separate MCP entries.
- **A2A Skill Registry**: Global singleton with `FindAgentForSkill` helper.

## Completed (v1.0.0-alpha.128)

- **Bulk Skill Assimilation**: 3,229 unique skills from 7 harness ecosystems with Jaccard deduplication.
- **Hardened Kernel**: Restored ~60 swarm tool registrations and verified compilation.

## Completed (v1.0.0-alpha.127)

- **Native Go Tools**: High-performance handlers for `ripgrep`, `anyquery`, `codemod`.
- **E2E Integration Testing**: Formal test suite in `go/internal/tools/e2e_test.go`.
- **API Documentation**: 600+ endpoint reference in `docs/API_ENDPOINTS.md`.

## Completed (v1.0.0-alpha.126)

- **Universal Rebrand**: Case-insensitive refactoring across all source modules.
- **Catalog SQLite Storage**: 11,024 populated MCP servers in `tormentnexus.db`.

## Active Sprint: Phase 8 - Predictive Intelligence & Enterprise Readiness

### A. Track A: Full MCP Assimilation (BETA)

- [ ] Assimilate top 500 MCP servers as native Go modules. (3,900+ done, 3,270 pending)
- [x] Eliminate all external MCP server dependencies and submodules. (Completed alpha.183)
- [x] Native memory MCP tools: add_memory, search_memory, delete_memory, memory_stats wired into tools.Registry and MCP call handler. (Completed alpha.239)

### B. Track B: Skill Registry Progressive & Relational Linkage (STABLE)

- [x] Jaccard Duplication Rules (90% Threshold): Near-duplicate skills linked to canonical entry.
- [x] Progressive Loading: Implemented `skill_list`, `skill_get`, `skill_search`.
- [x] Win-rate tracking and auto-retirement of low-performing skills. (Completed alpha.182)

### C. Track C: Enterprise Licensing & Compliance (EXPERIMENTAL)

- [x] Ed25519-signed license token validation in Go sidecar.
- [x] Enterprise dashboard page with license info, RBAC roles, and audit log viewer. (Completed alpha.193)
- [x] Tool-call RBAC enforcement via pi extension (dangerous patterns blocked). (Completed alpha.194)
- [x] Structured audit logs for native tool execution. (Completed alpha.182)
- [x] RBAC permission schema for multi-user environments. (Completed alpha.182)

### D. Track D: Default Agent Harness Integration (BETA)

- [x] Integrate Tabby, Warp, Hyper, Hyperharness, Hermes Agent, and Pi-Mono as default harnesses.
- [x] Automate Bobbybookmarks ingestion (use Smithery.ai or Glama.ai as alternative). (Completed alpha.182)

### E. Phase 8: Predictive Intelligence (VISION)

- [ ] Predictive Conversational Tool Injection: Local model-based prediction of relevant tools.
- [x] L3 Cold Archive: Long-term compressed memory tier for infinite context. (Completed alpha.186)
- [x] L4 Limbo: Discarded/lost memory vault with resurrection. (Completed alpha.193)
- [x] Per-project .memdb portable memory files: git-tracked, auto-imported into global index. (Completed alpha.239)
- [x] Fleet-Wise Mesh dashboard page: peer discovery, capabilities, load, status. (Completed alpha.194)
- [ ] Fleet-Wide Intelligence: Cross-machine memory sharing via encrypted mesh.

### F. Phase 9: Native Runtime (VISION)

- [x] Wails Native Runtime: Build chain complete — tormentnexus-gui.exe (18MB). (Completed alpha.194)
- [ ] Deep Link Protocol: Expand `tormentnexus://` for browser-to-kernel attachment.

### G. pi Extension (STABLE)

- [x] 9 custom tools: memory, search, tools, sessions, skills, code, context, scratchpad, subagents. (Completed alpha.194)
- [x] 6 slash commands: /tn-store, /tn-search, /tn-status, /tn-plan, /tn-purge, /tn-summary. (Completed alpha.194)
- [x] 3 keyboard shortcuts: Ctrl+Shift+M/T/P. (Completed alpha.194)
- [x] RBAC enforcement on dangerous tool calls. (Completed alpha.194)
- [x] Per-project memory support (project parameter on tn_memory_store). (Completed alpha.239)
- [x] npm package: pi install npm:tormentnexus. (Completed alpha.239)
- [x] codewhale integration: .codewhale/skills/tormentnexus/SKILL.md. (Completed)

---
_Outstanding! Magnificent! Insanely Great! The collective grows._
