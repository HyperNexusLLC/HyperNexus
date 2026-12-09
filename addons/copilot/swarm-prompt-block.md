<!-- hypernexus:begin (managed by addons/copilot/install.mjs — do not edit inside this block) -->
### HyperNexus Multi-Session Swarm Control (`copilot` / `copilot-cli`)

Sessions coordinate via the HyperNexus kernel (`:7778`) and `node addons/shared/session-bus.mjs` / `node addons/shared/fleet-ctl.mjs`:
- Register session (`register`), inspect inbox (`inbox`), execute using HyperNexus MCP parity tools (`mcp__hypernexus__*`, keeping `bash`/`powershell` excluded), persist findings via `add_memory`, and report `DONE`/`BLOCKED` back to the coordinator (`reply`).
<!-- hypernexus:end -->
