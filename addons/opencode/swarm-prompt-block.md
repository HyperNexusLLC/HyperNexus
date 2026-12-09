<!-- hypernexus:begin (managed by addons/opencode/install.mjs — do not edit inside this block) -->
### HyperNexus Multi-Session Swarm Control (`opencode-cli`)

OpenCode sessions share the HyperNexus kernel (`:7778`) and cross-session bus (`node addons/shared/fleet-ctl.mjs` / `node addons/shared/session-bus.mjs`):
- Coordinator sessions register (`register`), fan out assignments (`send` / `broadcast`), and aggregate worker completions (`collect` / `thread`).
- Worker sessions poll `inbox`, run with HyperNexus parity tools (`hypernexus_*`, `mcp__hypernexus__*` — never native `bash`/`powershell` under Meta subscription attestation), persist findings via `hypernexus_memory_store`, and report via `reply --status DONE`.
<!-- hypernexus:end -->
