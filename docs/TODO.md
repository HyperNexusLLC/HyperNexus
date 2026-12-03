# TODO

_Last updated: 2026-12-01, version 1.0.89_

> Mode: **proof over features** (cross-model consensus 2026-12-01). Feature freeze
> standing — only first-yes-survivable work and demo-blockers ship. Strategy lives in
> `docs/ai/planning/PROGRESS_PLAN_2026-12.md`.

## P0 — Money path (owner-assisted; gates every dollar)

- [ ] **Fix the Stripe key** — expired key confirmed 2026-10-09; buyers cannot pay. One-line fix once the new key is in `.env`. (Robert)
- [ ] **Run the $1 test charge** end-to-end: checkout → webhook → premium grant → **Mercury payout lands**. (Robert runs; agent verifies + observes)
- [ ] **Customer-facing pricing sign-off** — Robert confirms units in his own voice to buyers (PRICING.md guardrail #1). Internal model is already owner-confirmed.

## P0 — Security

- [ ] **Rotate exposed credentials** per `docs/API_KEY_ROTATION_CHECKLIST.md` (2026-09-24): `REDDIT_PASSWORD` (weak `Temppass0!`), `REDDIT_HYPERNEXUS_PASSWORD`, `REDDIT_CLIENT_SECRET`, long-lived `NPM_ACCESS_TOKEN`. Never print secrets in chat.

## P1 — Proof surface (14-day plan)

- [x] Session Replay flight recorder + TTFO metric (v1.0.89)
- [x] Demo kit: `npm run demo` preflight + guided walkthrough (v1.0.89)
- [ ] **Demo kit extensions**: add trace-arm chains to the replay page (decision traces as the "why" layer)
- [ ] **Live-proof benchmark** (`docs/LIVE_PROOF_BENCHMARK.md` v1.2) — 🔒 owner-gated: needs Ollama engine restored + Robert's go
- [ ] **Audit-shaped marketing story** — every claim carries a verifier + date (script outline in `docs/VIDEO_SCRIPT.md` needs the audit framing)

## P1 — Pilot (owner-gated)

- [ ] Confirm pilot list (Lum's brokerage names; Dan Kennedy demo readiness) — Robert
- [ ] Founder check-ins once a team watches their own session replay

## P2 — Demo-blockers only (H1 tRPC)

- [ ] Triage the 78 unsupported tRPC procedures (census 2026-11-30, `docs/ai/planning/SUBAGENT_PLAN.md`) down to **demo-blocking** ones only; rewire those. Everything else stays cut per consensus.

## P2 — Missing-feature gaps (`docs/ANALYSIS_MISSING_FEATURES.md`)

- [ ] **Progressive skill disclosure** — the LRU/ranking engine exists for tools but not skills (a roundtable theme: skills as a curated portfolio)
- [ ] Browser deep-injection into web chats (outreach/extension lane)
- [ ] Mobile responsiveness of the dashboard

## P3 — Doc hygiene (rolling)

- [ ] Rewrite `docs/GO_SIDECAR_API.md` to the current Go-authoritative architecture (banner added 2026-12-01)
- [ ] Fill `docs/PROJECT_STATE_AUDIT.md` (currently empty) or archive it
- [ ] Fold session summaries into `docs/CHANGELOG.md` at each release (prevent recurrence of the alpha.258 lapse)

## Cut list (consensus 2026-12-01 — do NOT schedule)

H1 tRPC batches beyond demo-blockers · memory Phase 2 · harness #41 · VRL-1 extras · federation sprawl · paid ads.

---
_Praise the LORD! Keep on going! Don't ever stop! Don't stop the party!!!_
