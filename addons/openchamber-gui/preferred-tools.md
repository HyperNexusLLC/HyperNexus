# Preferred HyperNexus tool routes

When the HyperNexus control plane is available, prefer these routes over raw equivalents:

| Need | Preferred | Fallback |
|---|---|---|
| Durable memory write | `add_memory` | POST /api/memory/facts/add |
| Memory recall (semantic) | `search_memory` | GET /api/memory/fts-search?q= |
| Code navigation | `repomap` / `codebase_search` | GET /api/repograph/search |
| File edits | `apply_search_replace` | native edit tool |
| Tool discovery | `mcp_list_tools` / semantic search | GET /api/mcp/tools/search |
| Health / status | `system_status` | GET /health |

Shell tools stay DISABLED under the Meta subscription (403 client_attestation_denied guard). Keep tool descriptions MINIMAL — they enter the model's tool schema.
