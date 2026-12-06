# TODO — HyperNexus

> **Last Updated:** 2026-12-06
> **Current Version:** 1.0.99 (kernel 1.0.95 deployed locally)
> **Status:** Local kernel/dashboard/trace-arm full-green (QA 2/103 honest
> states); PRODUCTION has a P0 exposure — see Owner-Gated

Granular short-term work lives here. Long-horizon structure lives in
`ROADMAP.md`. Pricing figures are canonical in `docs/PRICING.md` — do not
copy numbers from lane artifacts or this file's history.

---

## 🔴 Owner-Gated (Robert — blocks revenue / security)

- [ ] **P0 — exposed production console** (found 2026-12-06 by the Muse.ai
  cross-agent audit): `hypernexus.site/dashboard` serves an ancient build
  (kernel v1.0.11 UI) with **NO authentication** — billing details ($499/mo
  subscription + card + Stripe customer ID), an OIDC client ID, local
  Windows paths, and **a live SSE token (treat as compromised — rotate)**.
  Mitigation needs the server (SSH block below) or a host-level auth rule.
- [ ] **SSE token + credential rotation** — rotate the exposed token first,
  then the prior-deploy secrets (supersedes ordering of the old rotation item).
- [ ] **Deploy unblock (SSH timeouts to Hetzner)** — every production fix
  below queues behind this. Last probed 2026-06-27; re-probe before deploys.
- [ ] **Stripe key rotation → $1 charge → Mercury payout** — the live key is
  expired, so **all payments fail**. This is the single highest-value open
  item. (Billing code itself is verified: checkout session, webhook, price ID.)
- [ ] **Pricing sign-off — NOW A TWO-RECORD CONFLICT** (see
  `docs/ops/PRODUCTION_INVENTORY_2026-12-06.md`): `docs/PRICING.md`
  (2026-10-25, marked FINALIZED) = $1.99 trial → $5/mo → $200 founding
  upsell; an alleged "Nov 16 ruling" (cited by Muse, absent from the
  searchable record) = $1 trial → $50/seat/mo or $500/seat/yr, founding
  dropped. Robert picks the base text; copy unification is blocked on it.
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

- [ ] **Site copy surgery** (consensus cut-list, source at
  `workspace/marketing_agent/apps/landing/public/` + `site_copy/` variants):
  neutralize dead CTAs (trial/sign-up/Google/forgot are silent no-ops —
  "a silent no-op is worse than no button"), remove the false claims
  (MCP counts ×3 sources, "102/102 smoke routes", version chaos → one
  version string = repo VERSION), fix footer links (Changelog → wrong
  repo; /about /security targets), trim blog links to the working handful,
  fix download-size overstatements. Pricing numbers NOT touched (blocked
  on the sign-off conflict above). Founding-construct removal also waits
  on that ruling.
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
- [ ] **Concurrent-lane hazard** — a racing checkout reverted a just-made
  watchdog edit within ~30s (and an earlier lane commit spliced duplicate
  imports into `plans/view.tsx`). Mitigation: commit immediately after
  edits; merge gates must check duplicate IMPORTS, not just declarations.
- [ ] **tsconfig/next-env churn** — Next appends `.next-build-locked-<ts>`
  type-include entries per build; prune stale entries post-build (next to
  the new step-5 in `build-dashboard.mjs`).
- [ ] **zod undeclared** — `packages/ui` imports zod in 2 files without it
  in its manifest (resolves via hoisting today; declare it properly).
- [ ] **15-minute soak test** — kernel :7778 + dashboard :7779 + trace-arm
  :7781 + supervisor log growth; designed during supervision hardening,
  never run to completion.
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
