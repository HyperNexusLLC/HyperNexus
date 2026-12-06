# TODO — HyperNexus

> **Last Updated:** 2026-06-27
> **Current Version:** 1.0.96 (kernel 1.0.95 deployed locally)
> **Status:** Kernel/dashboard/trace-arm full-green; tail is owner-gated commercial work

Granular short-term work lives here. Long-horizon structure lives in
`ROADMAP.md`. Pricing figures are canonical in `docs/PRICING.md` — do not
copy numbers from lane artifacts or this file's history.

---

## 🔴 Owner-Gated (Robert — blocks revenue / security)

- [ ] **Stripe key rotation → $1 charge → Mercury payout** — the live key is
  expired, so **all payments fail**. This is the single highest-value open
  item. (Billing code itself is verified: checkout session, webhook, price ID.)
- [ ] **Pricing sign-off** — canonical proposal in `docs/PRICING.md`
  ($1.99 trial → $5/seat/month → $200 founding fee). Reconcile with
  `ROADMAP.md` ($50/seat/year) at sign-off time.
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

## ✅ Completed (2026-06-27 session and prior)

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
