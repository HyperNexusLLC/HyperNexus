# Project State Audit

> Honest snapshot of the verified project state. Every claim below carries the
> verification it came from. Updated 2026-12-04 after the v1.0.93 runtime
> alignment. Where a claim is stale, fix it here — this file is the "what is
> actually true right now" record (the 2026-12-01 docs sweep found it empty;
> that gap is why stale claims elsewhere went unchallenged).

## Runtime (verified 2026-12-04 19:30–19:55 local)

| Component | State | Verifier |
|---|---|---|
| Go kernel `:7778` | **v1.0.93**, healthy, supervisor-managed | `GET /health` → `"version":"1.0.93"` |
| Dashboard `:7779` | **v1.0.93**, 102/102 smoke routes | `node scripts/dashboard-smoke.cjs` → 102/102 |
| Supervisor | `HyperNexus-KernelWatchdog` scheduled task (elevated, 30s cycle), wedge-recovery + logging | `.hypernexus/logs/kernel-watchdog.log` shows clean exit → restart → bind in 2s |
| trace-arm `:7781` | up (feeder: `POST /api/traces`) | port probe 404-on-GET = listening |

## Test batteries (verified 2026-12-04)

| Battery | Result | Verifier |
|---|---|---|
| Go suite | **46/46 packages ok** | `go test ./...` |
| vitest (apps/web) | **162/162** | `vitest run` (temp-dir test pollution fixed same day) |
| Dashboard smoke | **102/102 routes** | `scripts/dashboard-smoke.cjs` |
| Release gate | **all checks passed** | `node scripts/check_release_gate.mjs` (needs ~5 min budget — its build step) |
| A2A contract | **19/19 tests** + **conformance 7/7** vs AngelAgent reference implementation | `go test` A2A packages; `node scripts/a2a-conformance.cjs` re-run green on the v1.0.93 binary |

## A2A consensus track (docs/ai/planning/A2A_EXTENSION_CONSENSUS_2026-12.md)

K1–K6 kernel contract **COMPLETE** (signed-envelope ingress, deliveredVia
policy gate, hierarchical observation, mutual-fingerprint pairing, delivery
semantics, least-privilege manifests + wake-race telemetry). The interop
ship-gate ("one actual signed message between implementations") is satisfied
on the new surface. Remaining on this track: the extension-side work
(AngelAgent lane) and Muse's conformance condition (a second minimal runtime
passing the suite).

## Reliability posture (lessons of 2026-12-04, all fixed)

- The hours-long dashboard outage root cause (elevated wedged process → CWD
  lock → EBUSY builds → silent restart failures) is closed on every layer:
  lock-aware build pipeline (`apps/web/scripts/build-dashboard.mjs`),
  pnpm-sibling graft (the MODULE_NOT_FOUND deploy breaker), supervisor
  wedge-recovery + persistent logging, `_start_prod.bat` error visibility.
- Supervisor children run elevated and survive user-level kills — that is
  expected behavior now (documented), not a mystery.

## Open items

| Item | Gate | Notes |
|---|---|---|
| Stripe key fix → $1 test → Mercury payout | **owner (Robert)** | the one hard blocker to collecting money (docs/PRICING.md) |
| Pricing sign-off in Robert's voice | **owner** | PRICING.md guardrail #1 |
| Demo-tenant auth path (open vs gated) | **owner** | A2A consensus thread |
| Credential rotation (Hetzner `.env`) | **owner** | docs/API_KEY_ROTATION_CHECKLIST.md — do before any public launch |
| Landing redeploy | server SSH (blocked from this box) | source fixes ready |
| Live-proof benchmark | **owner-gated** | do not run until Ollama restored + Robert directs |
| 10 local commits → gitlab/main | awaiting user go-ahead phrase | safe on disk |

## Rule

Where older docs disagree with this file, believe **this file** — and fix the
older doc. Where this file disagrees with the code, believe the code — and
fix this file.
