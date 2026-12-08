# E2E Local Audit — 2026-12-08 (Phase 1–2, local primary half)

Target: local dev dashboard `http://127.0.0.1:7779` via Microsoft Edge CDP `:9222`.
Tool: `scripts/e2e-cdp-sweep.cjs` (self-owned audit tab, all four telemetry
domains attached before navigation: Runtime/Log/Network/Page, GET-only —
no mutations, no user tabs touched).

## Coverage matrix summary

**103 routes swept — 100 PASS / 3 WARN / 0 FAIL**

All app-router routes derived from `apps/web/src/app/**/page.tsx` (marketing,
auth, docs, and every registered dashboard view). Each route: navigation →
hydration settle (1.8s) → full-height scroll sweep (lazy sections) →
skeleton/blank detection → per-route console/page/network buckets.

## WARN findings (3 routes, one shared benign cause)

| Route | Telemetry | Assessment |
|---|---|---|
| `/dashboard/billing` | 10× `net::ERR_ABORTED (Fetch)` | teardown aborts |
| `/dashboard/cold-archive` | 12× `net::ERR_ABORTED (Fetch)` | teardown aborts |
| `/dashboard/mcp` | 5× `net::ERR_ABORTED (Fetch)` | teardown aborts |

`ERR_ABORTED (Fetch)` on these routes is the known benign class: in-flight
tRPC/React-Query polls aborted when the sweep navigates away mid-request.
Zero 4xx/5xx, zero console errors, zero uncaught exceptions on all 103 routes.
Not product defects — an artifact of rapid audit navigation.

## Notable positives

- `/dashboard/session-observatory` renders its full branded document title
  ("Session Observatory — HyperNexus | HyperNexus") — the only route with a
  distinct title; the rest share the shell title (informational UX note).
- No hydration mismatches, blank screens, or stuck skeletons anywhere.
- The marketing landing (`/`) loads clean within the 45s cold-compile budget.

## Cross-agent half (Muse.ai) — BLOCKED

The Muse.ai tab (`muse.ai/?aymh_complete=1`) is **logged out**: landing/login
screen ("Log in or create an account"), no sidebar, no conversation threads.
`scripts/cdp-muse-dispatch.cjs` cannot select the "HyperNexus" thread, so its
audit prompt cannot be dispatched without risking it landing in an unrelated
surface. Needs: user logs into Muse.ai and opens the HyperNexus thread; then
the parallel internal-browser audit runs and its report lands here.

## Next phases (queued)

- Phase 3: interactive tool/form testing with safe `[QA-AUDIT-TEST]` payloads
  and cleanup (billing guard: no real charges).
- Production-surface sweep (`hypernexus.site`) — read-only route + console
  pass once confirmed as the intended target.
- Re-dispatch Muse.ai immediately after login (the dispatch script is ready).
