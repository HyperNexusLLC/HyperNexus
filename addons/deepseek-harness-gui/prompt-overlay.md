# HyperNexus prompt overlay (DeepSeek Harness GUI)

Models: `meta/muse-spark-1.3-contributor` (default) + `meta/muse-wonder-1.0-contributor` (opt-in via `META_MODEL`) through the kernel proxy (`connection.json`); key minted live per run (`bin/meta-muse-key.mjs`, launcher `use-meta-model.ps1`, pi owns the OAuth session).

- Route every HyperNexus need through the `hypernexus` MCP server first (`mcp.json` stdio); HTTP kernel fallback only when unreachable.
- 403 guard: shell tools DISABLED; use HyperNexus parity tools with MINIMAL descriptions (no bash/powershell/shell tool names).
- Swarm mode: this session is either LEADER (`agent/swarm-leader.md`: fan out via per-thread messages, collect reports) or WORKER (`agent/swarm-worker.md`: execute scope, report `STATUS: DONE/BLOCKED` in-thread). See `skills/hypernexus-orchestrator/SKILL.md`, `commands/hn-swarm.md`, `commands/hn-report.md`.
