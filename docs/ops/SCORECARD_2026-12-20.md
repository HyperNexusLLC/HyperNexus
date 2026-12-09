# Dec-20 Scorecard — Baseline 2026-12-06 (ChatGPT's consensus reporting shape)

> Unanimous (CONSENSUS-2026-12-06): report the business by Dec 20 with numbers,
> not adjectives. Baseline filled 2026-12-06 from verified tool results only.

## The scoreboard

| Metric | Baseline (2026-12-06) | Target (2026-12-20) | Evidence source |
|---|---|---|---|
| Real charges processed | **0** | **1** ($1.99 trial) | Stripe (see MONEY_JOURNEY.md) |
| Paying teams | 0 | 1 | Stripe |
| Trials started | 0 | 1–3 | billing records |
| Downloads (working binaries) | **5/5** verified working | sustained | releases.hypernexus.site |
| Production console exposure | **P0 OPEN** (unauthenticated) | **closed** | inventory doc |
| Deploy path | kit ready, **install pending** | timer installed + live drill done | PULL_DEPLOY.md |
| Money funnel (home → checkout) | code honest, **endpoint dead** (expired Stripe key) | end-to-end verified | MONEY_JOURNEY.md |
| Site copy truthfulness | batch 1 done (counts/CTAs/versions) | residuals swept post-deploy | TODO.md |
| Version string consistency | source unified (published = v1.0.0) | deployed copy matches | changelog.html notice |
| Pricing model | **one model, owner-confirmed** (Oct-25) | founding call applied | FOUNDING_VARIANTS.md |
| Open P0s | 2 (console exposure, token rotation) | 0 | PRODUCTION_INVENTORY |
| Local QA health | dashboard 2/103 honest-state findings | sustained | CDP sweep record |

## What must be true by Dec 20 (the honest list)

1. **A real charge has crossed the wire** with all 6 hops captured — or a
   named, specific blocker at a named hop (no "we're working on it").
2. **The exposed console is closed or gated** — the P0 from the dual-agent
   audit cannot survive a third week.
3. **The deploy timer is installed** and one rollback drill ran live.
4. **One pricing story everywhere** — including the founding call applied.
5. **The README/site claims all carry a verifier + date** or say "unverified."

## Rules of the scorecard (agreed)

- Numbers, not adjectives. Every row needs an evidence source.
- A green test suite is not a successful deployment (ChatGPT) — pipeline rows
  count only when observed in production.
- "0" is a fine number. Fake-green is not.

## Sign-off

- [ ] Robert reviews this file in the week of Dec 15 and stamps the reality
      check (this is his report card of the machine, not the machine grading
      itself).
