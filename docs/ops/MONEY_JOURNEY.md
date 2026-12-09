# Money Journey — Real-Charge Runbook (Phase 2)

> **Goal (CONSENSUS-2026-12-06):** prove the funnel with **one real charge**
> end-to-end before any growth work. The product's real-money moment is the
> **$1.99/team 14-day trial** (docs/PRICING.md, owner-confirmed) — that is the
> charge to prove. "0 live installs" is the honest starting number; this
> runbook takes it to "1 real paying team."
>
> **Blocked today on one thing:** the live Stripe secret key is EXPIRED
> (last verified 2026-10-09) — every checkout fails server-side. Step 0 is
> owner-gated.

## The journey (what the buyer experiences)

```
hypernexus.site → Pricing → "Start 14-Day Trial — $1.99"
  → checkout.html (seats 1–5) → POST /api/v1/billing/checkout
  → Stripe Checkout (card entry) → pay $1.99
  → success.html → entitlement granted → dashboard reflects the team
  → webhook confirms → subscription scheduled ($5/seat/mo after 14 days)
```

## Step 0 — Fix the key (owner, ~5 min)

1. Stripe Dashboard → Developers → API keys → roll the **secret key**
   (the old one is expired anyway; rotation is free).
2. Put it where the kernel reads it (see `docs/ops/PRODUCTION_INVENTORY` /
   credential-rotation notes — the P0 token rotation should ride along here).
3. Verify the **price IDs** in the billing code still exist in the new-mode
   Stripe account (trial price + seat subscription price).

## Step 1 — The real charge (owner's card, $1.99)

1. Open `https://hypernexus.site/pricing.html` in a clean browser profile.
2. Click **Start 14-Day Trial — $1.99** → verify the Stripe Checkout page
   actually loads (this alone proves: API route → Stripe session → redirect).
3. Pay with your own card. **Amount must be exactly $1.99.**
4. Record for the scorecard: Stripe **payment-intent ID**, **checkout-session
   ID**, receipt email timestamp.

## Step 2 — Verify each hop (this is the part that matters)

| Hop | Check | Evidence to capture |
|---|---|---|
| Checkout API | `POST /api/v1/billing/checkout` returns a `stripe.com`/`hypernexus.site` URL (the allowlist in `buyNow()` enforces this) | response body |
| Stripe | payment status `succeeded`, amount 199 | payment-intent ID |
| Webhook | `checkout.session.completed` (or equivalent) received by the kernel, processed without error | kernel log line + webhook event ID |
| Entitlement | team/seat record created; license key or session issued | entitlement record ID |
| Dashboard | the new team visible in billing/teams UI (no phantom "VAULT IS EMPTY" contradiction) | screenshot |
| Email | receipt + welcome path (or an honest "no email configured" state) | timestamp |

## Step 3 — Lifecycle sanity (same day)

- Confirm the **$5/seat/mo** subscription is scheduled (trial end +14d).
- Confirm the trial terms recorded match docs/PRICING.md: per TEAM, up to 5
  seats, 14 days, one trial per team, charged at trial start.
- If the founding variant is active (see `FOUNDING_VARIANTS.md`), test its
  checkbox path once: `plan:"founding"` should charge $200 one-time **in
  addition** — or be absent entirely if Variant B was chosen.

## Step 4 — Score it

Fill the Dec-20 scorecard (`docs/ops/SCORECARD_2026-12-20.md`) rows:
"Real charges processed: 1", "Time-to-first-dollar: <date>", "Hops verified:
6/6". If any hop failed, the failure IS the next work item — record it there,
fix, and re-run from Step 1.

## Refunds & safety

- This is a real charge — keep it real (a refund would make the proof hollow),
  but if a hop fails mid-flight and money moved without entitlement, refund the
  payment-intent in the Stripe dashboard and note it in the scorecard.
- Never paste API keys into this or any doc. The rotation notes point at the
  credential store paths.

## Definition of done

One real $1.99 payment with all 6 hops verified and captured, the scorecard
row filled with IDs (not adjectives), and the Dec-20 report able to say
"money has crossed the wire" — or an honest, specific failure at a named hop.
