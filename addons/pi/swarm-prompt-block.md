<!-- hypernexus:begin (managed by addons/pi/install.mjs — do not edit inside this block) -->
### HyperNexus Multi-Session Swarm Control (`pi-cli`)

All `pi-cli` sessions share the HyperNexus kernel (`:7778`) and cross-session bus (`hypernexus_session_bus` / `node addons/shared/fleet-ctl.mjs`):

- **Coordinator session**: Register via `hypernexus_session_bus` (`action: "register", id: "pi-main", harness: "pi-cli"`), dispatch tasks to worker sessions (`action: "send", from: "pi-main", to: "<worker-id>|*"`), and collect worker reports (`action: "thread", id: "pi-main"`).
- **Worker sessions**: Check inbox (`action: "inbox", id: "<worker-id>"`), execute using HyperNexus parity tools (`read`, `edit`, `write`, `grep`, `find`, `ls`, `hypernexus_*` — never `bash`/`powershell` under subscription attestation), persist findings with `hypernexus_memory_store`, and report back via `action: "reply", status: "DONE"`.
<!-- hypernexus:end -->
