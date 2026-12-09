# Go Kernel HTTP API — Surface Guide

> **Rewritten 2026-12-01 (v1.0.89)** to the *current* architecture. The previous
> version of this file described the era when the Go layer was an experimental
> sidecar proxying to a Node primary — that relationship is now **inverted**:
> the Go kernel is the single authoritative control plane.
> **Context**: The `go/` workspace is an experimental sidecar and coexistence lane designed for operator visibility and read-parity. It currently runs alongside the primary Node.js control plane (`tormentnexusd`).

## Architecture (current)

```
Go kernel  :7778   — authoritative: HTTP REST API + /trpc/* compat + MCP
Next.js    :7779   — observation deck (renders via /api/go/* proxy to the kernel)
Trace arm  :7781   — optional causal-chain service (scripts/trace-arm.cjs)
```

- The **Go kernel owns everything**: memory, MCP routing, skills, billing,
  sessions, replay, symbols, squads, policies, audits. There is no Node
  control plane anymore.
- The **dashboard is read-only-ish UI** that calls the kernel through the
  `/api/go/` proxy. Unreachable kernel → error states, never mocked data.
- **tRPC compat** (`/trpc/<procedure>`) exists so older clients keep working:
  `getCompatRoute` (in `go/internal/httpapi/trpc_handler.go`) maps each
  procedure to a REST route and dispatches in-process. Procedures with no
  local equivalent return an explicit *"not supported natively"* error —
  honest unavailability, never a fake response. The maintenance tool
  `scripts/trpc-demo-triage.cjs` reports which frontend procedures are wired.

## Route behavior classes
* **`/api/runtime/locks`**: Scans the `.tormentnexus` directory for active `tormentnexus-go` and Node.js lock files.
* **`/api/config/status`**: Natively reads and parses `mcp.jsonc` and reports parsing success or failure.
* **`/api/runtime/status`**: Aggregates native SQLite counts (`mcp_servers`, `tools`, `bookmarks`) and merges them with config health.
* **`/api/mesh/peers`**: Queries the local peer table (if implemented) or broadcasts standard UDP discovery packets.

## 2. Bridge-Only Passthroughs (tRPC Wrappers)
These endpoints exist to maintain API parity for clients connecting to the Go sidecar on port `4300`, but they strictly proxy to the upstream Node.js TRPC control plane (default `3000` or defined in `.tormentnexus_startup_marker`). If the Node process is offline, these routes will return `503 Service Unavailable`.

1. **Native** — implemented directly in Go against local state
   (SQLite, config files, memory stores). Examples: `/health`, `/api/index`,
   `/api/memory/*`, `/api/replay/*`, `/api/skills/*`, `/api/symbols/*`,
   `/api/native/healer/*`.
2. **Bridge-first with honest fallback** — some surfaces still attempt an
   upstream call first (legacy shape, e.g. `/api/context/*`, `/api/policies/*`)
   and fall back to local behavior or an explicit *"upstream unavailable"*
   payload when it fails. The fallback reason is included in the response
   (`bridge.fallback`, `bridge.reason`) so callers can tell which path ran.
3. **Compat-only** — exists purely as a tRPC alias for a native route.

## Conventions for new kernel routes

- Register in `go/internal/httpapi/server.go` (both `mux.HandleFunc` and the
  route table used by `/api/index`).
- Mutations require `X-API-Key`; reads are open on loopback (CORS is
  loopback-only by policy).
- Responses are `{"success": bool, "data": ...}`; the tRPC bridge **unwraps
  `data`** before handing results to tRPC clients. Bare JSON values (e.g.
  `/api/native/healer/vault/count` returning a number) pass through unchanged.
- Every failure must be observable: errors as errors, empty as a truthful
  empty with guidance. Never render a failed backend as a healthy empty state.

## Related docs

- `docs/ARCHITECTURE.md` — full system architecture
- `docs/API_ENDPOINTS.md` — endpoint catalog
- `docs/ai/planning/SUBAGENT_PLAN.md` — tRPC compat census and history
### Multi-Agent Council
* **`/api/council/rotation/*`**: Proxies room management, plan-mode execution, and round-robin turn advancing.
* **`/api/swarm/*`**: Proxies debate, consensus voting, and subagent spawning controls.
* **`/api/autodev/start-loop`**: Proxies autonomous coding execution.

## 3. Implementation Rules for New Go Routes
If you are extending the Go sidecar, you must adhere to the **Stabilization-First** architectural rule:
1. **Reads**: Try to implement natively (Truthful Local Fallback) if the data is safely readable via SQLite or static files without complex serialization logic.
2. **Writes/Execution**: ALWAYS implement as a Bridge-Only Passthrough to the Node control plane unless specifically migrating ownership of a daemon layer (e.g., `tormentnexusingest`). Do not duplicate execution logic in Go while the Node daemon still owns it.
