# Customer-Facing Parity Strategy — "Parity by Default, Superpowers on a Switch"

Owner directive (2026-02-08): every customer-facing surface (web interface,
web client, mobile app — wrapped or native — and every whitelabeled branded
page) must be **visually identical in layout and function to comparable
functionality on competing products** by default. All progress that exceeds
or is unique to us is **kept, hidden by default**, and revealed by a switch —
so the parity view proves "we do everything they do" and the flipped view
proves "and much more."

---

## 1. The Doctrine

1. **Parity is the default presentation.** A prospect comparing us side-by-side
   with a competitor must see the same elements, in the same places, doing the
   same things. No missing buttons, no unfamiliar layout, no "what is this?"
2. **Nothing gets deleted.** Every superior or unique capability is developed
   continuously and kept production-ready — just **not shown in parity mode**.
3. **One switch flips the mask.** `parity` ⇄ `full` mode. The flipped view is
   the demo ace: "same as them — and here is what they can't do."
4. **The matrix is the roadmap.** Element-by-element parity tracking organizes
   the interface evolution: every element gets implemented in competing
   products' style(s), and we deliberately implement the *same element
   multiple ways* (variation flags) to learn which arrangement is most
   intuitive, then promote the best.
5. **Layout rationalism.** Ordering is by importance and frequency — most-used
   and most-important first — evaluated per variation until the arrangement is
   obviously, boringly efficient.

## 2. Competitive Reference Set

Chosen from the repo's own positioning evidence (docs/OUTREACH.md,
docs/CONTENT_CALENDAR.md anchor on Cursor, OpenAI, Anthropic). Surfaces map to
reference products by class — *confirm or redirect this set and the matrix
follows*:

| Our surface class | Primary references | What "parity" means there |
|---|---|---|
| Conversational client (chat with agents) | **Claude.ai**, **ChatGPT web** | Message composer, conversation sidebar, model selector, message actions (copy/retry/branch/edit), attachments, artifacts/canvas, usage meter, settings dialog |
| Agent workspace / ops console | **Cursor** (app chrome), **LangSmith/Langfuse** (traces) | Session list, trace timeline, diff viewer, integrated terminal, file tree, command palette (Cmd-K), status bar, run history, cost panel |
| Marketing + pricing pages | **Linear/Vercel-class** SaaS conventions | Hero, feature grid, pricing table (3-tier), changelog, docs nav, login/account flows, CTA discipline |
| Mobile / wrapper shell | **Claude/ChatGPT mobile apps** | Bottom tab bar, thread list, composer dock, share sheet, push settings |

## 3. The Element Audit Template

Every element of every reference product is inventoried as one row. The row
is the atom of the roadmap:

```
ELEMENT: <what it is>
PRODUCT/LOCATION: <reference product + where it appears>
MEANING & PURPOSE: <why the element exists — what user job it serves>
APPEARANCE: <shape, position, affordances — the visual grammar>
DESCRIPTION: <the copy/tooltips/labels it uses>
FUNCTION: <exact behavior, states, edge behaviors>
OUR EQUIVALENT: <component + route in this repo>
PARITY STATUS: <missing | partial | matched | matched+>
SUPERPOWER EXTENSION: <what ours does beyond the reference — HIDDEN by default>
VARIATION FLAGS: <the alternate implementations we run to learn layout>
```

Status semantics: **matched+** means parity achieved AND an extension exists
behind the switch. The goal state is: every row `matched` or `matched+`, with
zero `missing` in parity mode.

## 4. First Inventory Pass — the Console (highest-value surface)

Our dashboard is an agent-ops console. Parity rows below reference the
Cursor/LangSmith chrome and the chat clients' interaction grammar. Detail
rows expand per element in follow-up passes.

| Element (reference) | Purpose | Our equivalent | Status | Superpower (hidden by default) |
|---|---|---|---|---|
| Conversation/session sidebar (Claude.ai) | Find & resume threads | `dashboard/sessions` + session list | partial | Cross-session bus, federation peers |
| Message composer + model selector (Claude/ChatGPT) | Primary input surface | CLI-harnesses / dispatch surfaces | partial | Multi-agent dispatch (council) |
| Trace timeline (LangSmith) | Debug agent runs | `dashboard/audit`, chronicle | partial | **Session Observatory** (unified 3-source session graph) |
| Command palette Cmd-K (Cursor) | Fast navigation/actions | `ui/command.tsx` (CommandDialog) | matched | Semantic tool discovery |
| Integrated terminal (Cursor) | Run commands in-context | terminal panel | matched | Kernel tool console |
| Cost/usage panel (all) | Spend visibility | `dashboard/billing` | matched | Live per-session token accounting |
| File/tree + diff viewer (Cursor) | Inspect changes | `dashboard/code` | partial | Repomap + AST search |
| Settings dialog (all) | Account/config | `dashboard/settings`, account | matched | Kernel config editor |
| Session memory (none — unique) | — | `dashboard/brain`, memory views | n/a | **The flight recorder itself** |
| Autopilot/conductor (none — unique) | — | `dashboard/autopilot`, conductor | n/a | Autonomous multi-agent workflows |
| Pricing table (Linear-class) | Buy | `docs/PRICING.md` → billing page | partial | $200 founding-tier construct |

Unique-to-us rows (Brain, Autopilot, Conductor, Council, Workshop, Chronicle,
Swarm, Session Observatory) remain fully built and hidden in parity mode.

## 5. The Switch — implementation contract

`apps/web/src/lib/ui-mode.ts` is the single source of truth:

- `UIMode = 'parity' | 'full'`; **default `'parity'`**.
- Resolution order: explicit user toggle (persisted) → `NEXT_PUBLIC_HN_UI_MODE`
  env (build-time) → default.
- Every hideable feature has a `FeatureId` with class `parity` (always shown)
  or `superpower` (shown only in `full` mode).
- `isFeatureVisible(id)` is the only visibility API surfaces may consult;
  components never read the mode directly (so future modes — per-variation
  layout flags — slot in without touching surfaces).
- Whitelabel: branded pages inherit the same mode per tenant.

## 6. Variation Program (the learning engine)

1. Each parity element may carry N implementations behind variation flags
   (e.g. `nav-layout: sidebar-v1 | sidebar-v2 | command-first`).
2. Variations run side-by-side (internal dogfood + opt-in beta) collecting
   effectiveness signals: task completion, time-to-target, mis-clicks.
3. The winning variation becomes the default; losers stay available as
   alternate implementations (nothing is deleted).
4. Every promotion is recorded in the CHANGELOG with the evidence.

## 7. Execution Roadmap

- [x] Strategy charter + audit template (this document)
- [x] `ui-mode.ts` switch infrastructure + feature classification
- [x] Sidebar navigation gated on `isFeatureVisible` (first wired surface)
- [ ] Home-view tab bar gated (UnifiedDashboard inline tabs — careful, shared)
- [ ] Mobile/wrapper shell parity audit (nav bar, composer, thread list)
- [ ] Element rows expanded to full template detail (per surface pass)
- [ ] Whitelabel branded-page parity pass
- [ ] Variation flags for nav layout (first learning pair)
