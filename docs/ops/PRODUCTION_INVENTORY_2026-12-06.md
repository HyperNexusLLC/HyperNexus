# Production Inventory — 2026-12-06

> Built from **real HTTP probes** (this file) + the Muse.ai external-browser sweep
> (same morning). No README claims. Phased plan Phase 1 deliverable from
> CONSENSUS-2026-12-06 (`~/workspace/project-reviews/hypernexus-direction-2026-12-06/`).

## Route probe results (curl, 2026-12-06 ~12:40–12:50 local)

| URL | Status | Notes |
| --- | --- | --- |
| `https://hypernexus.site/` | 200 | landing; dead CTAs (trial/sign-up silent no-ops) |
| `https://hypernexus.site/pricing` | 200 | calculator computes nothing (seats/Founding/toggle inert) |
| `https://hypernexus.site/dashboard` | 200 | **P0: unauthenticated console** (kernel v1.0.11-era build) |
| `https://hypernexus.site/login` | 200 | submits to `Network error` (auth backend unreachable) |
| `https://hypernexus.site/auth/login` | 404 | all 5 `/auth/*` link targets 404 |
| `https://cloud.hypernexus.site/` | 200 | serves `cloud_login_b.html` only |
| `https://cloud.hypernexus.site/dashboard` | 404 | bare nginx 404; +12 sub-routes 404 (Muse sweep) |
| `https://demo.hypernexus.site/` | 200 | **intermittent**: 502 during Muse sweeps (16:29–16:38 UTC), 200 at 12:50 |
| `https://releases.hypernexus.site/` | 200 | 5 binaries download correctly (31.4–34.6 MB) |

SSH to `hetzner` (5.161.250.43:22): **connection timed out** (re-probed 2026-12-06).
Host is alive on HTTPS → port-22-level block (firewall / fail2ban / ISP), NOT local
resource starvation (39 GB RAM free at probe time). Owner-side recovery paths:
Hetzner Cloud Console (firewall + fail2ban), or deploy from another network.

## P0 — exposed console (owner-gated containment)

`hypernexus.site/dashboard` renders a full kernel console with NO auth: billing
details ($499/mo subscription artifact, card on file, Stripe customer ID), OIDC
client ID, local Windows paths, and a **live SSE token — treat as compromised,
rotate**. Readouts self-contradict (Offline/0m vs 50404d uptime; "VAULT IS EMPTY"
beside a live system). Destructive controls untouched by the audit.

Phase 0 acceptance (consensus): an unauthenticated re-visit renders no console;
rotation confirmed. Blocked on server access — see SSH note above.

## Claims vs verified reality (cut-list evidence)

| Claim in market copy | Verified reality |
| --- | --- |
| MCP counts "14,250+" (site) / "20,000+" (docs) / "11,750+" (README) | 2,795 verified live (TODO metrics) |
| "102/102 smoke routes" (README) | true for the LOCAL dashboard only; contradicted by production |
| Download v1.0.0 / changelog v1.0.1 / dashboard v1.0.11 | repo is at 1.0.100 (kernel 1.0.95 local) |
| Entity: "HyperNexus LLC" / "HyperNexus, Inc." / "not yet legally formed" | unresolved — owner call |
| Download sizes on the site | overstated ~1.2–1.6 MB per file |
| Pricing: "$1.99 14-day trial → $5/seat/mo + $200 founding" (site, = docs/PRICING.md) | see pricing-record conflict below |

## Pricing-record conflict (unresolved — Robert's call)

Two documented variants, no primary message in the searchable record for the later one:

1. **`docs/PRICING.md` (committed 2026-10-25, `25050770ad`)** — header: "Status:
   FINALIZED — confirmed by Robert (principal) after agent-side review by the
   pi session and Muse": **$1.99 trial (14d) → $5/mo per seat → $200 founding upsell**.
2. **Alleged "Nov 16 ruling"** (cited by Muse's audit + consensus leg): **$1
   trial → $50/seat/mo or $500/seat/yr, founding dropped**. Later in time if
   real, but not present in this conversation's full searchable history, and
   TODO.md still lists "Pricing sign-off" as OPEN ("Reconcile with ROADMAP.md
   ($50/seat/year) at sign-off time").

**RESOLVED 2026-12-06 by owner ground truth.** The resolution was already recorded in `README.md` (epistemic note, 2026-12-01): `docs/PRICING.md` (git `25050770ad`, 2026-10-25) is **FINALIZED and confirmed by Robert (principal)** — $1.99/team 14-day trial → $5/seat/mo → $200 founding upsell. The "$500/seat/yr re-finalization" and the $50/seat/yr + $9 tier figures are **lane artifacts, explicitly superseded** ("do not quote them"), and the "Nov 16 ruling" cited by one review leg belongs to that artifact family. Copy unification proceeds around the Oct-25 model only. The one judgment reserved for Robert: the **founding-team construct** ($200 upsell) — one consensus leg wanted it removed; the owner-confirmed PRICING.md includes it.

## Site-copy surgery — batch 1 (executed 2026-12-06)

Deployed source identified by live-site title fingerprint: `marketing_agent/hypernexus_site/index.html`. Consensus cut-list applied (non-pricing scope): MCP-count claims ("14,250+" ×7 sites across index/pricing/checkout) → "thousands of MCP servers" (the 5,700+ skills count kept — verified against the 5,776-module registry); "Sign Up Now!!!" → "Start 14-Day Trial — $1.99" (it opens a checkout, not sign-up); "$1.99 first month" → "$1.99 14-day trial" (PRICING.md: charged at trial start, 14 days); footer Changelog (wrong repo: marketing_agent's changelog) → site-local `/changelog.html`; changelog "v1.0.1 Latest" → "Unreleased" + published-version notice (true release = v1.0.0 on releases.hypernexus.site). Plus the HyperNexus README: "102/102 smoke routes" claims ×2 → LOCAL-qualified with a pointer here; stale "$50/seat/year" quotes ×2 → owner-confirmed $5/seat/mo.

Post-edit verification: zero residual bad strings in the four live files. The trial/buy funnel code (`buyNow()` in index + pricing) already fails loudly (alert + console on dead endpoint) — the audited "silent no-op" buttons are the **stale live deploy**, healed by re-deploying this source (SSH-blocked). Deferred to deploy-time: stale version/size strings present only in the deployed build, blog-archive bulk cut, brand-drift `@tormentnexus` npm snippets (packages verified live), `/compare`+`/checkout` residual harmonization.

## Consensus outcome (CONSENSUS-2026-12-06, 3 legs)

**Unanimous**: flight recorder is the product (not "control plane"/cloud-first);
P0 containment hour-scale; feature freeze for the window; pull-based,
SSH-independent deploy path with tested rollback before product work; one money
journey verified with a real $1 charge; one pricing model (numbers pending, above);
cut the false claims + dead CTAs + blog-archive bulk + founding construct (latter
two entangled with the pricing ruling); boring ops (systemd, external monitoring,
backups with restore test, one version string); ChatGPT's Dec-20 scorecard as the
reporting shape.

**Tensions left to Robert**: pricing shape (Gemini's lifetime/$29 variant vs seat
pricing), $1 charge mechanics, cloud's fate (shut 90d / freeze / demote), auth
model (no custom auth vs authenticated dashboard deliverable), deploy components
(converged on pull-based; tooling choice open).

**Adopted diagnoses**: Gemini's server-side resource-starvation hypothesis for the
SSH timeouts is partially tested here (local starvation ruled out; server-side
swap/OOM/load check needs access); Muse's reality-contact framing ("internal QA
green on the same morning as an external P0") adopted as the standing caution
against local-only success metrics.
