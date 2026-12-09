# Session Connector & Cross-Machine Session Messaging — Design

Status: v1 implemented 2026-11-16 (kernel v1.0.88+). Owner request: let
external agents (Muse in any harness, IronBeat, GrokBot, Dot, Duet, and
future agents) read web-client session history, submit requests to web
sessions, and coordinate CLI/TUI/GUI sessions — with web sessions able
to answer back — without requiring CDP or browser control. Plus secure
session-to-session messaging between different machines and platforms.

## Prior art in this repo (what we extend, not replace)

- `addons/shared/session-bus.mjs` + kernel `/api/sessions/bus/*`
  (`go/internal/httpapi/session_bus_handlers.go`): the local
  cross-session bus. Records live in the scratchpad store as
  `bus:reg:<id>`, `bus:msg:<id>`, `bus:out:<id>`; clients exist for
  every harness (pi, codex, hax, claude-code, muse, swarm).
- `addons/shared/cdp-bridge.mjs` + `bin/cdp.mjs`: Edge-CDP web lane
  coordination (muse.ai/Gemini/ChatGPT). Powerful but brittle (DOM
  selectors, debug-port Edge, per-provider markup) — exactly what this
  design retires as the primary path. CDP stays as a fallback adapter.
- `apps/nexus-extension` (MCP-SuperAssistant lineage): brings MCP tools
  INTO web chats. This design is the complementary direction: bringing
  web chats INTO the session bus.
- `go/internal/enclave` (VRL-1 vault): tenants, hash-only API keys,
  capability tokens (scope/expiry/max-use), envelope-encrypted secrets,
  fail-closed lockout, audit log. This is the trust layer below.

## Architecture

```
                ┌─────────────────────── HyperNexus Kernel (:7778) ───────────────────────┐
                │  Session Bus (scratchpad records)                                        │
                │    bus:reg / bus:msg / bus:out                                           │
                │      ▲            ▲                 ▲                 ▲                    │
 CLI/TUI/GUI ───┤  /api/sessions/bus/* (existing clients: every harness addon)            │
 sessions       │                                                                          │
                │  Web Connector Registry                    Federation Relay              │
 Web clients ───┤  /api/connector/*                    /api/federation/*                   │
 (browser ext)  │    register/heartbeat/poll/report/        peers (enclave tokens,         │
                │    history                                HMAC-signed envelopes)         │
                └──────┬──────────────────────────────────────────┬────────────────────────┘
                       │ HTTPS (loopback or LAN)                  │ HTTPS + Bearer capability
              Browser extension                            Peer HyperNexus kernels
              (muse.ai, ChatGPT, Gemini,                   (other machines/platforms;
               Grok, IronBeat web, ...)                     same protocol everywhere)
```

### 1. Web Connector (browser side)

A Manifest V3 browser extension (`apps/web-connector-extension/`,
no build step, load-unpacked) with three parts:

- **Platform adapters** (content scripts): one per web client
  (muse.ai first; ChatGPT, Gemini, Grok, IronBeat-web follow the same
  interface). An adapter knows how to (a) detect the active thread,
  (b) read visible messages (role + text), (c) type a message and send
  it via the real composer, (d) observe new messages. The mechanics are
  the ones proven by the CDP lanes (native value setter / real input
  events + Send button), minus CDP.
- **Background service worker**: owns the kernel connection. Registers
  the web session on the bus (`transport: "web-connector"`), heartbeats,
  polls the kernel for requests addressed to this web session, executes
  them through the adapter, reports results back as bus replies, and
  periodically pushes history snapshots (deduplicated by content hash).
- **Popup**: kernel base URL, pairing capability token, connector id,
  enable/disable, connection status. Pairing token is an enclave
  capability (`scope: connector`) issued from the Enclave console;
  stored only in `chrome.storage.local`.

Kernel surface (`/api/connector/*`):

| Endpoint | Purpose |
|---|---|
| `POST /api/connector/register` | Register/refresh a web session on the bus |
| `POST /api/connector/heartbeat` | Liveness (drives "online" state) |
| `GET /api/connector/poll?connectorId=` | Fetch + mark-delivered requests queued for this web session |
| `POST /api/connector/report` | Report a request result → bus reply to the requester |
| `POST /api/connector/history` | Ingest a history snapshot (hash-deduped) into bus thread + memory |
| `GET /api/connector/sessions` | List known web sessions (for CLI discovery) |

Any bus participant submits a request to a web session with the
existing bus send (`to: <webSessionId>`, `kind: "request"`); the reply
arrives as a normal bus reply in the requester's inbox. No agent needs
to know a browser is involved.

### 2. Cross-machine federation (`/api/federation/*`)

Secure session-to-session messaging between kernels on different
machines/platforms. Trust model reuses the enclave:

- A peer is admitted by issuing it an enclave **capability token**
  (scope `federation`, tenant = the peer machine) on the receiving
  kernel, and storing that token as an **enclave secret** on the
  sending kernel (tenant `federation`, name = peer name). Tokens never
  exist in config files in plaintext.
- **Envelope**: `{id, from, to, text, ts, nonce, sig}` where
  `sig = HMAC-SHA256(token, id|from|to|ts|nonce|text)`. The receiver
  validates the capability (scope/expiry/uses), verifies the HMAC in
  constant time, enforces a 5-minute timestamp window, and deduplicates
  by envelope id (`fed:seen:<id>` in the scratchpad). Failures count
  toward the enclave lockout.
- **Receive** mirrors the message into the local bus as
  `bus:msg` with `from: "<session>@<peer>"`, so every local client
  (CLI, TUI, GUI, web connector) reads it through the existing inbox
  with zero changes. Replies addressed `to: "<session>@<peer>"` are
  relayed back by `POST /api/federation/send` (or automatically when
  bus send sees an `@peer` suffix — v1.1).
- Peer registry: `POST /api/federation/peers` (name, baseUrl,
  secretName), `GET /api/federation/peers`, stored as bus-style records
  (`fed:peer:<name>`); status surface `GET /api/federation/status`.

This runs over plain HTTPS between kernels; platform differences
(Windows/Linux/macOS, CLI vs GUI) disappear because every participant
speaks the same bus records.

### 3. Security posture

- Loopback-first: connector + federation endpoints ride the kernel's
  existing auth middleware. In audit mode (default) presented
  credentials are validated and failures audited; set
  `HYPERNEXUS_API_AUTH=enforce` to require them.
- History ingest is hash-deduped and stored as memory + bus thread
  records; web sessions can be revoked by revoking their capability.
- The extension never gets kernel credentials beyond its single
  scoped, expiring, revocable capability token.

## Rollout

- **v1 (this build)**: design, kernel connector + federation surfaces
  with tests, muse.ai extension adapter, loopback end-to-end proof
  (CLI → bus → extension → muse.ai → reply, simulated adapter test +
  live kernel probes; two-kernel federation loop on loopback ports).
- **v1.1**: bus send auto-relay for `@peer` addresses — **done**
  (a bus send to `session@peer` is delivered by federation instead of
  stored locally; unknown suffixes keep local behavior). Remaining:
  IronBeat/Dot/Duet harness registrations as they appear; SSE push
  instead of poll.
- **v1.1 (adapters)**: ChatGPT, Gemini, and Grok content-script
  adapters shipped alongside muse.ai (`apps/web-connector-extension/
  adapters/`), all implementing the fixed adapter interface; their send
  mechanics were verified against the live sites during the CDP
  coordination lanes and report BLOCKED with a reason when the UI
  state prevents submission.
- **v1.1 (push)**: `GET /api/connector/stream` — SSE push of directed
  requests (2s server-side check, 25s heartbeat, ack-on-emit, same
  directed-only rule as poll). The extension streams per session and
  keeps the 30s poll as fallback; kernel-side acking makes the overlap
  a no-op. Live-verified with a streamed request probe.
- **v1.1 (signing)**: Ed25519 kernel identity — private seed held only
  in the enclave vault (`federation` tenant), public key published at
  `GET /api/federation/identity`. Senders sign envelopes with the
  identity when available (HMAC remains the fallback). A receiver that
  registers a peer's public key (`publicKey` on peer registration,
  keyed by the tenant id the peer's capabilities carry) **requires**
  Ed25519 from that peer; wrong-key and downgrade attempts are
  rejected. Unit-tested (identity stability, downgrade rejection,
  wrong-key rejection) and live-verified (stable identity endpoint).
- **Later**: Ed25519 per-session signing keys (upgrade from HMAC
  shared-token), mDNS peer discovery, E2E payload encryption for
  non-loopback federation (envelope already carries everything needed).
