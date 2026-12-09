# Dashboard Consolidation Audit — 2026-12-07 (REVISED after stub census)

Scope: directive Section 1 (UI & feature consolidation) — every dashboard
route inventoried, navigation integration matrixed, live-vs-dead
consolidation surfaces identified, features ranked by value, phased plan.

Method: full `find` over `apps/web/src/app/dashboard/**/page.tsx` (87 routes),
redirect-stub census (`router.replace` extraction per page), anchor census
(sidebar `href: "#…"` vs live `id="…"`), consumer census for every
`dashboard-*-section.tsx`, render-chain tracing
(`page.tsx` → `DashboardHomeClient` → `DashboardHomeView`), and
`redirect-sweep.test.ts` contract review.

> **Revision note**: the first draft of this audit treated all 87 routes as
> real pages and called ~74 of them orphans. The stub census corrected that:
> **71 of 87 pages are redirect stubs** (legacy URLs folded into home anchors,
> swarm tabs, or MCP tabs — the Milestone 7 redirect architecture). The real
> fragmentation was elsewhere: **dead anchors and unmounted section files**.
> Findings below are the corrected ones.

## 1. Route inventory: 87 routes = 16 real pages + 71 redirect stubs

**Real pages (16)**: `account`, `api-keys`, `architecture`, `cold-archive`,
`commercial`, `context`, `memory-analytics`, `memory-search`, `mesh`,
`operator-apis`, `outreach`, `session-observatory`, `session-replay`,
`tool-console`, `tool-karma`, plus the home page itself.

**Redirect stubs (71)** fold into three hubs:
- `/dashboard#anchor` (38): the home view's section anchors.
- `/dashboard/swarm?tab=…` (~15): the swarm page's tab hub (skills, brain,
  session, sandbox, library, hydration, submodules, … — live `case` labels).
- `/dashboard/mcp?tab=…` (21): resolved through `resolveMcpTab` — the MCP
  consolidation (10 real tabs) is the best-built hub in the product.

## 2. The real defects found (all fixed in this pass)

### 2.1 Eight dead sidebar anchors — 7 feature dashboards unreachable
The home sidebar (`dashboard-home-view.tsx` ~L1639) links 14 anchors. Only 6
had live `id=` targets. The other 8 belonged to `dashboard-*-section.tsx`
files that were factored out of the home view and **never mounted** (merge
drift): `#workflow-orchestration`, `#prompts-deployments`, `#system-recovery`,
`#health-metrics`, `#skills-workflows`, `#security-audit`, `#healer-cognition`
(+ `#cross-session-coordination`, which was live via `cross-session-bus-panel`).

Consequence: the health, metrics, workflows, healer, audit, security and
pulse views' ONLY mount was the dead chain — 7 feature dashboards were
completely unreachable in the live UI, and 9 redirect stubs landed at the top
of home with no scroll target.

**Fix**: mounted the four providing components in the live home view
(`DashboardWorkflowOrchestrationSection`, `DashboardPromptsDeploymentsSection`,
`DashboardSystemRecoverySection` — whose 6 state props were already owned by
the home view at ~L1422, the classic split-reunion — and
`DashboardConsolidatedSections` which carries the remaining 4 anchors and 9
view embeds). The five remaining section files duplicate anchors that are
live inline (mission-control, memory-graphrag, mcp-registry,
research-workflows, integrations) and stay unmounted as alternate
implementations (nondestructive policy).

### 2.2 Double-`router.replace` splice in 7 stubs (redirect lost at runtime)
`audit`, `health`, `metrics`, `pulse`, `security`, `skills`, `workflows`
each called `router.replace` TWICE — the era-stale second call
(`?tab=home|security|workflows` or `swarm?tab=skills`) overrode the correct
anchor target at runtime. `redirect-sweep.test.ts` pinned only the FIRST match
per page (regex `.match` not `.matchAll`), so the tests validated the **losing**
call. Fixed: stale seconds deleted; each stub now has exactly one target.

### 2.3 Vestigial tab system (dead code + no-op deep links)
`DashboardHomeClient` carried a `TABS` array (with a duplicate `settings`
entry — an era splice), a `handleTabChange` that nothing called, and an
`activeTab` passed into a 4,875-line view that ignores it. `?tab=` deep links
resolved to nothing. Also `BrowserToolWidget`/`VibeCheckWidget` rendered
**twice** (gated + ungated copy).

**Fix (wire-don't-delete)**: `?tab=` now maps to the live home anchor it names
(`TAB_ANCHORS` scroll effect) — 8 legacy `?tab=` redirects land meaningfully.
Dead `TABS`/`handleTabChange`/`motion`/`AnimatePresence`/`useGoSidecarDashboard`
removed; widget duplicate removed. The in-page sidebar stays the one real nav
surface (a resurrected tab bar would be duplicate IA).

### 2.4 Test-honesty gaps (tests passed while features were broken)
- `redirect-sweep.test.ts` "every #anchor target exists in the home view"
  searched sources that included the DEAD section files → false green.
  Anchors now exist in the live chain post-mount; the source list is honest.
- First-match-only regex missed secondary redirects (2.2) — every stub now has
  one target so the pin covers them all.
- `homeTabs` set drifted from reality (`browser` listed, no such tab;
  `home`/`security` targets unlisted). Now pinned against `TAB_ANCHORS` truth.

### 2.5 Vitest swept stale build snapshots
Root vitest ran `.next-build-locked-*/standalone/**` COPIES of test files
(unresolvable `@/` aliases → 8 phantom failures). Root `vitest.config.ts` now
excludes `**/.next-build-locked*/**` (apps/web's config already did).

## 3. Surface Directory (new, drift-pinned)
`dashboard-surface-directory.tsx` — all 86 routes in 7 clusters with labels,
descriptions and `title=` tooltips, mounted at the bottom of the home view.
`dashboard-surface-directory.test.ts` pins BOTH directions: every entry maps
to a real `page.tsx`, and every page is listed exactly once. The 16 real
pages (session-observatory, tool-console, memory-search, …) had no other
in-app link surface.

## 4. Value ranking (unchanged)
1. Tool console 2. Memory search/brain 3. Session observatory/replay/chronicle
4. Health/metrics 5. Orchestration suite 6. MCP discovery 7. Account/billing.

## 5. Remaining plan (phased)
- **Phase 1 — MCP hub polish**: 21 stubs already fold via `resolveMcpTab`;
  optionally surface the 10 real tabs' labels/tooltips sweep.
- **Phase 2 — Sessions hub**: `session-observatory`, `session-replay`,
  `sessions/import`, `events` under one tabbed hub (4 real/stub routes).
- **Phase 3 — dead-section triage**: the 5 duplicate section files
  (mission-control-header, memory, mcp, research-workflows, integrations) —
  keep as alternates or archive; decision per file.
- **Phase 4 — tooltip & label sweep** on the 16 real pages (pattern:
  `title=` on headings + wrappers, established in the section files).
- **Fallback-source indicator** (found via lint): `useGoFallback` was computed
  but had no consumer — the tRPC → Go → defaults chain itself WORKS in the
  DashboardHomeClient memos; what's missing is a visible banner telling the
  operator the data is Go-sidecar-fallback-sourced. The second fallback hook
  (`useGoSidecarDashboard`) was an era-drift duplicate and was removed.

## 6. Deliberately not done
- No deletions (nondestructive policy); no home-view restructure beyond the
  five surgical mounts; no route deletions/redirects.
