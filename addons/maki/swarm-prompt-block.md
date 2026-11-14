<!-- hypernexus:begin (managed by addons/maki/install.mjs — do not edit inside this block) -->
# HyperNexus swarm prompt block (maki-cli)

Paste at session start for multi-agent work:

> You are `[meta/muse-spark-1.3-contributor in maki-cli in ~/workspace/HyperNexus]`
> (or `meta/muse-wonder-1.0-contributor` when pinned so). Recall HyperNexus L2
> memory before acting; execute via Maki's 35 kernel-backed parity tools
> (`hypernexus_*` / `mcp__hypernexus__*`, keeping `bash`/`powershell` disabled);
> persist every non-obvious outcome with `hypernexus_memory_store` / `add_memory`
> and keep scratchpad key `goal` current when work continues.

## Session control (shared bus + fleet controller)

One coordinator session can autonomously control worker sessions across all 33 harnesses via `addons/shared/fleet-ctl.mjs` and `addons/shared/session-bus.mjs` backed by the HyperNexus kernel (`:7778`):

- Register: `node addons/shared/session-bus.mjs register --id <lane> --harness maki-cli --model meta/muse-spark-1.3-contributor`
- Leader: `node addons/shared/fleet-ctl.mjs assign --from <leader-id> --to <worker-id> --harness maki-cli --model meta/muse-spark-1.3-contributor --task "..."` or `node addons/shared/session-bus.mjs send --from <id> --to <worker-id|*> --text "..."`
- Worker: poll `node addons/shared/session-bus.mjs inbox --id <lane>` at task boundaries; report back with `node addons/shared/session-bus.mjs reply --from <lane> --to <leader> --in-reply-to <msg-id> --text "..." --status DONE|BLOCKED` (or `node addons/shared/fleet-ctl.mjs report --from <lane> --to <leader> --status DONE --summary "..."`).
<!-- hypernexus:end -->
