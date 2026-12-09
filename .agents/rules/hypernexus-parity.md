---
trigger: always_on
description: HyperNexus parity tool routing, L2 memory discipline, and multi-session swarm coordination for Antigravity
---

# HyperNexus Antigravity Parity & Control Plane Rule

- **Discipline loop**: `RECALL -> DISCOVER -> EXECUTE -> PERSIST -> VERIFY` against the local HyperNexus Go kernel (`http://127.0.0.1:7778` and MCP server `hypernexus`).
- **Meta subscription attestation guard**: When running `meta/muse-wonder-1.0-contributor` or `meta/muse-spark-1.3-contributor`, keep native shell tool schemas (`bash`, `powershell`) disabled and route file/code/memory/tool execution through HyperNexus internal parity tools (`mcp__hypernexus__*`, `apply_search_replace`, `repomap`, `codebase_search`, `search_memory`, `add_memory`) with minimal descriptions.
- **Autonomous multi-session control**: Coordinate worker sessions across Antigravity and sibling harnesses via `node addons/shared/fleet-ctl.mjs` and `node addons/shared/session-bus.mjs`.
