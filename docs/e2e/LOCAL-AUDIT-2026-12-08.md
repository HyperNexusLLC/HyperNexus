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

---

# Phase 3 — API probe (cloud interface & functions) — 2026-12-08

Tool: `scripts/e2e-api-probe.cjs` — status/schema/latency capture, labeled
`[QA-AUDIT-TEST]` writes with cleanup, billing guard (money routes read-only),
empty/malformed validation states, 404 honesty. Corrected run: **16 calls —
13 PASS / 3 WARN**.

## Confirmed kernel findings (all reproduced twice)

**F1 (P1) — `facts/add` duplicates writes 5×.** One POST `/api/memory/facts/add`
created FIVE distinct store records (`fact-…` ids, identical title/content).
Dedupe/idempotence missing in the write path. Cleanup had to delete all copies.

**F2 (P2) — validation errors return 503.** Empty `facts/add` body and
malformed `observations/record` payloads answer `503` ("missing memory
content" / "missing observation content"). 503 = service unavailable; a client
validation error must be 400/422. Probe expectation kept strict (WARN stays
visible until the kernel is fixed).

**F3 (P1) — deleted records remain FTS-searchable (zombie index).**
`POST /api/memory/delete` reports `deletedCount:1, ok:true` per record and the
authoritative store (`/api/memory/list`) drops to 0 rows — but
`/api/memory/fts-search` still returns every deleted row indefinitely
(10/10 zombies after a 2-wave cleanup + waits). Search-level data-integrity
bug: a user who deletes a memory can still find it. Fix: invalidate the FTS
(+ vector cache) projection inside the delete path.

## Probe-side notes (not product bugs)

- `GET /api/agent-memory/pickup` is POST-with-body (400 "invalid JSON body" on
  GET; ideally 405). Config is not at `/api/config` or `/api/kernel/config`
  (404 both) — exercised indirectly via `/api/billing/status`; exact route
  name to be confirmed from the kernel router before the next probe version.
- Slow calls: `/api/mcp/tools` 11.5s (tool-inventory aggregation),
  `/api/billing/status` ~3.5s + `/api/agent-memory/stats` ~3.8s (config-read
  path; above the documented ~3s), semantic `/api/memory/search` 2–12s
  (cold-embed class; FTS fast path 48ms).

## Cleanup status

Authoritative store: clean (0 test rows). FTS index: 10 zombie rows from the
deleted probes — left in place deliberately as F3 evidence; the kernel fix
(invalidate-on-delete) is the remedy.

---

# Phase 3 — Interactive UI pass (memory-search flow) — 2026-12-08

Tool: `scripts/e2e-cdp-interactive.cjs` — real typing/clicking/submitting via
CDP with console + network telemetry, valid AND validation states, self-owned
audit tab. Flow result: PASS — labeled query typed (27 chars), Enter submit
rendered results, empty-submit surfaced validation text.

Findings from this pass:

1. **[FIXED] Dual-brand h1 (P2).** The rendered page header read
   "🌌 HYPERNEXUS TORMENTNEXUS Kernel Console" — a wave-converted
   `productBrand.name` prefix glued to a stale `TORMENTNEXUS Kernel Console`
   badge literal in `dashboard-home-view.tsx` (the mission-control header has
   the same h1 with the clean badge — the intent). Badge now reads "Kernel
   Console"; the `⚡ TN` nav monogram now derives from a new `productBrand.mono`
   field ("HN"/"TN"). tsc clean; no test assertions on the old strings.
2. **[OPEN, P2] Dialog accessibility violations.** Console error:
   `DialogContent requires a DialogTitle for the component to be accessible
   for screen reader users` + warning: `Missing Description or
   aria-describedby` — a dialog on this surface lacks its Radix/shadcn
   DialogTitle and DialogDescription. Screen-reader regression; needs the
   dialog component located and titled.
3. **[DOWNGRADED] 502 on /api/go/api/research/queue.** Observed once during
   the flow; direct re-check of both the kernel endpoint and the web proxy
   returned 200 — transient (the flow raced the kernel restart window from
   the session-context deploy). Endpoint healthy.
4. Benign: `net::ERR_ABORTED (Fetch)` teardown aborts from the harness's own
   navigation (known class; no 4xx/5xx otherwise).
