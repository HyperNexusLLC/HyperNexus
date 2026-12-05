# Progress Plan — December 2026 (14-day first-yes-survivable sprint)

_Created: 2026-12-01 · Version: 1.0.89 · Owners: Robert (principal), pi/mimo lanes (execution)_
_Consensus basis: cross-model roundtable (Bobbi/Muse + Gemini + ChatGPT) — "the recorder is the company" (Position A). Feature freeze standing._

## The one-line thesis

> The engine is real, the empire is not. **Make the engine undeniable and the docs honest;
> the empire waits.** Proof before features; a claim carries a verifier and a date, or the
> words "lane-reported."

## Pillar 1 — Money path truth (gates every dollar) 🔴 owner-assisted

| Step | Action | Owner | Status |
|---|---|---|---|
| 1 | Fix expired Stripe key (`.env` on Hetzner) | Robert | 🔴 |
| 2 | $1 test charge: checkout → webhook → premium grant | Robert + agent verifies | 🔴 |
| 3 | Verify Mercury payout lands | Robert + agent observes | 🔴 |
| 4 | Pricing sign-off in Robert's voice for buyer quotes | Robert | 🔴 |

**Definition of done:** a real card is charged and the money lands in the Mercury account.

## Pillar 2 — Proof surface (the demo) ✅ mostly shipped

| Step | Action | Status |
|---|---|---|
| 1 | Session Replay flight recorder (kernel + dashboard, TTFO metric) | ✅ v1.0.89 |
| 2 | Demo kit: one-command preflight + guided founder walkthrough | ✅ v1.0.89 |
| 3 | Trace arm: per-session causal chains (:7781) | ✅ v1.0.89 |
| 4 | Decision traces surfaced on the replay page | ✅ v1.0.90 |
| 5 | Live-proof benchmark (routing/latency numbers) | 🔒 owner-gated (Ollama) |
| 6 | Audit-shaped demo story (video script rewrite) | ✅ v1.0.90 |

**Definition of done:** a prospect watches their own session get replayed and reaches for a
card. The demo must never discover a broken precondition in front of a prospect —
`npm run demo` proves readiness in private first.

## Pillar 3 — One-team pilot 🔴 owner-gated

| Step | Action | Owner | Status |
|---|---|---|---|
| 1 | Confirm pilot list (Lum's brokerage names) | Robert | 🔴 |
| 2 | Dan Kennedy demo readiness | Robert | 🔴 |
| 3 | Founder check-ins while they watch their replay | Robert + agent supports | 🔴 |

**Definition of done:** 1–3 real teams using it weekly with before/after numbers.

## Support lanes (small effort each, all-week)

- **Docs honesty (rolling):** every claim gets a verifier + a date. Catalogue of drift fixes in root `HANDOFF.md` (2026-12-01 entry).
- **Demo-blockers only:** the H1 tRPC gap (78 procedures) is triaged to demo-blocking items only — everything else stays cut.
- **Security:** rotate the exposed Hetzner credentials (`docs/API_KEY_ROTATION_CHECKLIST.md`) before any public launch.
- **Fleet support:** keep batteries green across the 40 harness integrations; siblings get support in proportion to their place on this plan (fwber/CRM/site lanes = maintenance only).
- **Ops reliability (2026-12-04, done):** the dashboard outage is root-caused and hardened — lock-aware build pipeline, pnpm-sibling graft (standalone MODULE_NOT_FOUND breaker), supervisor wedge-recovery + persistent logging. Release gate green on v1.0.93; runtime (kernel + dashboard) aligned to v1.0.93. A2A kernel contract K1-K6 + cross-implementation conformance (7/7) complete on the consensus track.

## What "success" looks like on Dec 15

1. **Money has moved** through the product at least once (the $1 test + payout).
2. **At least one real team** has watched their own session replay.
3. **Every published claim** has a verifier and a date.
4. **Nothing new was built** that wasn't on this plan. (The discipline is the deliverable.)

## Sequencing rule

Owner-gated steps are _unblocked_ by pinging Robert with the exact one-ask summary (already
done per item); execution lanes work only on the non-gated rows. If a row needs a decision
Robert hasn't made, it moves to the owner queue — it does **not** get decided by model
consensus (standing epistemic rule: owner ground truth beats model agreement).
