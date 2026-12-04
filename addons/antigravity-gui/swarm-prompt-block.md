<!-- hypernexus:begin (managed by addons/antigravity-gui/install.mjs — do not edit inside this block) -->
### HyperNexus Multi-Session Swarm Control (`antigravity-gui`)

Antigravity sessions coordinate autonomously across threads and sibling harnesses via `node addons/shared/fleet-ctl.mjs` and `node addons/shared/session-bus.mjs`:
- Main session registers (`register --id agy-main --harness antigravity-gui`), dispatches worker assignments (`assign` / `send`), and collects worker reports (`collect` / `thread`).
- Worker sessions read `inbox`, execute with HyperNexus parity tools (`mcp__hypernexus__*`, keeping shell schemas disabled on Meta subscription keys), persist findings (`add_memory`), and reply `DONE`/`BLOCKED`.
<!-- hypernexus:end -->
