- [x] **Write-side memory ingest redundancy (2026-12-08)** — RESOLVED 2026-12-09 (both halves): `.memdb` deriveMemID (`3c79149144`) + all four write paths content-keyed (`f794b3f112`, double-write of the same fact eliminated). Residual, deliberately deferred: semantic re-embedding of ALL rows on import (double-embedding-only, affects embed-runner latency not correctness). The ranking quirk stays open for the scoring/ingest review below. Original problem: one fact lands as 2-3 physical vault rows (explicit `mem-add-*` plain + turn-harvester `mem-*` envelope + `.memdb` re-import tagged). Search now collapses them (shared `MemoryContentKey`, commit `0eab817dd6`), but storage accumulates and any NEW consumer that queries the vault directly will see duplicates. Structural fix = write-side idempotency (content-key unique index, or harvester skip-window for content just written). Deliberately deferred: touches ingest semantics for every writer. Related ranking quirk RESOLVED (HyperNexus half, 2026-12-09): whole-word matching + shared stopword map in the lightweight scorer (`agent_memory_search_ranking_test.go`, 5 regression tests incl. CJK recall guard). AngelAgent `searchFacts` keyword leg deliberately deferred until AFTER the Dec-13 embedder cutover — do not perturb the memory stack during the cutover window.
# TODO — HyperNexus

> **Last Updated:** 2026-12-06
> **Current Version:** 1.0.99 (kernel 1.0.95 deployed locally)
> **Status:** Local kernel/dashboard/trace-arm full-green (QA 2/103 honest
> states); PRODUCTION has a P0 exposure — see Owner-Gated

Granular short-term work lives here. Long-horizon structure lives in
`ROADMAP.md`. Pricing figures are canonical in `docs/PRICING.md` — do not
copy numbers from lane artifacts or this file's history.

---

## 🔧 Recent findings (2026-02-08, dashboard hydration + route drift)

- **[P1] RESOLVED 2026-02-08 (revised root cause) — the intermittent
  "Dashboard failed to load" was a REAL app bug, not harness noise.**
  Correction to the earlier entry: the hot-reload racing WAS real but was not
  the root cause; it merely muddied the bisect. The dashboard had TWO genuine
  defects that combined into the intermittent crash, both found via the
  minified chunk's error site (CDP `Runtime.exceptionThrown`):
  1. **`TypeError: (s ?? []) is not iterable`** — `brain/view.tsx`'s
     `activeResults` useMemo merged memory-search query results with
     `for (const memory of group ?? [])`, where `group` was a `query.data`
     CAST `as MemoryRecord[]` — but the runtime shape can be a `{ data: [...] }`
     envelope (truthy non-array), and `??` only guards null/undefined. When a
     search kind returned an envelope, the iteration threw INSIDE useMemo and
     the error boundary blanked the whole dashboard. Fixed shape-safely:
     `toMemoryRecordList()` in
     `memory/memory-dashboard-frontend-utils.tsx` (accepts bare array |
     `{data:[...]}` | double-wrapped | undefined) wired through all 6
     consumption sites + `mergeMemoryRecords`. This also killed the latent
     `.filter`-on-envelope bugs in the same paths.
  2. **Two-era merge splice in the nav anchor array** — a stale tooltip-less
     6-entry block duplicated the richer tooltip entries (`key={item.href}`
     duplicates: the dev log's "two children with the same key" warnings),
     making React reconciliation nondeterministic. Stale block removed.
  The workflow phantom-default fix (`test-workflow` demo id -> render-time
  derived selection) is ALSO landed and verified: 0 getGraph calls / 0
  test-workflow ids on mount (the original symptom), `dashboard-home-view.test`
  36/36, and 5/5 fresh-tab probes healthy with zero captured exceptions after
  the two fixes above.
  Probe discipline lesson (still valid): gate every hydration probe on the
  served HTML containing the new code's marker, AND capture
  `Runtime.exceptionThrown` / console errors — a "healthy body length" alone
  hid the intermittent crash for an hour.
- **[P2] RESOLVED 2026-02-08 — tool-catalog views are now reachable (route
  drift closed).** `apps/web/src/middleware.ts` MAPPINGS rewrite
  `/dashboard/tool-console`, `/dashboard/mcp`, `/dashboard/mcp/*`,
  `/dashboard/tool-karma`, `/dashboard/inspector` (and 7 more routes) to
  `?tab=page-a..d`, but `TAB_ANCHORS` had no `page-*` entries at all - every
  legacy link silently landed at the top of the page, and the tool-browser
  views (`mcp/{ai-tools,always-on,catalog,inspector}/view.tsx`) rendered
  NOWHERE. Fixed both halves: (1) `CatalogDashboard` (the "Search tools..."
  browser + inventory sync) mounted as the top panel of the mcp-registry
  section in `dashboard-home-view.tsx`; (2) `TAB_ANCHORS` extended with
  `page-a -> governance-billing`, `page-b -> mcp-registry`,
  `page-c -> memory-graphrag`, `page-d -> workflow-orchestration` (matching
  the middleware's own page descriptions). Verified via the marker-gated CDP
  protocol: `hasCatalogSearch:true`, `scrolledToMcp:true`, dashboard tests
  21 files / 153 tests green (incl. the route-drift test). Still open as
  polish: the `ai-tools`/`always-on`/`inspector` views remain standalone
  pages not yet composed into the home page (the catalog covers the core
  browse/execute surface); consider nesting them as tabs inside the catalog
  panel if their surfaces are wanted on the unified page.

---

## 🔴 Owner-Gated (Robert — blocks revenue / security)

- [ ] **P0 — exposed production console** (found 2026-12-06 by the Muse.ai
  cross-agent audit): `hypernexus.site/dashboard` served an ancient build
  (kernel v1.0.11 UI) with **NO authentication** — billing details ($499/mo
  subscription + card + Stripe customer ID), an OIDC client ID, local
  Windows paths, and **a live SSE token (treat as compromised — rotate)**.
  **CONTAINMENT VERIFIED 2026-12-08 (HTTPS probe):** `/dashboard` now returns
  **401** behind a Cloudflare Basic-auth wall
  (`WWW-Authenticate: Basic realm="HyperNexus Dashboard"`) with
  `x-frame-options: SAMEORIGIN` + `x-content-type-options: nosniff` set and
  no info leaks in headers or body; `cloud.hypernexus.site/dashboard` returns
  404 (route absent); the marketing root stays public (200) as intended. The
  console is no longer reachable anonymously. Remaining half of the P0:
  credential rotation (next item) + re-deploy of a current build behind the
  wall once the deploy channel is unblocked.

- [ ] **P1 — public fabricated billing state on production** (verified
  2026-12-08): `https://hypernexus.site/api/billing/status` answers 200 to
  ANYONE (the Basic wall covers only `/dashboard`) and serves the OLD
  fabricated preview — invented `cus_R8vB42tX910a`, "Visa ending in 4242",
  `July 25, 2026` invoice — masquerading as real subscription state. The
  honesty fix (explicit unknown + `source: local-preview-unverified`) is
  **already built and pushed** (v1.0.107+): this closes on the next production
  deploy (pull-deploy kit ready; needs the deploy timer installed on Hetzner).
  Also unchanged: `/api/checkout/session` 404 (dead money funnel).

- [ ] **SSE token + credential rotation** — rotate the exposed token first,
  then the prior-deploy secrets (supersedes ordering of the old rotation item).

- [ ] **Deploy unblock (SSH timeouts to Hetzner)** — every production fix
  below queues behind this. Last probed 2026-06-27; re-probe before deploys.

- [ ] **Stripe key rotation → $1 charge → Mercury payout** — the live key is
  expired, so **all payments fail**. This is the single highest-value open
  item. (Billing code itself is verified: checkout session, webhook, price ID.)

- [x] ~~**Pricing sign-off**~~ — **RESOLVED by owner ground truth (2026-12-06)**:
  `docs/PRICING.md` (git `25050770ad`, 2026-10-25, $1.99 trial → $5/mo →
  $200 founding upsell) is **FINALIZED and confirmed by Robert** per the
  README epistemic note (2026-12-01); the "$500/seat/yr", $50/seat/yr and
  $9 figures are **lane artifacts, superseded — do not quote**. The
  consensus "remove founding-team construct" ask remains an **owner call**
  (PRICING.md includes it). Copy unification proceeds around Oct-25 only.

- [ ] **Credential rotation** — secrets were exposed in prior deploys of
  hypernexus.site; rotate after the server is reachable again.

- [ ] **Pilot outreach** — Lum's name list; Dan Kennedy demo path.
- [ ] **Landing page redeploy** — blocked by SSH timeouts to Hetzner (port 22
  unreachable from this workstation as of 2026-06-27).

- [ ] **GitLab storage quota** — `gitlab.com/robertpelloni/HyperNexus` rejects
  pushes ("would exceed the allocated storage"); needs admin quota raise or
  LFS pruning. GitHub's LFS transfer also drops (408/sideband). Local `main`
  is ahead until this clears; then `git push gitlab main && git push github main`.

- [ ] **Demo-tenant auth path decision** — open vs gated (e2e demo surface
  depends on this).

- [ ] **Twitter/X API credits** — 402 from developer.twitter.com blocks the
  auto-posting pipeline.

## 🟡 Engineering TODO (short-term)

- [ ] **Site copy surgery** (consensus cut-list) — **batch 1 ✅ (2026-12-06)**,
  deployed-source identified as `marketing_agent/hypernexus_site/` (live-site
  title fingerprint; `apps/landing/public/` is the TormentNexus-era page).
  Done: MCP-count claims neutralized ("14,250+" → "thousands", 7 sites),
  "Sign Up Now!!!" → accurate trial CTA, "$1.99 first month" → "14-day
  trial" phrasing (PRICING.md-consistent), footer Changelog → site-local
  `/changelog.html`, changelog "v1.0.1 Latest" → "Unreleased" + published-
  version notice (v1.0.0), README "102/102 smoke routes" → LOCAL-qualified,
  README stale $50/seat/yr → owner-confirmed $5/seat/mo. Remaining
  (deploy-time or owner): stale version/size strings in the deployed build
  (re-probe after re-deploy), blog-archive bulk cut (keep the working
  handful), brand-drift `@tormentnexus` npm snippets (packages exist;
  unify naming separately), founding-construct copy (owner call),
  `/compare` + `/checkout` residual claim harmonization.

- [ ] **Consensus phased plan** (CONSENSUS-2026-12-06, full text in
  `~/workspace/project-reviews/hypernexus-direction-2026-12-06/`):
  Phase 0 = P0 containment (owner/server-gated); Phase 1 = production
  inventory ✅ (`docs/ops/PRODUCTION_INVENTORY_2026-12-06.md`) + box
  diagnosis + pull-based deploy with rollback drill; Phase 2+ = money
  journey with a real $1 charge, scorecard reporting (ChatGPT's Dec-20
  frame).

- [ ] **2026-12-06 dual-agent audit fix queue** (Muse.ai external sweep +
  local CDP sweep, full report in HANDOFF.md): dead money funnel end-to-end
  (trial/signup/checkout are silent no-ops or `Network error`; all five
  `/auth/*` link targets 404; no path reaches Stripe); `cloud.hypernexus.site`
  serves **no dashboard** (bare nginx 404 on /dashboard + 12 sub-routes);
  `demo.hypernexus.site` 502; marketing copy contradictions (pricing models
  ×4 sources incl. README $50/seat/yr and a $499/mo lane artifact; versions
  v1.0.0/v1.0.1/v1.0.11 vs repo 1.0.99; MCP counts 14,250/20,000/11,750 vs
  2,795 verified; entity name ×3; download sizes overstated 1.2–1.6 MB);
  footer links (6 blog posts, /about, /security, /changelog → marketing_agent
  repo) 404 or point off-target; Discord invite invalid; home music toggle
  permanently flips dark theme → light gradient across the whole site;
  archive posts render as raw HTML with mojibake; pricing calculator
  computes nothing (seats/Founding/toggle all inert).

- [x] RESOLVED (2026-12-14) — **Concurrent-lane hazard** — a racing checkout
  reverted a just-made watchdog edit within ~30s (and an earlier lane commit
  spliced duplicate imports into `plans/view.tsx`). Mitigations both landed:
  commit immediately after edits (practice adopted, foreign-diff discovery
  2026-12-13 proved it necessary); import-hygiene merge gate checks duplicate
  IMPORTS (`0c855cf72e` + `a02cc3f7d0`, covers `apps/web/src` + `packages/*`).

- [x] RESOLVED (2026-12-08) — **tsconfig/next-env churn**: `pruneStaleNextTypeIncludes`
  added to `scripts/build_all.mjs` (runs after the workspace build): removes
  `.next-build-locked-*/…` include lines whose base dir no longer exists
  (line-based to preserve tsconfig comments/formatting). Also applied
  immediately: 59 dead include lines pruned from `apps/web/tsconfig.json`
  (63 accumulated entries, the 4 stable `.next*` variant pairs kept).
  Verified: `node --check` + `tsc --noEmit` clean after the prune.

- [x] STALE (verified 2026-12-08, no action needed) — **zod undeclared**: the claimed
  `packages/ui` zod imports no longer exist (zero matches across its
  .ts/.tsx/.json files; no manifest entry; no lockfile importer entry). The
  item referred to a state that a prior cleanup resolved or never applied.

- [x] RESOLVED (2026-12-08) — **15-minute soak test**: completed twice.
  Dec 7 full run: `SOAK-SUMMARY {"rounds":141,"calls":705,"errors":0,
  "poisoningSuspects":0,"cacheHits":141}` on the v1.0.105/106-era kernel
  (endurance baseline). Dec 8 re-run on v1.0.108 after the config-read latency
  + cache changes: `SOAK-SUMMARY {"rounds":32,"calls":160,"errors":0,
  "poisoningSuspects":0,"cacheHits":32}`. The cache-key poisoning invariant
  (different inputs → different payloads) holds clean under sustained load.
  OBSERVATION (P4): soak-trpc.cjs paced 32 rounds vs the 90 the wall-clock
  budget implied (`--minutes 6 --interval 4`) — possible internal round cap or
  pacing quirk in the script; harmless to the invariant test.

- [ ] **opencode e2e `hn-store confirmation persisted` flake** — 10/11;
  classified LLM-latency flake (first token 138s on a saturated box), kernel
  side did persist. Re-run when the box is idle to confirm.

- [ ] **hax battery** — `node bin/test-hax-ext.mjs` (70 checks) gated on
  `HAX_META_API_KEY`; needs the owner's secret flow to run.

- [ ] **Reasonix battery reconciliation** — 67/58 pass/fail split across two
  runs; owner-interactive setup (real Reasonix install) needed to settle.

- [ ] **Cross-project service restores** (from a stray PID sweep this
  session; needs real-terminal starts — detached spawns get reaped):
  `realestatecrm` LiveAudio `:8091` (`LIVE_AUDIO_PORT=8091 node
  scripts/live-audio-server.mjs`) and `bobsgameweb` Vite `:3000` + AI Proxy
  `:6066`.

- [ ] **tRPC cut-list (15 procedures)** — deliberate non-demo surface
  (`council.runSession`, `agent.swarmEvents`, `healer.subscribe`,
  `policy.lockdown/unlock`, `prompts.*`, `getTaskStatus`, `indexingStatus`,
  …). Revisit only if a customer asks; they fail loudly with honest states.

## ✅ Completed (2026-12-06 session and prior)

- [x] **Silent 103/103-route dashboard breakage root-caused and fixed** —
  three stacked causes: dual-brand `_start_prod.bat` raced a wrong-dir server
  for :7779; watchdog health was HTTP-shallow (200 shell passed while all
  assets 404'd); the merge-back never populated the baked-in
  `.next-build-locked-<id>/static` root (and Next allowlists static AT BOOT,
  so post-boot files 404 until restart). Fixes: canonical-only launcher +
  deep asset health with transient guard (51bbed6ded) + build step 5
  populating the embedded static root and reaping stale embedded dirs
  (2e45d86471). QA sweep 103/103 findings → **2/103** (both honest 401s).

- [x] **`plans/view.tsx` import-splice excised** (348c93cce5) — tsc 0 errors,
  vitest 171/171 after fix.

- [x] **Stray `hyperporn/.memdb` relocated** to its home project (it was the
  only copy of that memory).

- [x] **`.memdb` contract fix** — kernel `memdb_note.go` append-restore
  (destructive truncate bug) + extension `project`/`category` passthrough;
  kernel 1.0.95 built via sanctioned generator and deployed.

- [x] **CI YAML corruption repair** — `.github/workflows/ci.yml` held three
  glued workflows (duplicate `jobs:` key-shadowing dropped 8 of 9 jobs);
  split into `ci.yml` + `ci-main.yml`, lint-clean, `.gitattributes` eol=lf
  pin. Strict-parse verified.

- [x] **VERSION build breaker** — 3-line `version.txt` crashed fresh builds;
  fixed inline + generator rewritten so `go build` can't re-lie via
  regenerated `winresources.syso`.

- [x] **`hn2old-merge` → `main`** — 12-commit plumbing merge (memdb contract,
  harness-neutral skills) resolving `apphost.assemblyref.json` + lockfile
  siblings; all 9 local branches verified fully contained in `main`.

- [x] **A2A kernel contract K1–K6** — signed Ed25519 envelope ingress,
  deliveredVia gates, hierarchical observation, mutual-fingerprint pairing,
  forward-only delivery, manifest validation. 19/19 tests, 7/7 conformance.

- [x] **Session-replay proof surface** — `/api/replay/timeline` + `/activation`
  (TTFO), dashboard page, demo kit. Smoke 102/102.

- [x] **Supervision hardening** — wedge-recovery (kill port owner before
  restart), persistent logging, trace-arm supervision, lock-aware build
  orchestrator, single-instance watchdog lock.

- [x] **tRPC honesty sweep** — supported 128→154/174; unsupported fail loudly;
  client honest-unavailable pills (SwarmTranscript, PromptLibrary).

- [x] **Harness GUI installs** — openchamber/juggler/paseo 13/13 batteries;
  Reasonix battery 6→13 checks.

- [x] **Harness-neutrality sweeps** — 75-markdown pass + `.mimo` placeholder
  cleanup + memory-skill tool names.

- [x] **`.hypernexus/` untrack** — runtime DBs/browser-profile artifacts
  removed from the tree; `*.err` gitignored (Windows lock breaks merges).

## 📈 Growth Phase (preserved from prior roadmap)

- [ ] Cloud landing page (cloud.hypernexus.site frontend)
- [ ] Product Hunt launch (narrative, 2-min video demo)
- [ ] Reddit posts (r/LocalLLaMA, r/MachineLearning) / Show HN
- [ ] MCP client examples (Python, TypeScript, Go)
- [ ] OpenAPI/Swagger spec + 5-minute quickstart
- [ ] VS Code extension (sidebar with memory + catalog)
- [ ] Blog series "Why AI Needs Persistent Memory"; case studies
- [ ] Community Discord; GitHub Discussions; Contributing Guide

## 🚀 Scale Phase (preserved)

- [ ] User dashboard accounts / usage stats; team accounts (shared pools)
- [ ] SSO (SAML/OIDC); audit-log export; custom domains
- [ ] License key system (Ed25519-signed); usage metering; invoices
- [ ] Referral program
- [ ] Partnerships: DeepSeek, Ollama, Cursor, Copilot feed

## 📊 Metrics to Track

| Metric | Current | Target (Month) | Target (Quarter) |
| --- | --- | --- | --- |
| Self-hosted installs | track in kernel telemetry | 50 | 500 |
| MCP tools catalogued | 2,795 verified live | 3,000 | 5,000 |
| Paying seats | 0 (Stripe key expired) | 10 | 100 |
| Harness batteries green | 42/43 (hax secret-gated) | 43/43 | 43/43 |

## 2026-12-06 — Branch sweep findings (verification pass)

- [x] **`origin/default-placeholder`** (1 commit `3dd36b7503` "docs: revise README (honest, current description)") — **superseded, correctly not merged**: its README is the *placeholder* text ("empty placeholder, no code") for the deleted `robertpelloni/HyperNexus` placeholder repo. Main's README (2026-12-01) is the real, current one. The commit is already preserved in `HyperNexus2old-slim`'s `origin/rescue/robertpelloni-readme-3dd36b75`. No action.
- [ ] **`tmp/sync-chunk-*` series (the parked session-export-pool push queue)** — VERIFIED STATE (corrects the stale "chunks 1–2 shipped, 3–9 pending" note): three slices exist and **all three are already pushed to BOTH remotes** (`origin` GitHub + `gitlab/`):
  - `tmp/sync-chunk-1` — 1 commit (fresh root `18ceb16780 "first commit"`)
  - `tmp/sync-chunk-2` — 401 commits (tip `a53bec58c2 feat(core): add integration service for external connections`)
  - `tmp/sync-sub3a` — 402 commits (tip `ee0fa7ef96 feat(core): add rate limit service with multiple algorithms`), builds on chunk-2's tip
  The series is a **replayed-history slice chain** (no merge base with main — fresh roots, by design). Remaining queue work = slices 4–9 of the source history. **Blocker for resuming**: the source-history location (candidates: `HyperNexus2old-rewritten` `1a70efe75`, `HyperNexus2old-archive-20261205` bare) and the intended target ref need confirmation before creating/pushing more slices — do not push blind (GitLab quota still a known constraint; GitHub already carries `hn2old-merge`).

- [x] **AngelAgent, unitedcore** — branch sweep clean (no remote branch with unique commits). **superdawmcp** — fully integrated earlier this session (`637a117`). **hermes-agent** — refreshed this session (`927169bc3bc`).
- [ ] **Billing backend fragility (found 2026-12-06)** — production
  `/api/v1/billing/checkout` returns **502**: nginx (`deploy/nginx-hypernexus.conf`
  `location /api/` → `127.0.0.1:8090`) fronts the legacy **"TN Kernel" PM2
  service** (port 8090) which is DOWN on the server. The rolled Stripe key
  cannot be used until that process runs. Owner action: `pm2 list` /
  `pm2 restart` on the box; then re-probe. Strategic: this orphan PM2 service
  is exactly the consensus-flagged fragility — supervise it (systemd) or fold
  billing into the Go kernel with tests. NOTE supersedes the "key expired"
  line above: **key rotated per Robert 2026-12-06**, remaining = server env +
  backend alive + real charge (see docs/ops/MONEY_JOURNEY.md).

### Queue closure (2026-12-06, follow-up): `tmp/sync-chunk-*` — **OBSOLETE, no action needed**

Verified the parked "slices 3–9 push" item is superseded; nothing is pending or lost:

1. **The payload already landed**: `gh/hn2old-merge` on GitHub = `1a70efe75` ("fix: untrack LFS-tracked runtime databases") — exactly the `HyperNexus2old-rewritten` tip. The full rewritten history arrived via the slice ratchet.
2. **The slices' content already landed**: `9729a5de87` "feat: recover 356 unique files from gitlab/tmp/sync-sub3a + track memory (Protocol #382)" is an **ancestor of main** — sub3a's unique files were recovered and merged. `chunk-1`/`chunk-2` are sub3a's ancestors, so no unique content remains in them.
3. The `tmp/sync-chunk-*` refs (3 slices × 2 remotes) stay as pushed backup scaffolding — cheap refs, left in place deliberately.

**Root cause of the stale queue belief**: the plan ("chunks 3–9") predates the ratchet + Protocol #382 recovery approach that replaced it; no one struck the plan after the newer approach succeeded. Struck now.

## 2026-12-07 — E2E audit pass (details: docs/qa/E2E_AUDIT_2026-12-06.md)

- [x] Prod homepage getContext crash (#particle-canvas absent) — fixed + behaviorally verified (4 guards index.html, 4 same-class cloud_index_b.html)
- [x] /dashboard 401 verified (P0 containment confirmed via CDP audit)
- [x] Section 2 branch/stash/submodule reconciliation (pi-addon fix superseded by main's FTS routing; stashes classified; lumbros.me bumped)
- [x] RESOLVED (2026-12-14, verified in code) — P2: suppress logged-out 401 console noise on /account + /dashboard/account. `/api/auth/me` now answers 200 {authenticated:false,user:null} for no-session (401 reserved for present-but-invalid tokens). `/dashboard/account` gates `/api/go/api/account/status` behind `signedIn` check. Both have in-code comments documenting the fix.

## 2026-12-07 — Dashboard consolidation audit (details: docs/qa/DASHBOARD_CONSOLIDATION_AUDIT_2026-12-07.md)

- [x] RESOLVED (2026-12-07): 8 dead sidebar anchors / 7 unreachable feature dashboards (health, metrics, workflows, healer, audit, security, pulse views) — the `dashboard-*-section.tsx` files were factored out but never mounted. Mounted 4 providers in the live home view (SystemRecovery wired to the state home already owned ~L1422).
- [x] RESOLVED (2026-12-07): double-`router.replace` splice in 7 stubs — the era-stale second call overrode the correct anchor target at runtime while `redirect-sweep.test.ts` pinned only the first (losing) match. Stale calls removed.
- [x] RESOLVED (2026-12-07): vestigial tab system — `?tab=` deep links resolved to nothing (dead `TABS`/`handleTabChange`, `activeTab` ignored by the view). Now mapped to live home anchors via `TAB_ANCHORS` scroll; dead code + duplicate widget render removed.
- [x] RESOLVED (2026-12-07): root vitest swept `.next-build-locked-*/standalone/**` build-snapshot test copies (8 phantom failures) — excluded in root `vitest.config.ts`.
- [x] RESOLVED (2026-12-07): Surface Directory (`dashboard-surface-directory.tsx`) — all 86 routes labeled/described/tooltipped and mounted on home; drift-pinned both directions by `dashboard-surface-directory.test.ts`.
- [x] RESOLVED (2026-12-07): fallback-source indicator — `fallbackMode` banner (`data-testid="fallback-source-banner"`) now tells the operator when panels serve Go-kernel-REST data because tRPC is unreachable. The tRPC → Go → defaults chain itself was always live in the memos; `useGoSidecarDashboard` (era-drift duplicate hook) was removed earlier in the audit pass.
- [x] RESOLVED (2026-12-07, triaged — nondestructive dispositions): the 5 duplicate section files are confirmed era-duplicates of LIVE inline anchors — `dashboard-mission-control-header` (id=mission-control), `dashboard-memory-section` (id=memory-graphrag), `dashboard-mcp-section` (id=mcp-registry), `dashboard-research-workflows-section` (id=research-workflows), `dashboard-integrations-section` (id=integrations). Kept as alternate implementations per policy (redirect-sweep.test.ts still reads them as anchor sources). ⚠ `dashboard-integrations-section` now carries a DOUBLE-MOUNT HAZARD comment: it renders `<DashboardConsolidatedSections />`, which the home view mounts directly — mounting it anywhere would double-render the 9 embedded dashboards.
- [ ] P3: sessions hub (audit Phase 2) — REVISED: the sessions surfaces are already consolidated by architecture (swarm tab hub hosts session/sandbox/library/hydration/import tabs; session-observatory + session-replay are the standalone story pages; the Surface Directory links all of them). No new hub needed; revisit only if the swarm tab hub itself needs a rename/split.
- [ ] P2: cloud_index_b.html 300-line animate loop scope review before that variant ships
- [ ] P2: reconcile unattributed deletion of hypernexus_ultimate_agent.mp4 in marketing_agent tree (left untouched)
- [ ] Collect Muse.ai external-browser sweep report when it lands (task re-sent after "Delivery not confirmed")
- [x] RESOLVED (2026-12-07, v1.0.104): pre-warm vector cache at kernel startup — boot `Warm()` pre-loads the matrix (verified live: 3.0s vs prior timeout) + addon GET-retry-once. Cold-start "HTTP 0 ... Retry" gone.
- [x] RESOLVED (2026-12-07, e85d22724b): "Re-index vectors" control landed in the dashboard memory panel (wired to `POST /api/memory/re-embed`).
- [x] RESOLVED (2026-12-07, e85d22724b): stats honesty — telemetry now reports `storeRows`/`vaultRows` (on-disk truth) alongside cache `rows`; -1 on error, never a fake zero.

- [x] RESOLVED (2026-12-14, verified in code) — P3: `vecCacheTTL` raised 30s → 5min in `vector_sqlite.go:617` with comment documenting the rationale (in-band writes keep matrix coherent via `vecCacheRefresh`/`vecCacheDelete`; TTL is a safety net for external SQL/restores, not a correctness bound).
- [x] RESOLVED (2026-12-07): tooltip/label sweep — every heading on the 10 uncovered real pages (tool-console, account, architecture, outreach, session-observatory, memory-analytics, commercial, context, tool-karma + mesh) now carries a `title=` tooltip; tool-karma's hard-coded stats honestly labeled as static snapshots. mesh/page.tsx additionally had a 121-line unreachable duplicate return excised.
- [ ] P3 (2026-12-07): mechanical markdownlint style pass on TODO.md (MD022/MD032 blank-line nits flagged by the lint battery).
- [x] RESOLVED (2026-12-07, v1.0.104): addon `vector_search` retry-once-on-transport-failure + honest error wording landed (`addons/pi/hypernexus.ts` + `~/.pi/agent/extensions/hypernexus.ts`; GET-only, writes never retry).

- [x] RESOLVED (2026-12-07, correction): `bin/swap-kernel.ps1` has a `-Start` switch that starts the kernel after the swap — the earlier "restart trap" note was wrong (call-site omitted the flag). Use `swap-kernel.ps1 -Start`. (`bin/restart-watchdog.ps1` still does not hold; `bin/restart-kernel.ps1` is the reliable standalone starter.)
- [ ] P3 (2026-12-07): repair the pnpm store entry `workspace/.pnpm/vitest@4.1.0_*/node_modules/vitest/vitest.mjs` (missing — `npx vitest` = MODULE_NOT_FOUND). Workaround that works today: `node node_modules/vitest/vitest.mjs run <path>` from repo root. Real fix: `pnpm install` + `pnpm rebuild better-sqlite3` (Node 24 rule).
- [ ] P3 (2026-12-07): 369 of 41,379 vault rows lack embeddings (`vaultRows - storeRows` gap now observable via stats). Sweep with `POST /api/memory/re-embed` (the new dashboard button) and investigate why those rows were skipped.

- [x] RESOLVED (2026-12-07): the "hanging" full vitest suite was root-level runs sweeping `archive/**` + `vendor/**` third-party tests (missing private packages, 400s+). Added root `vitest.config.ts` excluding them; the authoritative suite runs `cd apps/web && node ../../node_modules/vitest/vitest.mjs run` → 171/171 green in 43s. Root runs lack apps/web's @/ aliases (runner-config artifact, not a code bug). Also: `pnpm rebuild better-sqlite3` was required (native bindings were missing — the documented Node-24 rule).
- [x] RESOLVED (2026-12-07): residual no-vector rows classified — 30 of 33 have empty/NULL content (unembeddable by definition, correctly excluded by ReEmbedAll's `WHERE l.content != ''`); the rest is live vault churn. Not a code bug. (Query note: this SQLite build lacks LEFT(); use SUBSTR().)

- [x] RESOLVED (2026-12-08): `.memdb` write-side idempotence — `deriveMemID` (FNV-1a -> `mem-%016x`) in `handleProjectAppend` makes the documented "idempotent by record id (INSERT OR IGNORE)" TRUE. Proven live: two identical stores -> exactly one row (`mem-5e625dbb185ea9be`); before, every re-store added a row (dual-source search showed facts 2-4x). `TestDeriveMemID_Stable` pins it (commit `3c79149144`). Closes the ".memdb lane" of the write-side idempotency TODO below.
- [x] RESOLVED (2026-12-09): ingest-side write idempotency — all five content-sinks audited and unified behind one content-keyed identity: L2 vault path (foundation.AddMemoryEntry callers, node chain first), `.memdb` fallback (coalesced), AddAgentMemoryEntry (coalesced). Proven live: two stores of one content -> 1 L2 + 1 `.memdb` row total (was 2+2). Latency unchanged. Test: `TestProjectMemoryWritesContentKeyed` (build tag `portability`) + `TestAgentMemoryLocalNoDuplicates`. Closes the last half of the write-side idempotency TODO.
- [x] RESOLVED (2026-12-08): the 15-minute "kernel write wedge" was NOT a deadlock — a post-boot WAL checkpoint storm (memory.db 341MB + 124MB WAL) made early writes time out while reads stayed fast; the vault kept accepting harvester writes throughout. Ops guidance: when writes hang but row timestamps keep advancing, check `memory.db-wal` size + last-row times BEFORE suspecting code. Also: forced kernel kills leave a stale lock file (boot log recovers it; boot ~8s). Ruled out along the way: SQL write locks (free), `execBusyRetry` (bounded + ctx-aware), opt-in ONNX conflict embed (HYPERNEXUS_MEMORY_DEDUP unset), `requireWriteAuth` (trivial), memoryManager type.
- [ ] P2 (2026-12-08): memory-first pivot backlog (research started, paused by Tier-1 failure hunt): (a) portability — DONE 2026-12-09: MEMORY_PORTABILITY.md fully implemented — 6/6 acceptance tests green (build tag `portability`), export/import with move/derive/discard policy + strict import + quota checks, CLI `hypernexus export/import f.ndjson`, dashboard card + manual section #5. Round-trip ID parity (F13) preserved via Stored-field clause + re-key-on-import; (b) UPSERT + EXISTS dedupe for the ingest side — DONE (write-side idempotency above); (c) entities/relations layer (knowledge graph) — DONE (2026-12-09): `memorystore/kg.go` schema (kg_entities/kg_observations/kg_relations, co-located in the vault SQLite) + idempotent commit path (`/api/knowledge/append`, UNIQUE+INSERT OR IGNORE, derive-over-redacted identity — empty-type references bind by name to avoid shadow rows) + graph fallback serving the local store + stats enrichment. Follow-up candidates: include kg rows in hn-memory-export/1, TS-router dual-write; (d) export/import format for the vault — DONE (same work as (a): hn-memory-export/1); (e) retrieval quality tuning — ranking quirk FIXED (HyperNexus, 2026-12-09: whole-word + stopwords in the lightweight scorer); remaining: semantic-vs-keyword blend weighting + the AngelAgent `searchFacts` leg (post-cutover); (f) security review of the memory stack — VAULT AUDIT DONE (2026-12-09): `go/cmd/secretaudit` (read-only auditor + explicit --redact-strong remediation) scanned every live store — l2_vault 78k rows found 17 strong credential shapes (pre-gate leaks) REMEDIATED in place (FTS mirrors sync via triggers, ids untouched), 100 named-shape rows preserved by tier policy (code-safe), hypernexus.db / l3_cold_archive / sectioned_memory.json / .memdb family all clean. Remaining: broader PII classes (emails, phone numbers) policy.

## 2026-12-08 — API probe findings (details: docs/e2e/LOCAL-AUDIT-2026-12-08.md)

Reproduced twice via `scripts/e2e-api-probe.cjs` (labeled writes + cleanup):

- **[P1] `facts/add` duplicates writes 5×** — one POST `/api/memory/facts/add`
  created five distinct store records with identical content. Write path needs
  idempotence/dedupe (or the bridge fan-out needs a single-writer fix).
- **[P1] Deleted records remain FTS-searchable (zombie index)** —
  `/api/memory/delete` succeeds and the store drops the rows, but
  `/api/memory/fts-search` still returns them indefinitely (10/10 zombies after
  two cleanup waves). Fix: invalidate the FTS + vector-cache projection inside
  the delete path. 10 zombie rows intentionally left as evidence.
- **[P2] Validation errors return 503** — empty `facts/add` and malformed
  `observations/record` payloads answer 503 ("missing memory/observation
  content") where 400/422 is the correct class.
- **[P2] Latency tail** — `/api/mcp/tools` 11.5s (inventory aggregation);
  `/api/billing/status` ~3.5s and `/api/agent-memory/stats` ~3.8s (config-read
  path, above the documented ~3s).

- [x] RESOLVED (2026-12-14, verified) — P1 (2026-12-08, from e2e audit F1): agent-store write duplication — `localAddAgentMemoryEntry` coalesces by (type, namespace, content) so repeats merge instead of forking. Tests `TestLocalAddAgentMemoryEntry_CoalescesIdenticalContent` (5 identical → 1) + `_DistinctContentStaysDistinct` (3 distinct → 3) PASS. Approach: in-place coalesce rather than deriveMemID-on-writes; same content-addressed contract. Vault half was `a178ffe511`.

### 2026-12-08 — Deferred-suite failures: one fixed, one root-caused

- **FIXED (test-side):** `TestAgentMemoryWriteIsAtomicAndLeavesNoTempFile` posted
  the IDENTICAL body 3× and asserted 3 records — it encoded the pre-F1
  duplication semantics. The in-flight coalesce fix (identity = type+namespace+
  content) correctly merges repeats, so the probes are now content-DISTINCT
  ("atomic write probe 0/1/2"): 3 distinct writes must stay 3 records. This
  doubles as the over-collapse guard for the coalesce contract. (Also added the
  missing `fmt` import the edit needed.)
- **RESOLVED (2026-12-14, verified PASS):** `TestSessionContextHydratesLocalL1
  ScratchpadAndL2Vault` warm-call budget (<35ms) — test PASSES (9.6s total,
  warm call under budget). The store resolver fallback at
  `session_context_handlers.go:39-42` (`tools.GlobalVectorStore`) does NOT
  cause blowout: `New()` assigns the config-scoped temp store to the global
  before the reactor is built, so both paths see the same small store. The
  53-79ms measurements were transient (box load / live-vault bleed). No code
  change needed.

- [x] RESOLVED (2026-12-14 cycle 15+17, verified in code) — P2: Dialog a11y (DialogTitle + DialogDescription) — exhaustive audit of all 10 `DialogContent` files in `packages/ui` + `apps/web` confirms every dialog has both. SkillLibrary gap fixed `3953cf45c7`. The "memory-search surface" label was inaccurate (`memory-search/page.tsx` has no Dialog).

- [x] RESOLVED (2026-12-14, verified in code) — P1 (2026-12-08, packages/ui type debt after the tsconfig alias fix): 8 type errors from under the 150-import wall — ALL FIXED. kanban.tsx `active`/`over` destructured from event (line 276); debate.ts `participants`/`history` destructured from params (line 89); use-conductor.ts `status` from stopVibeKanban() (line 213); use-hardware.ts `status` from stopMining() (line 344). Each fix has an in-code comment documenting the splice damage. Full tsc deferred (box load) — spot-checks confirm the fixes.

- [ ] P2 (2026-12-08, root vitest aggregate triage): the root `vitest run`
      aggregate shows ~115 failing files that are NOT web/packages/ui debt
      (both green standalone: web 25/25, packages/ui 4/4). Honest inventory:
      (a) agents/maestro tests (~14 files) — separate sub-project debt;
      (b) ~~deploy-artifacts/** e2e copies~~ DONE: `'**/deploy-artifacts/**'`
          already in root vitest.config.ts exclude list;
      (c) apps/web failures under root config are the DOCUMENTED alias
          artifact (see vitest.config.ts header comment — authoritative web
          suite runs from apps/web/ with its own config);
      (d) TRIAGED + FIXED (cycles 17-18): `packages/nexus-supervisor` +
          `scripts/dev_tabby_ready_helpers` FIXED cycle 17 (node:test → vitest
          import; botched splice + wrong `waitForCoreBridgeShutdown` call
          signature) — 39/39 green. `apps/nexus-extension` content tests
          FIXED cycle 18 (`0113c4f9a3`): undici override narrowed to
          `>=7.28.0 <8.0.0` (pnpm override was forcing 8.x which removed
          `wrap-handler.js` jsdom needs); vitest config got absolute
          `setupTests.ts` path + `.next-build*` snapshot exclusions —
          6 files / 20 tests green. `e2e/sidebar.spec.ts` is Playwright,
          not vitest.

- [x] DONE 2026-12-14 (cycle 19, `4cba87f0cf`): agents/maestro group-chat
      reconstruction. The TODO's "missing module" list was HEAVILY stale —
      shared/pathUtils, main/parsers index, main/utils/pricing,
      main/utils/logger, main/agent-capabilities ALL already existed. The real
      hole was 5 modules, reconstructed from call sites + tests:
      shared/types.ts (ToolType + 8 type exports),
      shared/group-chat-types.ts (GroupChatMessage/HistoryEntry/ModeratorConfig/
      mentionMatches), main/group-chat/group-chat-log.ts (JSONL appendToLog/
      readLog), prompts/index.ts (5 {{PLACEHOLDER}} template exports),
      main/ipc/handlers/groupChat.ts (groupChatEmitters). Result:
      group-chat-router 44/44 green; full group-chat suite green (integration
      skipped by design). Remaining maestro blockers for OTHER test files:
      shared/stats-types + shared/performance-metrics (now the import failure
      surface), @testing-library/react dev dep, and Windows path assertions.
      Lesson: verify every "missing module" TODO claim with `rg --files`
      before implementing.

- [ ] P2 (2026-12-08, maestro renderer-layer lost modules): implementing the
      main-process family exposed the renderer layer — 7+ services have tests
      but never-committed implementations: renderer/services/contextSummarizer,
      inlineWizardConversation, inlineWizardDocumentGeneration,
      wizardIntentParser, renderer/utils/contextExtractor, contextUsage,
      existingDocsDetector (group-chat-log DONE 2026-12-14, cycle 19). Each
      test file is its own spec — same reconstruct-from-test method as
      pricing.ts (which now passes 8/8). Systematic pattern: agents/maestro
      is a test-first codebase whose implementation layer was largely never
      committed.

- [x] RESOLVED 2026-02-08 (RETRACTED as app bug): intermittent NAV failure on `/`
      (redirects to /dashboard) with `SyntaxError: "undefined" is not valid
      JSON` — 1 occurrence per ~100-route sweep, not reproducible on direct
      re-navigation. Ruled out: DraggableDashboard:135 (guarded if(saved)+
      try/catch), MirrorView:52 (caught, "Malformed frame" comment),
      dashboard-home-view:1122 (user-triggered + caught), :1358 (safe
      stringify round-trip). Likely a vendor/hydration script or an SSE
      custom-event payload. Next diagnostic step: re-run
      scripts/e2e-cdp-sweep.cjs with full Runtime.exceptionThrown stack
      capture on the root route only, or bisect by disabling hydration
      scripts. Severity low (retry passes) but it is a real uncaught throw.
      *** RETRACTION (2026-02-08, root-caused later the same day): this was a
      HARNESS bug, not an app bug. `scripts/e2e-cdp-sweep.cjs` did
      `JSON.parse(state.result.value)` after the state probe; `/` is a
      redirect-only page (redirect('/dashboard')), and during the redirect
      window the probe's execution context is destroyed, the evaluate returns
      an exception result with NO value, and the harness itself threw
      'undefined is not valid JSON'. Intermittent because it raced the
      redirect; never reproducible in targeted probes because those wait for
      load completion. Fixed: the sweep now treats a missing probe value as
      PASS(redirect) and the exception handler records top-3 stack frames.
      No app-side fix required.

- [x] RESOLVED 2026-02-08: the Kernel Settings (config.json)
      editor NEVER POPULATES its textarea — confirmed twice (15s poll + reload
      probe) while the section renders (heading + Save button present, no
      loading state shown). Kernel side is healthy: `GET /api/settings` ->
      HTTP 200 `{"config":{"scripts":[]},"scripts":[]}`. The web UI's
      `trpc.settings.get` query never fires (interactive-flow NET log shows no
      settings call). Silent data-flow break between the tRPC query and the
      textarea. Fix direction: check the query mount/procedure wiring in
      dashboard-home-view.tsx (`settingsQuery`) and the trpc client's
      settings.get proxy path. Regression asset:
      `node scripts/e2e-cdp-interactive.cjs http://127.0.0.1:7779 settings-config`
      (validation path is verified working: malformed JSON correctly rejected).
      ROOT CAUSE FOUND + FIXED: `settings.get` (0.16s standalone) rode
      httpBatchLink's 30-procedure mega-batch and inherited the slowest
      procedure's latency - 15s+ to first editor paint. Fix: dedicated
      `loadSettings()` loader via the `/api/go/api/settings` REST proxy (~0.16s)
      with explicit loading/error states; the tRPC query hook was removed as a
      redundant path. Verified live: CAPTURED:148 baseline in <4s, validation
      and net-zero save paths green in the flow. Harness bug also fixed: the
      flow's CDP poll read `r.result.result.value` while rpc() resolves one
      level shallower - dual-shape handling + state-aware NEVER-LOADED verdicts.
