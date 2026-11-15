---
user-invocable: true
name: hn-session
description: "Search imported cross-harness HyperNexus sessions and resume context from Open Interpreter. Trigger on '/skill:hn-session', 'resume session', or 'previous session'."
---

# /skill:hn-session [query] [--limit n]

Session continuity through the HyperNexus kernel:

1. Bootstrap active L1/L2 session context first (`hypernexus MCP session_context` with `action: "get"`).
2. With a query: search archived cross-harness sessions via `hypernexus MCP imported_sessions` (`action: "list"`, `query`, `limit`) and session-scoped L2 memory (`hypernexus MCP memory_fts_search` / `search_memory`); inspect a specific session transcript on demand with `imported_sessions` (`action: "get"`, `id`). With no query: list the most recent imported sessions and session summaries.
3. Surface the 3-5 most relevant prior decisions/gotchas so the current session can continue without reconstruction, and check `hypernexus MCP session_bus` (`action: "inbox"`, `limit: 10`, `exclude_self: true`) when coordinating across sessions.
4. Report the active `goal` and `objective` from `session_context` (or `memory_scratchpad_get`).

If the kernel is down, say continuity is unavailable this turn — do not invent history.
