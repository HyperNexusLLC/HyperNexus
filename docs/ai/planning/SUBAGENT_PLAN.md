# HyperNexus — Subagent Execution Plan

> Decomposition of remaining work into self-contained, testable units.

**Verify:** `npm test` (turbo) · `npm run smoke:dashboard` ·
`npm run check:placeholders` · per-addon batteries in `addons/*/bin/test-*.mjs`

> Scale note: this repo carries the largest backlog of the three (78 unsupported
> procedures + several multi-day items). Do **not** attempt a single fan-out
> across all of it. Split by surface and stage.

---

## H1 — Legacy subpage tRPC rewires (the bulk) ⚠️ decompose further

- **State:** census 2026-11-30 — **144 dashboard-referenced procedures,
  66 supported / 78 unsupported**. Home-embedded views are fixed and pinned in
  `redirect-sweep.test.ts`. The remaining 78 are LLM/session-op procedures with
  no local REST equivalent (agent/council/squad/swarm/pulse/marketplace/config/
  settings/oauth/hypernexusContext/suggestions/MCP working-set internals).
- **Two acceptable strategies** (decide before scheduling):
  1. **REST rewire** each procedure to a local equivalent, or
  2. **Declare unavailable honestly** — the repo already uses truthful empty
     `200`s where a master index is absent. Prefer honest unavailability over
     fake green (same principle as U1 in the UnitedCore plan).
- **Required decomposition before any subagent work:** split the 78 by namespace
  into ~8 batches (one batch = one writer, one PR). Do **not** hand a subagent
  "do the 78".
- **Acceptance (per batch):** procedure either backed by a live REST call or
  explicitly marked unavailable; `redirect-sweep.test.ts` still green;
  `npm run check:placeholders` clean.
- **Deps:** strategy decision · **Size:** XL → 8×M · **Class:** coupled
- **Parallel-safe:** across *batches* only, with one writer per batch

## H2 — Reasonix battery reconciliation

- **State:** `bin/test-reasonix-ext.mjs` = **67 pass / 58 fail** after the
  manifest version bump (1.0.49 → 1.0.84). Two distinct leftovers:
  - **(a) Host-contract disagreement.** T1 expects 36 tools declared in
    `reasonix-plugin.json runtime.tools[]`, but the runtime sidecar documents
    that reasonix v1.39+ **rejects** a `runtime.tools` field (tools come via the
    initialize handshake `TOOL_NAMES`). **Battery and runtime disagree on the
    contract.** TODO is explicit: *reconcile against a real reasonix install
    before changing either.* Do not "fix" either side speculatively.
  - **(b) T9 home wiring** fails because reasonix was never set up here
    (`~/AppData/Roaming/reasonix/config.toml` missing) — needs
    `reasonix setup` + `reasonix plugin install addons/reasonix --link --replace --yes`
    - restart (**owner interactive**).
- **Acceptance (a):** document the resolved contract in
  `addons/reasonix/README.md`, then align **one** side; battery moves off 58
  fails without breaking the runtime sidecar.
- **Deps (b):** owner · **Size:** M · **Class:** coupled
- **Status:** (b) BLOCKED on owner; (a) is investigable now

## H3 — Nexus Mailroom / zero-exposure key vault (post-payment)

- **State:** gated on Invoice #001 clearing. **`vault_engine.go` does not exist**
  in this repo (the verdict PDF assumed MDMAtk/TormentNexus code) — this is
  **new work**, est. ~half day Go.
- **Scope:** 2 endpoints only — `POST /vault/one-time-link` (ingest a client key
  once into an alias) + outbound header injection at the MCP proxy boundary so
  staff/agents invoke `alias://Stripe-Prod-Main` and never see raw keys.
- **Constraint:** tenant routing stays deterministic (Ed25519/HMAC in SQL);
  vectors classify MCP tools/payloads only — **never route tenants**.
- **Acceptance:** a raw key is never returned by any read endpoint; alias
  invocation works end-to-end; existing tenant routing tests unchanged.
- **Deps:** **payment gate** · **Size:** M · **Class:** coupled · **Status:** BLOCKED

## H4 — VRL-1 parity (owner-paced, port-on-demand)

- **Scope:** KMS master-key custody, t-of-n threshold release, Schnorr ring
  signatures, PBFT multi-writer ring state, Redis/Postgres shared stores, CUSUM
  anomaly monitor, VRL-4 Geometric Auth. Reference: `candlestixxx/HyperNexus-VRL-1`.
- **Rule from TODO:** *port only when a concrete consumer needs them.*
- **Status:** DEFERRED — do not schedule without a named consumer.

## H5 — Tray menu verification (from UnitedCore U3)

- **Scope:** verify `tormentnexus-tray.exe` menu (start/stop/quit servers) live,
  using the existing `go/internal/systray` full-shutdown path.
- **Acceptance:** menu actions observed working; results recorded in
  `docs/ai/testing/` per the DevKit convention.
- **Deps:** none · **Size:** S · **Class:** mechanical · **Parallel-safe:** yes
- **Note:** this is the hand-off from UnitedCore's TODO line 23.

## H6 — Harness matrix + auth follow-ups (owner-dependent)

- Literal GUI window launches unexercised (interactive logins, owner).
- `hax` from WSL needs the kernel bound `--host 0.0.0.0` or WSL mirrored
  networking — **user security-posture decision**.
- `droid` needs Factory auth; `reasonix` needs one interactive `reasonix setup`;
  freebuff/codebuff BYOK needs the mint revived.
- **Status:** BLOCKED on owner for the auth items; H5 covers the rest.

## H7 — Housekeeping

- Archive or delete `feature/cloud-dashboard-mcp-sse-389806464713532918`
  (superseded, features already in main) once retention lapses.
- Install or accept staged configs for: juggler, openchamber, paseo, paradev,
  omnigent, t3code, conductor, openwebui; retarget antigravity-gui installer at
  the real Antigravity `mcp.json`.
- **Size:** S · **Class:** mechanical

---

## Sequencing

```
investigable now:   H2(a), H5, H7
needs decomposition: H1  (strategy first, then 8 batches x one writer)
owner-gated:        H2(b), H3 (payment), H6 (auth), H4 (deferred)
```

**H1 is the only large item.** It must be batched by namespace before any
subagent runs — that decomposition is itself a planning task worth doing first.
