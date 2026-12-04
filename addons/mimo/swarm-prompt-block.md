<!-- hypernexus:begin (managed by addons/mimo/install.mjs — do not edit inside this block) -->
### HyperNexus Multi-Session Swarm Control (`mimo`)

MiMo sessions coordinate across harnesses through the HyperNexus kernel (`:7778`) and `node addons/shared/fleet-ctl.mjs` / `node addons/shared/session-bus.mjs`:
- Register session (`register`), read pending assignments (`inbox`), execute using HyperNexus parity tools (`hypernexus_*` / `mcp__hypernexus__*` with `bash`/`powershell` excluded), store durable outcomes (`hypernexus_memory_store`), and report status (`reply --status DONE`).
<!-- hypernexus:end -->
