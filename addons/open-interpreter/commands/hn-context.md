---
user-invocable: true
name: hn-context
description: "Build a compact context block from HyperNexus L2 memory for the current task from Open Interpreter. Trigger on '/skill:hn-context' or 'task context'."
---

# /skill:hn-context [topic]

Assemble task context from persistent memory (this is a recall aid, not a report):

1. Fast path first: `hypernexus MCP session_context` (`action: "get"`, `goal: "<topic>"`) and `hypernexus MCP memory_fts_search` (`query: "<topic>"`, `limit: 8`, ~15ms; HTTP `/api/memory/fts-search?q=<topic>&limit=8`); fall back to `hypernexus MCP search_memory` for deeper semantic recall or `tool_context` (`toolName`) for JIT symbol/usage context.
2. Include scratchpad keys `goal`, `objective`, `persona`, `human` (`hypernexus MCP memory_scratchpad_get`).
3. Emit a compact block: prior decisions, gotchas, active goal, open threads — each with its memory id so the user can prune with `/skill:hn-purge` or deduplicate with `memory_maintenance`.

Keep the output under ~30 lines. If nothing matches, say so instead of padding.
