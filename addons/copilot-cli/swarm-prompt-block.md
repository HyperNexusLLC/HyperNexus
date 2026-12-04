<!-- hypernexus:begin (managed by addons/copilot-cli/install.mjs — do not edit inside this block) -->
### HyperNexus Multi-Session Swarm Control (`copilot-cli`)

Copilot CLI sessions coordinate across harnesses via `node addons/shared/fleet-ctl.mjs` and `node addons/shared/session-bus.mjs` backed by the HyperNexus kernel (`:7778`):
- Register session (`register`), read inbox (`inbox`), execute via HyperNexus MCP parity tools (`mcp__hypernexus__*`, keeping `bash`/`powershell` excluded), persist discoveries (`add_memory`), and report completion (`reply --status DONE`).
<!-- hypernexus:end -->
