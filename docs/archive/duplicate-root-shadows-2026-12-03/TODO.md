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
- [x] **Demo kit extensions**: decision traces on the replay page (v1.0.89, commit 6a8802f048)
- [ ] **Live-proof benchmark** (`docs/LIVE_PROOF_BENCHMARK.md` v1.2) — 🔒 owner-gated: needs Ollama engine restored + Robert's go
- [x] **Audit-shaped marketing story** — claim→verifier map + cut rules appended to `docs/VIDEO_SCRIPT.md` (2026-12-01)

## P1 — Pilot (owner-gated)

- [ ] Confirm pilot list (Lum's brokerage names; Dan Kennedy demo readiness) — Robert
- [ ] Founder check-ins once a team watches their own session replay

## P1 — A2A universal extension, kernel side (consensus 2026-12-03)

Record: `docs/ai/planning/A2A_EXTENSION_CONSENSUS_2026-12.md` (cross-model, dissent with teeth). Enforcement rule: the extension is untrusted by construction — all checks at the backend/identity boundary.

- [x] K1 signed-envelope ingress (POST /api/a2a/envelope): Ed25519 verify, session-identity binding, envelope-ID dedupe (fail closed)
- [x] K2 deliveredVia policy enforcement server-side (DOM-tier refuses gated topics/approvals)
- [x] K3 registry lookup + coordinator channel + hierarchical observation
- [x] K4 pairing with mutual fingerprint confirmation + expiry + revocation
- [x] K5 delivery-semantics states (observed→executed) + clock-skew bounds
- [x] K6 least-privilege manifest validation + wake-race fail-closed telemetry

## P2 — Demo-blockers only (H1 tRPC)

- [x] Triage + wire-or-declare (v1.0.89, cb2b8fe34b + 06fa18add4): compat 128->154/174 supported; demo breaks 9->5 (declared); non-demo 31->15 (agent-launch mutations by design, SSE subscriptions, prompts.* — no kernel surface, honest errors). Remaining 15 stay cut per consensus.

## P2 — Missing-feature gaps (`docs/ANALYSIS_MISSING_FEATURES.md`)

- [x] **Progressive skill disclosure** — done (v1.0.89, a468222f4e): GET /api/skills/disclose goal-ranked top-K + working set + SkillsPage panel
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
