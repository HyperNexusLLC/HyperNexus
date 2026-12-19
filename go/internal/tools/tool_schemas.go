package tools

// ToolSchema is a JSON Schema fragment for a tool's arguments (MCP inputSchema).
type ToolSchema map[string]any

// ToolMeta describes a native tool for MCP tools/list.
type ToolMeta struct {
	Name        string
	Description string
	Schema      ToolSchema
}

func obj(props map[string]any, required ...string) ToolSchema {
	s := ToolSchema{
		"type":       "object",
		"properties": props,
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func str(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func integer(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

func number(desc string) map[string]any {
	return map[string]any{"type": "number", "description": desc}
}

func boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func strArray(desc string) map[string]any {
	return map[string]any{
		"type":        "array",
		"description": desc,
		"items":       map[string]any{"type": "string"},
	}
}

// NativeToolMeta returns the MCP description + inputSchema for a registered tool.
func NativeToolMeta(name string) (ToolMeta, bool) {
	meta, ok := nativeToolCatalog[name]
	return meta, ok
}

// NativeToolMetas returns the full catalog of native tool schemas.
func NativeToolMetas() []ToolMeta {
	out := make([]ToolMeta, 0, len(nativeToolCatalog))
	for _, m := range nativeToolCatalog {
		out = append(out, m)
	}
	return out
}

var nativeToolCatalog = map[string]ToolMeta{
	"echo": {
		Name:        "echo",
		Description: "Echo back a message",
		Schema:      obj(map[string]any{"message": str("Text to echo")}, "message"),
	},
	"hello_world": {
		Name:        "hello_world",
		Description: "Return a greeting message",
		Schema:      obj(map[string]any{"name": str("Name to greet (default World)")}),
	},
	"codebase_search": {
		Name:        "codebase_search",
		Description: "Search codebase symbols, definitions, or references via the repo graph",
		Schema: obj(map[string]any{
			"query": str("Search term or symbol name"),
			"mode":  str("symbols | definitions | references (default symbols)"),
			"limit": integer("Max results (default 20)"),
		}, "query"),
	},
	"codebase_outline": {
		Name:        "codebase_outline",
		Description: "Outline symbols defined in a file or detail a specific symbol",
		Schema: obj(map[string]any{
			"filePath":   str("Path to source file"),
			"symbolName": str("Symbol name to outline"),
		}),
	},
	"add_memory": {
		Name:        "add_memory",
		Description: "Store a structured memory in the L2 vector vault",
		Schema: obj(map[string]any{
			"title":      str("Optional short memory title"),
			"content":    str("Memory content (required)"),
			"tags":       str("Comma-separated tags"),
			"category":   str("Category (default general)"),
			"importance": number("Importance 0-1 (default 0.5)"),
			"session_id": str("Session identifier"),
		}, "content"),
	},
	"search_memory": {
		Name:        "search_memory",
		Description: "Search L2 vault memories by keyword with optional tag/category filters",
		Schema: obj(map[string]any{
			"query":        str("Search query (empty returns recent)"),
			"tag":          str("Filter by tag substring"),
			"category":     str("Filter by category"),
			"limit":        integer("Max results (default 20)"),
			"offset":       integer("Result offset"),
			"include_cold": boolean("Include L3 cold-archive hits"),
			"max_chars":    integer("Max preview chars per memory (default 500)"),
		}),
	},
	"memory_fts_search": {
		Name:        "memory_fts_search",
		Description: "Fast BM25 FTS5 full-text search across L2/L3 memories returning structured JSON",
		Schema: obj(map[string]any{
			"query":        str("Search query (identifiers, versions, phrases, AND/OR/NOT)"),
			"limit":        integer("Max results (default 20)"),
			"offset":       integer("Result offset"),
			"include_cold": boolean("Include L3 cold archive"),
		}, "query"),
	},
	"repograph_search": {
		Name:        "repograph_search",
		Description: "Search codebase AST symbols via RepoGraph",
		Schema: obj(map[string]any{
			"query": str("Symbol name or search query"),
			"limit": integer("Max results (default 20)"),
		}, "query"),
	},
	"repograph_find_references": {
		Name:        "repograph_find_references",
		Description: "Find AST and import references to a symbol across the codebase",
		Schema: obj(map[string]any{
			"symbol": str("Symbol name to find references for"),
			"limit":  integer("Max references (default 50)"),
		}, "symbol"),
	},
	"repograph_definitions": {
		Name:        "repograph_definitions",
		Description: "Find exact AST symbol definitions in the codebase",
		Schema: obj(map[string]any{
			"symbol": str("Symbol name"),
		}, "symbol"),
	},
	"repograph_stats": {
		Name:        "repograph_stats",
		Description: "Return RepoGraph node, edge, and file counts",
		Schema:      obj(map[string]any{}),
	},
	"session_bus": {
		Name:        "session_bus",
		Description: "Cross-session coordination bus: register, sessions, send, inbox, reply, ack, or thread",
		Schema: obj(map[string]any{
			"action":       str("register | sessions | send | inbox | reply | ack | thread"),
			"id":           str("Session ID (for register, inbox, ack, thread)"),
			"harness":      str("Harness name (for register)"),
			"thread":       str("Optional thread label (for register)"),
			"transport":    str("Transport kind (default bus)"),
			"from":         str("Sender session ID (for send, reply)"),
			"to":           str("Recipient session ID or * (for send, reply)"),
			"text":         str("Message or reply body (for send, reply)"),
			"in_reply_to":  str("Message ID being acknowledged (for reply)"),
			"status":       str("DONE | BLOCKED | INFO (for reply, default INFO)"),
			"msg":          str("Message ID to acknowledge (for ack)"),
			"all":          boolean("Acknowledge all pending messages (for ack)"),
			"limit":        integer("Max messages or entries to return (for inbox, thread)"),
			"since":        str("Filter since ms timestamp, RFC3339, or duration like 1h/24h"),
			"exclude_self": boolean("Exclude messages sent by id itself (for inbox, ack)"),
		}, "action"),
	},
	"harness_doctor": {
		Name:        "harness_doctor",
		Description: "Inspect 39-harness / 33-matrix readiness from the HyperNexus kernel",
		Schema: obj(map[string]any{
			"harness": str("Optional harness ID filter"),
		}),
	},
	"session_context": {
		Name:        "session_context",
		Description: "Get L1/L2 session bootstrap context or set active goal and objective",
		Schema: obj(map[string]any{
			"action":    str("get (default) | set"),
			"goal":      str("Active session goal (optional hint for get, saved on set)"),
			"objective": str("Current objective (optional hint for get, saved on set)"),
		}),
	},
	"server_health_check": {
		Name:        "server_health_check",
		Description: "Check health metadata (status, crash count, attempts) for one MCP server by uuid or config key",
		Schema: obj(map[string]any{
			"serverUuid": str("Server UUID or config key, e.g. opencode"),
		}, "serverUuid"),
	},
	"skills_summary": {
		Name:        "skills_summary",
		Description: "List local skill folders with progressive-disclosure metadata (id, name, folder)",
		Schema: obj(map[string]any{
			"query": str("Optional substring filter"),
		}),
	},
	"skills_read": {
		Name:        "skills_read",
		Description: "Read a skill's full content by name",
		Schema: obj(map[string]any{
			"name": str("Skill name, e.g. hn-status"),
		}, "name"),
	},
	"audit_query": {
		Name:        "audit_query",
		Description: "Query the local file-backed audit log by action, agent, or level",
		Schema: obj(map[string]any{
			"action":  str("Action filter, e.g. EXECUTE_TOOL"),
			"agentId": str("Agent/user filter"),
			"level":   str("Level/result filter, e.g. SUCCESS"),
			"limit":   integer("Max entries (default 100)"),
		}),
	},
	"connector_sessions": {
		Name:        "connector_sessions",
		Description: "List web-client sessions connected through the Web Connector extension (muse.ai/ChatGPT/Gemini/Grok), with online state",
		Schema:      obj(map[string]any{}),
	},
	"federation_status": {
		Name:        "federation_status",
		Description: "Cross-machine federation status: registered peer count and envelopes seen by this kernel",
		Schema:      obj(map[string]any{}),
	},
	"enclave_status": {
		Name:        "enclave_status",
		Description: "Secure enclave (VRL-1 radial secret vault) status: tenant/ring counts, active keys, secrets, capabilities, locked sources",
		Schema:      obj(map[string]any{}),
	},
	"enclave_audit": {
		Name:        "enclave_audit",
		Description: "Recent enclave audit entries (key issuance/revocation, secret access, auth rejections, lockouts)",
		Schema: obj(map[string]any{
			"limit": integer("Max entries (default 100)"),
		}),
	},
	"workflow_list": {
		Name:        "workflow_list",
		Description: "List workflow definitions from the local workflow engine",
		Schema:      obj(map[string]any{}),
	},
	"workflow_executions": {
		Name:        "workflow_executions",
		Description: "List recent workflow executions (may be unavailable when the workflow engine is not initialized)",
		Schema:      obj(map[string]any{}),
	},
	"workflow_start": {
		Name:        "workflow_start",
		Description: "Start a workflow run by workflow id (runs in the background in the kernel)",
		Schema: obj(map[string]any{
			"workflowId": str("Workflow ID to start, e.g. full-build"),
		}, "workflowId"),
	},
	"tool_context": {
		Name:        "tool_context",
		Description: "Fetch JIT RepoGraph symbol paths and L2 usage context for a tool",
		Schema: obj(map[string]any{
			"toolName":      str("Target tool or symbol name"),
			"activeGoal":    str("Optional active goal context"),
			"lastObjective": str("Optional last objective context"),
		}, "toolName"),
	},
	"memory_maintenance": {
		Name:        "memory_maintenance",
		Description: "Run lossless memory deduplication/compaction and L2/L3 consolidation",
		Schema: obj(map[string]any{
			"prune_noise": boolean("Prune pure zero-info hook/telemetry noise (default true)"),
		}),
	},
	"observability_summary": {
		Name:        "observability_summary",
		Description: "Return kernel health, memory/RepoGraph counts, cache hit-rates, and route latencies",
		Schema:      obj(map[string]any{}),
	},
	"imported_sessions": {
		Name:        "imported_sessions",
		Description: "List, search, inspect, or scan cross-harness imported sessions and transcripts",
		Schema: obj(map[string]any{
			"action":      str("list (default) | get | stats | docs | scan"),
			"id":          str("Imported session ID (required for action=get)"),
			"query":       str("Optional search query filter (for action=list)"),
			"source_tool": str("Optional harness/tool filter, e.g. antigravity, claude-code, pi, codex"),
			"limit":       integer("Max sessions to return (default 20, for action=list)"),
		}),
	},
	"hypernexus_session_search": {
		Name:        "hypernexus_session_search",
		Description: "Search the imported-session archive by query, ranked title > excerpt > tags/source > transcript; empty query lists recent sessions",
		Schema: obj(map[string]any{
			"query":  str("Search query (empty returns recent sessions)"),
			"limit":  integer("Max results (default 5, max 100)"),
			"offset": integer("Result offset"),
		}),
	},
	"hypernexus_execute_command": {
		Name:        "hypernexus_execute_command",
		Description: "Execute a command through the platform shell (powershell on Windows, sh elsewhere) and return exit code plus capped stdout/stderr",
		Schema: obj(map[string]any{
			"command":        str("Command to run"),
			"timeoutSeconds": integer("Timeout in seconds (default 60, max 600)"),
			"cwd":            str("Working directory (optional)"),
		}, "command"),
	},
	"inference_list_routes": {
		Name:        "inference_list_routes",
		Description: "List inference routes (providers) configured in the Bifrost gateway with base URLs and health",
		Schema:      obj(map[string]any{}),
	},
	"inference_tenant_usage": {
		Name:        "inference_tenant_usage",
		Description: "Get per-tenant inference usage aggregated from Bifrost logs, with the tenant's inference config",
		Schema:      obj(map[string]any{"tenantId": str("Tenant identifier")}, "tenantId"),
	},
	"inference_set_tenant_route": {
		Name:        "inference_set_tenant_route",
		Description: "Set a tenant's default and/or allowed inference routes (validated against Bifrost providers) and re-render its virtual key",
		Schema: obj(map[string]any{
			"tenantId":      str("Tenant identifier"),
			"defaultRoute":  str("Default route (Bifrost provider name)"),
			"allowedRoutes": strArray("Allowed routes (Bifrost provider names)"),
		}, "tenantId"),
	},
	"inference_set_tenant_limits": {
		Name:        "inference_set_tenant_limits",
		Description: "Set a tenant's inference limits (monthly budget USD, rpm, tpm) in its inference config and re-render its virtual key",
		Schema: obj(map[string]any{
			"tenantId":         str("Tenant identifier"),
			"monthlyBudgetUsd": number("Monthly budget in USD"),
			"rpm":              integer("Requests per minute limit"),
			"tpm":              integer("Tokens per minute limit"),
		}, "tenantId"),
	},
	"delete_memory": {
		Name:        "delete_memory",
		Description: "Delete an L2 vault memory by ID",
		Schema:      obj(map[string]any{"id": str("Memory ID to delete")}, "id"),
	},
	"memory_stats": {
		Name:        "memory_stats",
		Description: "Return counts across L2 vault / scratchpad / relation tiers",
		Schema:      obj(map[string]any{}),
	},
	"memory_scratchpad_get": {
		Name:        "memory_scratchpad_get",
		Description: "Retrieve a core memory scratchpad value by key",
		Schema:      obj(map[string]any{"key": str("Key to retrieve")}, "key"),
	},
	"memory_scratchpad_set": {
		Name:        "memory_scratchpad_set",
		Description: "Write or overwrite a core memory scratchpad value",
		Schema:      obj(map[string]any{"key": str("Key to set"), "value": str("Value to write")}, "key", "value"),
	},
	"memory_scratchpad_append": {
		Name:        "memory_scratchpad_append",
		Description: "Append text to an existing core memory scratchpad value",
		Schema:      obj(map[string]any{"key": str("Key to append to"), "value": str("Text to append")}, "key", "value"),
	},
	"memory_extract_relations": {
		Name:        "memory_extract_relations",
		Description: "Extract entities and relationships from a text block and store GraphRAG edges",
		Schema:      obj(map[string]any{"text": str("Text block to extract relations from")}, "text"),
	},
	"memory_extract_relations_batch": {
		Name:        "memory_extract_relations_batch",
		Description: "Extract GraphRAG relations across the L2 vault corpus",
		Schema:      obj(map[string]any{"limit": integer("Max memories to scan (default 100)")}),
	},
	"bash": {
		Name:        "bash",
		Description: "Execute a shell command and return combined stdout/stderr",
		Schema:      obj(map[string]any{"command": str("Shell command to run")}, "command"),
	},
	"ls": {
		Name:        "ls",
		Description: "List directory contents",
		Schema: obj(map[string]any{
			"path":  str("Directory path (default .)"),
			"limit": integer("Max entries (default 50)"),
		}),
	},
	"read": {
		Name:        "read",
		Description: "Read a file's contents",
		Schema:      obj(map[string]any{"path": str("Absolute or relative file path")}, "path"),
	},
	"write": {
		Name:        "write",
		Description: "Create or overwrite a file with contents",
		Schema:      obj(map[string]any{"path": str("File path"), "content": str("Content to write")}, "path", "content"),
	},
	"grep": {
		Name:        "grep",
		Description: "Search file contents for a literal substring under a directory",
		Schema: obj(map[string]any{
			"pattern": str("Search pattern"),
			"path":    str("Root directory (default .)"),
		}, "pattern"),
	},
	"find": {
		Name:        "find",
		Description: "Find files by glob pattern",
		Schema: obj(map[string]any{
			"pattern": str("Glob pattern, e.g. **/*.go"),
			"limit":   integer("Max matches (default 50)"),
		}, "pattern"),
	},
	"repomap": {
		Name:        "repomap",
		Description: "Generate a ranked repository map with symbol summaries",
		Schema: obj(map[string]any{
			"dir":            str("Repository root (default .)"),
			"max_files":      integer("Max files to include (default 40)"),
			"include_tests":  boolean("Include test files"),
			"mention_file":   strArray("Files to boost"),
			"mention_ident":  strArray("Identifiers to boost"),
		}),
	},
	"get_system_stats": {
		Name:        "get_system_stats",
		Description: "Return real-time host/memory/goroutine metrics",
		Schema:      obj(map[string]any{}),
	},
	"apply_search_replace": {
		Name:        "apply_search_replace",
		Description: "Apply an exact search/replace block to a file",
		Schema: obj(map[string]any{
			"file_path":     str("Target file"),
			"search_block":  str("Exact text to find"),
			"replace_block": str("Replacement text"),
		}, "file_path", "search_block"),
	},
	"launch_webview": {
		Name:        "launch_webview",
		Description: "Open a URL in the system browser",
		Schema:      obj(map[string]any{"url": str("URL to open")}, "url"),
	},
	"add_bookmark": {
		Name:        "add_bookmark",
		Description: "Save a URL bookmark with title and tags",
		Schema: obj(map[string]any{
			"title": str("Bookmark title"),
			"url":   str("Bookmark URL"),
			"tags":  strArray("Tags"),
		}, "title", "url"),
	},
	"cloud_troubleshoot": {
		Name:        "cloud_troubleshoot",
		Description: "Diagnose cloud infrastructure issues from a resource ID and error log",
		Schema: obj(map[string]any{
			"resource_id": str("Cloud resource identifier"),
			"error_log":   str("Error log excerpt"),
		}, "resource_id"),
	},
	"generate_devops_pipeline": {
		Name:        "generate_devops_pipeline",
		Description: "Generate a CI/CD pipeline skeleton",
		Schema: obj(map[string]any{
			"platform":     str("github_actions | gitlab_ci | jenkins"),
			"project_type": str("Project type, e.g. go, node"),
		}, "platform"),
	},
	"jira_create_issue": {
		Name:        "jira_create_issue",
		Description: "Create a Jira issue",
		Schema: obj(map[string]any{
			"project_key": str("Jira project key"),
			"summary":     str("Issue summary"),
			"description": str("Issue description"),
		}, "project_key", "summary"),
	},
	"confluence_search": {
		Name:        "confluence_search",
		Description: "Search Confluence documentation",
		Schema:      obj(map[string]any{"query": str("Search query")}, "query"),
	},
	"download_llamafile": {
		Name:        "download_llamafile",
		Description: "Download a standalone model binary to a local path",
		Schema: obj(map[string]any{
			"url":       str("Download URL"),
			"dest_path": str("Destination file path"),
		}, "url", "dest_path"),
	},
	"list_processes": {
		Name:        "list_processes",
		Description: "List active system processes with PID and memory",
		Schema:      obj(map[string]any{}),
	},
	"kill_process": {
		Name:        "kill_process",
		Description: "Force-terminate a process by PID",
		Schema:      obj(map[string]any{"pid": integer("Process ID to kill")}, "pid"),
	},
	"detect_chat_state": {
		Name:        "detect_chat_state",
		Description: "Detect whether the active chat window is waiting for input or has action buttons",
		Schema: obj(map[string]any{
			"processName":  str("Optional process name filter"),
			"windowTitle":  str("Optional partial window title"),
			"surfaceOverride": str("Optional surface profile id"),
		}),
	},
	"detect_chat_surface": {
		Name:        "detect_chat_surface",
		Description: "Inspect the active window and classify the chat surface",
		Schema: obj(map[string]any{
			"processName":  str("Optional process name"),
			"windowTitle":  str("Optional partial window title"),
			"surfaceOverride": str("Optional surface profile id"),
		}),
	},
	"list_surface_profiles": {
		Name:        "list_surface_profiles",
		Description: "List known supervisor surface profiles and their action labels",
		Schema:      obj(map[string]any{}),
	},
	"get_supervisor_settings": {
		Name:        "get_supervisor_settings",
		Description: "Get supervisor autopilot defaults (bump text, action labels, delays)",
		Schema:      obj(map[string]any{}),
	},
	// ── kernel-bridge parity tools (kernel_bridge.go) ──
	"mcp_status": {
		Name:        "mcp_status",
		Description: "Get MCP runtime status from the HyperNexus kernel",
		Schema:      obj(map[string]any{}),
	},
	"mcp_list_servers": {
		Name:        "mcp_list_servers",
		Description: "List configured MCP servers from the HyperNexus kernel",
		Schema:      obj(map[string]any{}),
	},
	"mcp_list_tools": {
		Name:        "mcp_list_tools",
		Description: "List available MCP tools from the HyperNexus kernel",
		Schema:      obj(map[string]any{}),
	},
	"mcp_call_tool": {
		Name:        "mcp_call_tool",
		Description: "Call a tool on a configured MCP server through the kernel",
		Schema: obj(map[string]any{
			"serverName": str("Configured MCP server name"),
			"toolName":   str("Tool to invoke on that server"),
			"arguments":  map[string]any{"type": "object", "description": "Tool arguments"},
		}, "toolName"),
	},
	"mcp_server_test": {
		Name:        "mcp_server_test",
		Description: "Validate a configured MCP server (default operation: tools/list)",
		Schema: obj(map[string]any{
			"serverName": str("Configured MCP server name"),
			"operation":  str("Operation to run (default tools/list)"),
		}),
	},
	"inspect_window_ui": {
		Name:        "inspect_window_ui",
		Description: "Inspect the active window via UIAutomation (read-only)",
		Schema:      obj(map[string]any{"windowTitle": str("Optional partial window title")}),
	},
	// ── console/autopilot parity tools (console_parity.go) ──
	"billing_status": {
		Name:        "billing_status",
		Description: "Get billing and provider status",
		Schema:      obj(map[string]any{}),
	},
	"system_status": {
		Name:        "system_status",
		Description: "Get overall system health status",
		Schema:      obj(map[string]any{}),
	},
	"list_accessory_tools": {
		Name:        "list_accessory_tools",
		Description: "List all built-in Go accessory tools",
		Schema:      obj(map[string]any{}),
	},
	"update_supervisor_settings": {
		Name:        "update_supervisor_settings",
		Description: "Update supervisor autopilot settings (merged into the saved settings file)",
		Schema: obj(map[string]any{
			"bumpText":           str("Bump text typed when chat is ready"),
			"actionLabels":       str("Comma-separated action button labels"),
			"focusDelayMs":       integer("Delay before focusing (ms)"),
			"afterClickDelayMs":  integer("Delay after clicking (ms)"),
			"inputSettleDelayMs": integer("Delay for input to settle (ms)"),
		}),
	},
	"click_chat_button": {
		Name:        "click_chat_button",
		Description: "Click a button on the active chat surface",
		Schema: obj(map[string]any{
			"label":       str("The label text on the button to click"),
			"windowTitle": str("Optional partial window title"),
			"processName": str("Optional process name"),
		}, "label"),
	},
	"click_action_buttons": {
		Name:        "click_action_buttons",
		Description: "Focus the target window and report the action labels",
		Schema: obj(map[string]any{
			"labels":      str("Comma-separated button labels"),
			"windowTitle": str("Optional partial window title"),
			"processName": str("Optional process name"),
		}),
	},
	"set_chat_input": {
		Name:        "set_chat_input",
		Description: "Type text into the chat input of the target window",
		Schema: obj(map[string]any{
			"text":        str("Text to type"),
			"windowTitle": str("Optional partial window title"),
		}, "text"),
	},
	"submit_chat_input": {
		Name:        "submit_chat_input",
		Description: "Press Enter in the chat input of the target window",
		Schema:      obj(map[string]any{"windowTitle": str("Optional partial window title")}),
	},
	"simulate_input": {
		Name:        "simulate_input",
		Description: "Send keystrokes via SendKeys to the target window",
		Schema: obj(map[string]any{
			"keys":        str("SendKeys syntax string"),
			"windowTitle": str("Optional partial window title"),
		}, "keys"),
	},
	"advance_chat": {
		Name:        "advance_chat",
		Description: "Single-step autopilot: announce bump text / target window",
		Schema: obj(map[string]any{
			"bumpText":    str("Text to type when chat is ready"),
			"windowTitle": str("Optional partial window title"),
			"processName": str("Optional process name"),
		}),
	},
	// ── core file/shell parity tools (file_ops_extra.go / registry.go) ──
	"read_file": {
		Name:        "read_file",
		Description: "Read a file's contents (alias of read accepting file_path)",
		Schema:      obj(map[string]any{"file_path": str("Path to read")}, "file_path"),
	},
	"write_file": {
		Name:        "write_file",
		Description: "Write a file's contents (alias of write accepting file_path)",
		Schema: obj(map[string]any{
			"file_path": str("Path to write"),
			"content":   str("Content to write"),
		}, "file_path", "content"),
	},
	"edit": {
		Name:        "edit",
		Description: "Apply structured {oldText, newText} replacements to a file",
		Schema: obj(map[string]any{
			"path":  str("File to edit"),
			"edits": map[string]any{"type": "array", "description": "Array of {oldText, newText} replacements", "items": map[string]any{"type": "object"}},
		}, "path", "edits"),
	},
	"search": {
		Name:        "search",
		Description: "Search file contents for a pattern (alias of grep)",
		Schema: obj(map[string]any{
			"pattern": str("Pattern to search for"),
			"path":    str("Directory to search"),
		}, "pattern"),
	},
	"run_shell_command": {
		Name:        "run_shell_command",
		Description: "Execute a shell command (alias of bash)",
		Schema:      obj(map[string]any{"command": str("Command to run")}, "command"),
	},
	"install_mcp_server": {
		Name:        "install_mcp_server",
		Description: "Install an MCP server package for the kernel",
		Schema:      obj(map[string]any{"package_name": str("npm package name")}, "package_name"),
	},
	"code_interpreter": {
		Name:        "code_interpreter",
		Description: "Execute code in a supported inline language (bash, sh, shell, powershell, cmd); other languages return guidance",
		Schema:      obj(map[string]any{"code": str("Code to run"), "language": str("Language: bash, sh, shell, powershell, cmd, or go (default bash)")}, "code"),
	},
}
