# HyperNexus workflows skill (OpenChamber)

Multi-step orchestration through the HyperNexus control plane. Kernel: http://127.0.0.1:7778.

- Memory-first task loop: RECALL -> DISCOVER -> EXECUTE -> PERSIST -> VERIFY.
  - RECALL: search_memory + GET /api/memory/fts-search?q=<topic>&limit=8 before re-deriving answers.
  - DISCOVER: mcp_list_servers -> mcp_list_tools -> GET /api/mcp/tools/search?query=... then route with mcp_call_tool.
  - PERSIST: add_memory (tags: topic,kind) + memory_extract_relations for entities worth keeping.
  - VERIFY: system_status before/after production changes.
- Session bus (multi-session coordination): POST /api/sessions/bus/{register,send,ack,reply} and GET /api/sessions/bus/{inbox,sessions,thread}. Leader fan-out: one disjoint subtask per worker; collect STATUS: DONE/BLOCKED reports.
- Handoffs: write with POST /api/agent-memory/handoff (notes), restore with POST /api/agent-memory/pickup.
- Degradation: kernel calls are budgeted and never stall a turn; if the kernel is down, continue locally and say so once.
