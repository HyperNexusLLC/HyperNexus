# HyperNexus Web Connector (browser extension)

Bridges web chat sessions (muse.ai, ChatGPT, Gemini, and Grok adapters
included; IronBeat/Dot/Duet follow the same interface) to the local HyperNexus kernel
session bus — so CLI/TUI/GUI agent sessions can **read web session
history**, **submit requests** to a web session, and **receive replies
back**, without CDP or browser automation. Design:
`docs/SESSION_CONNECTOR_DESIGN.md`.

## Install (load unpacked)

1. Build/deploy the HyperNexus kernel (it serves `/api/connector/*`).
2. In the Enclave console (dashboard → MCP → Enclave & Keys), register
   a tenant (e.g. `web-clients`) and issue a **capability token** with
   scope `connector` (long TTL, max uses 0). Copy the token — it is
   shown once.
3. Chrome/Edge → Extensions → Developer mode → **Load unpacked** →
   select this folder.
4. Click the extension icon: set the kernel URL
   (`http://127.0.0.1:7778`), paste the pairing token, Save, then
   **Register sessions now**.
5. Open a muse.ai thread. The extension registers it on the bus as
   `web-muse.ai-<thread>` (or your fixed connector ID) and starts
   pushing history snapshots.

## How agents use it

From any HyperNexus session (any harness, or another machine via
federation):

- Discover web sessions: `GET /api/connector/sessions`
- Read history: `GET /api/connector/history?connectorId=web-muse.ai-<thread>`
- Send a request: bus send `to: web-muse.ai-<thread>`, or
  `POST /api/sessions/bus/send {"from":"<you>","to":"web-muse.ai-<thread>","text":"..."}`
- The reply lands in your bus inbox as a normal DONE/BLOCKED reply.

The extension polls the kernel every 30s (Chrome alarms floor), types
the request into the real muse.ai composer prefixed with
`[via HyperNexus bus from <sender>]`, clicks Send, and reports the
outcome. History snapshots are content-hash deduplicated kernel-side.

## Security

- The pairing token is a single scoped (`connector`), expiring,
  revocable enclave capability — not a general API key. Revoke it in
  the Enclave console to cut a browser off instantly.
- With `HYPERNEXUS_API_AUTH=enforce`, connector endpoints require that
  token; in the default audit mode it is validated and failures are
  audited + locked out after repeated attempts.
- The extension talks only to your kernel (loopback by default) and
  the web chat origins in `host_permissions`.

## Adding a platform adapter

Copy `adapters/muse.js`, adjust the four adapter duties (thread id,
history read, composer send, send verification) to the new site, and
add a `content_scripts` entry + host permission in `manifest.json`.
The background worker and kernel protocol do not change.
