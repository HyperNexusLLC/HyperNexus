<!-- hypernexus:begin (managed by addons/codex-cli/install.mjs — do not edit inside this block) -->
### HyperNexus Multi-Session Swarm Control (`codex-cli`)

Codex CLI sessions coordinate across harnesses via `node addons/shared/fleet-ctl.mjs` and `node addons/shared/session-bus.mjs` backed by the HyperNexus kernel (`:7778`):
- Register session (`register`), read inbox (`inbox`), execute via HyperNexus MCP parity tools (`mcp__hypernexus__*`, keeping shell tools disabled), persist discoveries (`add_memory`), and report completion (`reply --status DONE`).
<!-- hypernexus:end -->
