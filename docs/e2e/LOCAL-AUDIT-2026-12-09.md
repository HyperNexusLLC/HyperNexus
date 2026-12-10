# E2E Local Sweep — 2026-12-09 (post v1.0.116)

**Sweep:** `scripts/e2e-cdp-sweep.cjs` — 103 routes, GET-only, CDP `:9222`
(cold `edge-cdp-profile` instance).
**Result:** `89 PASS / 14 WARN / 0 FAIL`

Baseline comparison: the 2026-12-08 run was `100 PASS / 3 WARN / 0 FAIL`.
The WARN delta (14 vs 3) was fully triaged — **zero real defects**:

| WARN routes | Cause | Verdict |
|---|---|---|
| `/cloud`, `/dashboard`, `/dashboard/logs-metrics` (×2), `/dashboard/plans` | `net::ERR_ABORTED (Fetch)` — tRPC fetches aborted when navigation tears down the request | Known benign class (the 2026-12-08 baseline's 3 WARNs were exactly this) |
| `/dashboard/evolution` | `net::ERR_NO_BUFFER_SPACE` — Windows transient network-buffer exhaustion during the cold-compile fetch storm | Environmental noise; clears on warm re-run |
| `/dashboard/skills` | transient `502 Bad Gateway` on `/api/go/api/skills/summary` during the cold sweep | **Re-probed healthy: HTTP 200**, and the endpoint degrades gracefully (`bridge.fallback: go-local-skills`, "upstream unavailable; using local skill folder summaries"). No action needed |
| `/docs/tools`, `/forgot-password`, `/guide`, `/login`, `/pricing`, `/reset-password`, `/signup` | sweep title-column captured `127.0.0.1` | Title-capture noise: all serve **HTTP 200, ~23–25 KB**, and direct fetch shows `<title>HyperNexus</title>`. Cosmetic sweep artifact only |

**Conclusion:** 0 regressions vs baseline. The route set grew slightly
(103 vs 100) with the tool-surface composition; all new routes pass.

## Operational notes

- The sweep needs a generous timeout on a cold browser profile
  (280 s timed out at `exit=124`; 540 s completed). Warm runs finish
  much faster.
- Supervisor `bin/hn-supervisor.ps1` (scheduled task `HyperNexus-Supervisor`,
  2-min tick) was live throughout; both ports stayed up with zero
  revivals needed — the loop's `logs/supervisor.log` heartbeat is the
  health receipt.
