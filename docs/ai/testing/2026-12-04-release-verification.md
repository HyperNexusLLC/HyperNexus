# Release Verification Testing — v1.0.94 (2026-12-04)

Testing record for the 2026-12-04 reliability + A2A-contract session. Follows
the layered strategy in `go-foundation-assimilation.md`; every result names
the command that produced it so it can be re-run.

## Layer 1 — Contract tests

**A2A kernel contract (K1–K6)** — `go test ./...` (A2A packages), 19/19:

- Signed-envelope ingress: replay → 409, forged signature → 403, clock-skew
  → 400 (fail-closed before any side effect).
- deliveredVia policy gate: gated topics default-deny with visible 403 + audit.
- Hierarchical observation: cycle-safe ancestor walks; cross-tenant denied;
  coordinators non-principal.
- Pairing: mutual fingerprint confirmation; wrong echo = attempt burned;
  self-declared identities rejected.
- Delivery semantics: observed→executed forward-only, recipient-only
  advancement, stale approvals never execute late.
- Least-privilege manifests: `<all_urls>`-class refused; wake races fail
  closed.

**Cross-implementation conformance** — `node scripts/a2a-conformance.cjs`,
7/7 CLEAN (re-run green against the rebuilt v1.0.93 kernel binary):

- Envelopes signed by the AngelAgent reference implementation
  (`backend/src/messaging.js`) are accepted by the kernel — Ed25519
  acceptance proves the canonical strings byte-identical.
- Negatives: tampered body → 403, replay → 409, wrong key → 403.

## Layer 2 — Suite batteries (2026-12-04)

| Battery | Command | Result |
|---|---|---|
| Go full suite | `cd go && go test ./...` | **46/46 packages ok** |
| Frontend unit (vitest) | `node node_modules/vitest/vitest.mjs run` (in apps/web) | **162/162** |
| Dashboard smoke | `node scripts/dashboard-smoke.cjs` | **102/102 routes** |
| Release gate | `node scripts/check_release_gate.mjs` | **all checks passed** (budget ~5 min — it builds) |

## Layer 3 — Operational / resilience verification

| Scenario | Result |
|---|---|
| Clean shutdown (`POST /api/shutdown`) | kernel + dashboard both stop; supervisor restarts kernel (bind in 2s) and dashboard (1s) |
| Dashboard killed outright | one supervisor cycle restores it |
| Wedged dashboard (TCP accept, HTTP hang) | wedge-recovery frees :7779 before restart (the outage scenario — now recovered automatically) |
| Locked dist dir (CWD held) | `npm run build` routes around it (fresh dist dir → merge back); release gate passes through the lock |
| Standalone MODULE_NOT_FOUND (pnpm siblings) | graft in `copy-standalone-static.mjs` closes it (12 entries) |
| 5-minute soak (5 checkpoints × 3 services) | 200/200/200 throughout, zero supervisor incidents |

## Gaps and known limits (honest)

- **Tray icon visibility** untested interactively (session isolation) — the
  failure is now observable (loud log) instead of silent, but the icon itself
  needs a desktop session to confirm.
- **trace-arm POST surface**: trace-arm is GET-only (read-only collector);
  trace ingestion happens elsewhere (file-based collection). Feeder pipeline
  for live sessions = the remaining link to watch.
- **18 vitest phantom failures** were fixed (temp build dirs leaked into test
  discovery); any future test-runner sweep must exclude `.next-build-locked-*`
  (now in vitest.config excludes).
- **Supervisor children run elevated** and survive user-level kills by
  design; recovery is via the supervisor's own restart logic, not taskkill.
- Node-fetch (`undici`) against the dashboard timed out in some wedged
  states during the incident; with the wedge-recovery in place this has not
  recurred, but a dedicated undici-vs-standalone soak is the follow-up if it
  does.

## Re-run instructions

```bash
cd go && go test ./...
cd apps/web && node ../node_modules/vitest/vitest.mjs run
node scripts/dashboard-smoke.cjs
node scripts/a2a-conformance.cjs
node scripts/check_release_gate.mjs   # allow ~5 minutes
```
