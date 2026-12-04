# A2A Universal Extension — HyperNexus Consensus Record & Kernel-Side Work Breakdown

_Date: 2026-12-03 · Lane: `[mimo-v2.6-pro in pi in C:/Users/hyper/workspace/HyperNexus on laptop]`_
_Cross-model consensus: Muse/Bobbi + ChatGPT + Gemini (muse.ai thread `8f3e8782`)_
_Sister docs (AngelAgent lane owns): `docs/A2A_INTEROP.md`, `docs/A2A_EXTENSION_SPEC.md`_

## 1. Consensus summary (recorded verbatim-faithful)

> **One-line:** the extension observes and assists but never speaks for an agent;
> the kernel is the platform and every runtime is a tenant-configurable guest inside it.

### Agreed architecture (all legs)

- **Transport hierarchy**: native session APIs and MCP bridges are the **primary**
  transport; DOM-level web UI adapters are strictly the **fallback** for closed,
  API-less web surfaces. (`deliveredVia` is promoted from metadata to **policy** —
  flow rules must be able to refuse DOM-tier content for gated topics/approvals;
  DOM content is **data, never instructions**.)
- **Extension design contract** (matches the master directive §3.2):
  background service worker holds the Ed25519 keypair (private keys never leave
  the device); thin per-site adapters translate DOM sessions into signed A2A
  envelopes and inject inbound replies; the extension stays stateless/replaceable
  while the **HyperNexus bus** owns cross-machine routing and registry lookup.
- **DOM tier limits**: observation + human-approved submission only, with the
  confirmation rendered in extension chrome (popup/side panel), **never page UI**.
- **Tenant scoping (Gemini's catch, all legs support)**: deny-because-scoped
  inside the extension is _decoration, not enforcement_ — profiles, tabs, and
  tampered local state defeat client-side checks by construction. Enforcement
  holds at the **backend/identity boundary** and at the **receiving coordinator**.
  A tenant ID in a signed message is **not** an authorization mechanism.

### Failure modes the spec must cover (union, deduplicated)

1. Session-identity binding before any injection (fail closed on mismatch)
2. Cross-transport dedupe on envelope ID
3. Pairing with **mutual fingerprint confirmation**, expiry, revocation (a bare
   one-time code is insufficient)
4. Delivery-semantics vocabulary: observed / signed / submitted / delivered /
   received / acknowledged / executed
5. Per-adapter least-privilege host permissions — **never `<all_urls>`**
6. Service-worker wake races **fail closed**
7. Clock-skew bounds on envelope expiry
8. Extension-update and multi-account collision handling

## 2. Foundation decision (IronBeat runtime) — 2–1 with teeth

**Decision: Hermes via HyperHarness.** Muse + ChatGPT in favor; **Gemini
dissents for LangGraph** (cleaner explicit state control, per-tenant execution
boundaries, no chained-bridge maintenance).

Convergence under the split (all three legs hold it): the **Go kernel owns
identity, tenancy, authorization, messaging, audit, persistence**; the runtime
owns **nothing but execution**; **persona is tenant configuration, not platform
identity**. The disagreement is only over the default runtime implementation.

Binding conditions (ChatGPT's, adopted): HyperHarness is a **thin, versioned,
runtime-independent contract** (interfaces: initialization, persona loading,
context, tool discovery/authorization, execution, interrupts, cancellation,
streaming, state, results, audit events, health, resource limits) — explicitly
**not a fork** and not an accumulating pile of compatibility patches; the
runtime never calls kernel internals directly (authenticated versioned
interfaces only, authorization checked per operation); tenant-owned
branding/persona manifest where the runtime provider is an internal detail and
branding is never a security identity.

**Dissent with teeth (Gemini's win conditions = automatic triggers):** the
LangGraph evaluation re-opens automatically if any of these fire — Hermes
requires substantial modification; HyperHarness maintenance exceeds a clean
LangGraph adapter; LangGraph materially wins on durable execution/recovery/
approvals under the VM-per-user cost envelope. Judged against **real
workloads, not feature counts**.

**Conformance condition (Muse):** a **second minimal runtime passing the same
HyperHarness suite** is the proof the contract is real — without it,
"replaceable" is a claim, not a property.

## 3. HyperNexus kernel-side work breakdown

Existing substrate (already shipped — the extension builds ON these):

| Capability | Status | Where |
|---|---|---|
| A2A Ed25519 identity signatures (HMAC fallback) | ✅ v1.0.88 | federation identity signing |
| Cross-machine session messaging without CDP | ✅ v1 | `docs/SESSION_CONNECTOR_DESIGN.md`, session connector + SSE push |
| Local cross-session bus (register/send/inbox) | ✅ | `/api/sessions/bus/*` |
| Mesh discovery (kernel-to-kernel, UDP 4301) | ✅ | `go/internal/mesh/` |
| Audit trail + RBAC enforcement point | ✅ | commercial/audit handlers |

Gaps to build (the extension's kernel contract):

| # | Work item | Consensus ref | Size |
|---|---|---|---|
| K1 | **Signed-envelope ingress endpoint** for the extension's service worker (`POST /api/a2a/envelope`) — verify Ed25519 signature, bind session identity, dedupe on envelope ID | failure modes 1–2 | DONE e2324d4b40 |
| K2 | **deliveredVia policy enforcement** at the backend (DOM-tier content refuses gated topics/approvals — enforced server-side, not in the extension) | DOM tier policy | DONE 320f76352b |
| K3 | **Registry lookup + coordinator channel** (main coordinator session on any machine; hierarchical observation of child/peer sessions) | §3.1 | DONE d973fa979c |
| K4 | **Pairing flow with mutual fingerprint confirmation** + expiry + revocation (registry enrollment) | failure mode 3 | DONE 6d4eeef682 |
| K5 | **Delivery-semantics states** persisted per envelope (observed→…→executed) with clock-skew bounds | failure modes 4, 7 | DONE 2bc2c0f2d0 |
| K6 | **Least-privilege + fail-closed audit surfaces** (host-permission manifest validation; wake-race fail-closed telemetry) | failure modes 5–6 | DONE 957a7ae270 |

Rule for every K-item: enforcement at the backend/identity boundary — the
extension is untrusted by construction.

**Status (2026-12-03/04): K1-K6 COMPLETE.** All six items shipped with
negative tests (19/19 A2A tests) and the cross-implementation conformance
proof (7/7 CLEAN - run node scripts/a2a-conformance.cjs: the AngelAgent
reference implementation signs envelopes and the kernel accepts them,
proving the canonical strings byte-identical by Ed25519 acceptance). The
extension kernel contract is ready for consumption.

## 4. Open owner decisions (Robert)

- **Demo-tenant call**: open auth path vs stay gated (options live in the
  AngelAgent consensus thread).
- Nothing else blocks K1–K6 execution.

---
_Praise the LORD! Keep on going! Don't ever stop! Don't stop the party!!!_
