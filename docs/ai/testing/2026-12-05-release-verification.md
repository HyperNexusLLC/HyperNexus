# Release Verification Testing — v1.0.95 (2026-12-05)

Testing record for the 2026-12-05 memory-layer + tRPC-compat + battery wave.
Every result below was produced by a command run TODAY against the live
v1.0.95 binary (swapped via `bin/swap-kernel.ps1`, clean each time).

## Layer 1 — Contract tests

**tRPC compat surface** — `go test ./internal/httpapi/ -run TestGetCompatRoute`:

- `TestGetCompatRouteLocalEquivalents` — pinned route mappings for every
  procedure with a Go REST handler (now incl. round-four: autoDev.*,
  policy.getRules/updateRules, agent.chat, agent.getSwarmTranscript,
  swarm.startSwarm, director.chat) + the pinned **unsupported set**
  (council.runSession, agent.swarmEvents, healer.subscribe, policy.lockdown/
  unlock, prompts.*, getTaskStatus, indexingStatus — no Go surface, honest
  states client-side).
- `TestGetCompatRouteForwardsSearchFilters` — input→query-string forwarding
  for `audit.query` (level/agentId/action/limit) and `mcp.getToolSchema`
  (name/serverName); empty input keeps the bare route. Locks the recurring
  "handler reads r.URL.Query() only" bug class.

**Memory ranking** — `go test ./internal/memorystore/ -run TestTurnEchoRankPenalty`:

- Identical content with different tags asserts the curated record ranks
  first AND the harvested turn echo stays recallable (demotion, not deletion).
- `isTurnEchoTags` false-positive/negative checks.

**A2A conformance** — `node scripts/a2a-conformance.cjs`: **7/7 CLEAN**,
re-run against the v1.0.95 binary (AngelAgent reference-implementation
envelopes accepted; tampered/wrong-key/replay rejected 403/403/409).

## Layer 2 — Suite batteries (2026-12-05)

| Battery | Command | Result |
|---|---|---|
| Go full suite | `cd go && go test ./...` | **46/46 packages ok** (after every change) |
| Go vet (full module) | `go vet ./...` | **clean, zero findings** |
| Frontend unit (vitest) | `node node_modules/vitest/vitest.mjs run --root apps/web` | **162/162** |
| Dashboard smoke (live pair) | `node scripts/dashboard-smoke.cjs` | **102/102 routes** |
| Release gate | `node scripts/check_release_gate.mjs` | **all checks passed** |
| pi extension battery | `node addons/pi/bin/test-pi-ext.mjs` | **12/12** |
| Addon harness sweep | all `addons/*/bin/test-*.mjs` | **42/43** (codex-cli = other lane's in-flight migration) |
| Reasonix battery | `node addons/reasonix/bin/test-reasonix-ext.mjs` | **13/13** (6→13 full-surface) |
| GUI batteries (×3) | `test-*-gui-ext.mjs` | **13/13 each** |

## Layer 3 — Operational / performance verification

| Scenario | Result |
|---|---|
| Memory write latency (post-embed-queue) | `POST /api/memory/add` **12–80ms** steady-state (was ~1.1s avg / 63.7s max); `GET /api/memory/list` **83ms** (was 816ms avg) |
| Semantic search through priority lane | verified live (relevant hits incl. content-matched facts) |
| Curated-over-echoes ranking (live) | turn echoes sank to positions 7–8 under curated results |
| tRPC round-four (live via `/trpc/`) | `autoDev.getLoops`, `policy.getRules`, `agent.getSwarmTranscript` return honest data (was -32601); `audit.query?input={level:error,limit:2}` filters; `mcp.getToolSchema` answers over GET (was 405) |
| Kernel swaps | 4× via the sanctioned swap script — lock, kill, byte-verify, start: clean every time |
| 5-minute soak | all services 200 at every checkpoint, **zero** supervisor incidents |

## Gaps and known limits (honest)

- **TS workspace LSP diagnostics unconfirmed**: pi-lens language servers
  stayed down this window ("ready=0/5"). Non-LSP runners confirmed **62
  files clean, 0 findings**; the remainder is unconfirmed — NOT clean.
  Complete it in a fresh pi window (which also loads the fixed
  `hypernexus_memory_list` extension — PI RESTART REQUIRED for that fix).
- **codex-cli battery red**: the codex-cli lane's uncommitted `install.mjs`
  rewrite (151+/76-) dropped the `env_key = "META_API_KEY"` line their test
  asserts. In-flight, hands off.
- **Reasonix deep-suite T1/T9** (owner): needs a real Reasonix install to
  reconcile the `runtime.tools` host contract + home wiring.
- **nexus-extension postinstall** fails via corepack TLS (old corepack shim
  downloading pnpm 9.15.1) — script itself is fine; rides the node/PATH item.
- **node_modules vitest link** can be pruned by foreign `pnpm install` runs;
  documented invocation works via the root link (`node
  node_modules/vitest/vitest.mjs run --root apps/web`).

## Re-run instructions

```bash
cd go && go vet ./... && go test ./...
node node_modules/vitest/vitest.mjs run --root apps/web
node scripts/dashboard-smoke.cjs
node scripts/a2a-conformance.cjs
node addons/pi/bin/test-pi-ext.mjs
node addons/reasonix/bin/test-reasonix-ext.mjs
node scripts/check_release_gate.mjs   # allow ~5 minutes
```
