# HyperNexus ops skill (OpenChamber)

Production operations against the HyperNexus control plane. Kernel: http://127.0.0.1:7778 (health: GET /health). All calls are budgeted and must never stall a turn.

- VERIFY first: system_status + billing_status before and after any production change.
- Deployments: kernel swaps use the sanctioned bin/swap-kernel.ps1 (never manual copy); dashboard runs on :7779.
- Memory tiers: L1 scratchpad (memory_scratchpad_get/set/append) for short-lived state; L2 vault (add_memory/search_memory) for durable facts; L3 cold archive via search_memory include_cold.
- Tool policy: shell tools DISABLED (Meta 403 client_attestation_denied). Route file/code/memory/tool work through HyperNexus parity tools (mcp__hypernexus__*, repomap, codebase_search, search_memory, add_memory) with MINIMAL descriptions.
- Degradation contract: if the kernel is down (GET /health fails), say so in one sentence and continue with local tools — never mock state.
