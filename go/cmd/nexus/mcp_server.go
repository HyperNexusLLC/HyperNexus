package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/buildinfo"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/lockfile"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/mcpimpl"
	roottools "gitlab.com/HyperNexusLLC/HyperNexus/tools"
)

// ─── Supervisor Settings and Profiles ───

type SupervisorSettings struct {
	BumpText           string   `json:"bumpText"`
	BumpSentences      []string `json:"bumpSentences"`
	ActionLabels       []string `json:"actionLabels"`
	FocusDelayMs       int      `json:"focusDelayMs"`
	AfterClickDelayMs  int      `json:"afterClickDelayMs"`
	InputSettleDelayMs int      `json:"inputSettleDelayMs"`
}

func getSettingsPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".hypernexus", "supervisor-settings.json")
}

func loadSettings() (SupervisorSettings, error) {
	var s SupervisorSettings
	s.BumpText = "keep going"
	s.BumpSentences = []string{
		"keep going", "proceed", "outstanding", "perfect", "onward",
		"continue", "great work, keep it up", "excellent, please proceed",
		"magnificent, continue", "onward ho!",
	}
	s.ActionLabels = []string{
		"Run", "Expand", "Always Allow", "Retry", "Accept all", "Accept",
		"Allow", "Approve", "Proceed", "Keep", "Accept all changes",
		"Accept All Changes", "Accept All", "Approve All", "Run command", "Allow all",
	}
	s.FocusDelayMs = 100
	s.AfterClickDelayMs = 150
	s.InputSettleDelayMs = 120

	path := getSettingsPath()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return s, err
	}
	err = json.Unmarshal(data, &s)
	return s, err
}

func saveSettings(s SupervisorSettings) error {
	path := getSettingsPath()
	os.MkdirAll(filepath.Dir(path), 0755)
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

type SurfaceProfile struct {
	ID                string   `json:"id"`
	DisplayName       string   `json:"displayName"`
	ActionLabels      []string `json:"actionLabels"`
	SubmitKeyChord    string   `json:"submitKeyChord,omitempty"`
	InputControlTypes []string `json:"inputControlTypes"`
	Notes             []string `json:"notes"`
}

var surfaceProfiles = []SurfaceProfile{
	{
		ID:                "default",
		DisplayName:       "Default chat surface",
		ActionLabels:      []string{"Run", "Expand", "Always Allow", "Retry", "Accept all", "Accept", "Allow", "Approve", "Proceed", "Keep"},
		SubmitKeyChord:    "alt+enter",
		InputControlTypes: []string{"Document", "Edit"},
		Notes: []string{
			"Fallback profile when no fork-specific adapter matches",
			"Prefers browser-like document inputs before edit controls",
		},
	},
	{
		ID:                "antigravity",
		DisplayName:       "Antigravity browser chat",
		ActionLabels:      []string{"Run", "Expand", "Always Allow", "Retry", "Accept all", "Accept", "Allow", "Approve", "Proceed", "Keep"},
		SubmitKeyChord:    "alt+enter",
		InputControlTypes: []string{"Document", "Edit"},
		Notes: []string{
			"Optimized for browser-hosted coding chats with approval buttons",
			"Keeps Alt+Enter as the default submit chord",
		},
	},
	{
		ID:                "claude-web",
		DisplayName:       "Claude web chat",
		ActionLabels:      []string{"Retry", "Accept", "Allow", "Proceed", "Keep"},
		SubmitKeyChord:    "enter",
		InputControlTypes: []string{"Document", "Edit"},
		Notes: []string{
			"Uses Enter as a safer default unless overridden by settings or tool arguments",
		},
	},
}

// ─── MCP Server types (minimal subset of JSON-RPC) ───

type MCPRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      interface{}     `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type MCPParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments,omitempty"`
}

type MCPResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      interface{} `json:"id"`
	Result  any         `json:"result,omitempty"`
	Error   *MCPError   `json:"error,omitempty"`
}

type MCPError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type ToolDefinition struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	InputSchema InputSchema `json:"inputSchema"`
}

type InputSchema struct {
	Type       string                    `json:"type"`
	Properties map[string]PropertySchema `json:"properties"`
	Required   []string                  `json:"required,omitempty"`
}

type PropertySchema struct {
	Type        string      `json:"type"`
	Description string      `json:"description,omitempty"`
	Items       interface{} `json:"items,omitempty"`
	Default     interface{} `json:"default,omitempty"`
}

type TextContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type ToolResult struct {
	Content []TextContent `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

// ─── MCP Server ───

type MCPServer struct {
	tnKernelURL  string
	tools        []ToolDefinition
	rootRegistry *roottools.Registry
	parityOnly   bool

	// mergedMu guards the last-good merged tool inventory. tools/list must not
	// degrade to the static fallback just because the kernel was slow to answer
	// /api/mcp/tools — a saturated box can exceed a tight timeout even though
	// the inventory is perfectly healthy.
	mergedMu    sync.Mutex
	mergedCache []ToolDefinition
	mergedAt    time.Time
	mergedOK    bool
}

func isParityOnlyEnv() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("HYPERNEXUS_MCP_PARITY_ONLY")))
	return v == "1" || v == "true" || v == "yes"
}

func NewMCPServer(tnKernelURL string) *MCPServer {
	s := &MCPServer{
		tnKernelURL:  tnKernelURL,
		rootRegistry: roottools.NewRegistry(),
		parityOnly:   isParityOnlyEnv(),
	}
	s.registerTools()
	return s
}

func (s *MCPServer) registerTools() {
	emptyProperties := make(map[string]PropertySchema)

	// Core tools (always available)
	s.tools = []ToolDefinition{
		// ── Letta Core Memory Scratchpad & Cognee Relation Extraction ──
		{
			Name:        "memory_scratchpad_get",
			Description: "Retrieve a value from the core memory scratchpad (e.g. 'persona' or 'human')",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"key": {Type: "string", Description: "Key to retrieve"},
				},
				Required: []string{"key"},
			},
		},
		{
			Name:        "memory_scratchpad_set",
			Description: "Write/overwrite a value in the core memory scratchpad",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"key":   {Type: "string", Description: "Key to set"},
					"value": {Type: "string", Description: "Content/value to write"},
				},
				Required: []string{"key", "value"},
			},
		},
		{
			Name:        "memory_scratchpad_append",
			Description: "Append text to an existing core memory scratchpad value",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"key":   {Type: "string", Description: "Key to append to"},
					"value": {Type: "string", Description: "Content/text to append"},
				},
				Required: []string{"key", "value"},
			},
		},
		{
			Name:        "memory_extract_relations",
			Description: "Extract entities and relationships from a text block and store them in the graph RelationStore",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"text": {Type: "string", Description: "Text block to extract relations from"},
				},
				Required: []string{"text"},
			},
		},
		// ── Process Management ──
		{
			Name:        "list_processes",
			Description: "List active system processes on Windows",
			InputSchema: InputSchema{Type: "object", Properties: emptyProperties},
		},
		{
			Name:        "kill_process",
			Description: "Kill a process by PID",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"pid": {Type: "number", Description: "Process ID to kill"},
				},
				Required: []string{"pid"},
			},
		},
		// ── Input Simulation ──
		{
			Name:        "simulate_input",
			Description: "Send keyboard input via PowerShell SendKeys",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"keys":        {Type: "string", Description: "Keys to send (e.g. 'ctrl+r', 'f5', 'Hello World')"},
					"windowTitle": {Type: "string", Description: "Exact window title to focus before sending keys"},
				},
				Required: []string{"keys"},
			},
		},
		// ── UI Inspection ──
		{
			Name:        "detect_chat_surface",
			Description: "Inspect active window and classify chat surface",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"windowTitle":     {Type: "string", Description: "Optional partial window title to target"},
					"processName":     {Type: "string", Description: "Optional process name to target"},
					"surfaceOverride": {Type: "string", Description: "Optional explicit surface id to force"},
				},
			},
		},
		{
			Name:        "inspect_window_ui",
			Description: "List visible UI elements from the active window",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"windowTitle": {Type: "string", Description: "Optional partial window title"},
					"processName": {Type: "string", Description: "Optional process name"},
				},
			},
		},
		{
			Name:        "detect_chat_state",
			Description: "Detect whether chat is waiting for input or has action buttons",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"windowTitle":     {Type: "string", Description: "Optional partial window title"},
					"processName":     {Type: "string", Description: "Optional process name"},
					"surfaceOverride": {Type: "string", Description: "Optional explicit surface id"},
				},
			},
		},
		// ── Chat Automation ──
		{
			Name:        "set_chat_input",
			Description: "Set text in the active chat composer",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"text":          {Type: "string", Description: "Text to type into chat input"},
					"clearExisting": {Type: "string", Description: "Whether to clear existing text (true/false)"},
					"windowTitle":   {Type: "string", Description: "Optional partial window title"},
					"processName":   {Type: "string", Description: "Optional process name"},
				},
				Required: []string{"text"},
			},
		},
		{
			Name:        "submit_chat_input",
			Description: "Submit the current chat input",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"windowTitle": {Type: "string", Description: "Optional partial window title"},
					"processName": {Type: "string", Description: "Optional process name"},
				},
			},
		},
		{
			Name:        "click_action_buttons",
			Description: "Redundant. Use the simpler click_chat_button tool instead.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"labels":      {Type: "string", Description: "Comma-separated button labels to click"},
					"windowTitle": {Type: "string", Description: "Optional partial window title"},
					"processName": {Type: "string", Description: "Optional process name"},
				},
			},
		},
		{
			Name:        "click_chat_button",
			Description: "Click a button on the active chat surface",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"label":       {Type: "string", Description: "The label text on the button to click"},
					"windowTitle": {Type: "string", Description: "Optional partial window title"},
					"processName": {Type: "string", Description: "Optional process name"},
				},
				Required: []string{"label"},
			},
		},
		{
			Name:        "advance_chat",
			Description: "Single-step autopilot: click buttons or type bump text",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"bumpText":    {Type: "string", Description: "Text to type when chat is ready"},
					"windowTitle": {Type: "string", Description: "Optional partial window title"},
					"processName": {Type: "string", Description: "Optional process name"},
				},
			},
		},
		// ── TN Kernel MCP Tools ──
		{
			Name:        "mcp_list_servers",
			Description: "List configured MCP servers from the TN Kernel",
			InputSchema: InputSchema{Type: "object", Properties: emptyProperties},
		},
		{
			Name:        "mcp_list_tools",
			Description: "List available MCP tools from the TN Kernel",
			InputSchema: InputSchema{Type: "object", Properties: emptyProperties},
		},
		{
			Name:        "mcp_call_tool",
			Description: "Call an MCP tool through the TN Kernel",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"serverName": {Type: "string", Description: "MCP server name"},
					"toolName":   {Type: "string", Description: "Tool name to call"},
					"arguments":  {Type: "string", Description: "JSON string of tool arguments"},
				},
				Required: []string{"serverName", "toolName"},
			},
		},
		{
			Name:        "mcp_status",
			Description: "Get MCP runtime status from the TN Kernel",
			InputSchema: InputSchema{Type: "object", Properties: emptyProperties},
		},
		{
			Name:        "mcp_server_test",
			Description: "Test a downstream MCP server connection",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"serverName": {Type: "string", Description: "Server name to test"},
					"operation":  {Type: "string", Description: "Operation: tools/list, tools/call, ping"},
				},
				Required: []string{"serverName"},
			},
		},
		// ── System ──
		{
			Name:        "system_status",
			Description: "Get overall system health status",
			InputSchema: InputSchema{Type: "object", Properties: emptyProperties},
		},
		{
			Name:        "billing_status",
			Description: "Get billing and provider status",
			InputSchema: InputSchema{Type: "object", Properties: emptyProperties},
		},
		// ── Supervisor Config Parity ──
		{
			Name:        "list_surface_profiles",
			Description: "List known supervisor surface profiles and default configurations",
			InputSchema: InputSchema{Type: "object", Properties: emptyProperties},
		},
		{
			Name:        "get_supervisor_settings",
			Description: "Get supervisor default settings for autopilot automation",
			InputSchema: InputSchema{Type: "object", Properties: emptyProperties},
		},
		{
			Name:        "update_supervisor_settings",
			Description: "Update supervisor default settings for autopilot automation",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"bumpText":           {Type: "string", Description: "Autopilot default bump text"},
					"focusDelayMs":       {Type: "number", Description: "Autopilot default focus settle delay in ms"},
					"afterClickDelayMs":  {Type: "number", Description: "Autopilot default after click delay in ms"},
					"inputSettleDelayMs": {Type: "number", Description: "Autopilot default input settle delay in ms"},
				},
			},
		},
		{
			Name:        "list_accessory_tools",
			Description: "List all built-in Go accessory tools",
			InputSchema: InputSchema{Type: "object", Properties: emptyProperties},
		},
		// ── RepoGraph AST, Fast FTS5 Memory, Session Bus & Harness Doctor ──
		{
			Name:        "repograph_search",
			Description: "Search codebase AST symbols via RepoGraph",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"query": {Type: "string", Description: "Symbol name or search query"},
					"limit": {Type: "integer", Description: "Max results (default 20)"},
				},
				Required: []string{"query"},
			},
		},
		{
			Name:        "repograph_find_references",
			Description: "Find AST and import references to a symbol across the codebase",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"symbol": {Type: "string", Description: "Symbol name to find references for"},
					"limit":  {Type: "integer", Description: "Max references (default 50)"},
				},
				Required: []string{"symbol"},
			},
		},
		{
			Name:        "repograph_definitions",
			Description: "Find exact AST symbol definitions in the codebase",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"symbol": {Type: "string", Description: "Symbol name"},
				},
				Required: []string{"symbol"},
			},
		},
		{
			Name:        "repograph_stats",
			Description: "Return RepoGraph node, edge, and file counts",
			InputSchema: InputSchema{Type: "object", Properties: emptyProperties},
		},
		{
			Name:        "memory_fts_search",
			Description: "Fast BM25 FTS5 full-text search across L2/L3 memories returning structured JSON",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"query":        {Type: "string", Description: "Search query (identifiers, versions, phrases, AND/OR/NOT)"},
					"limit":        {Type: "integer", Description: "Max results (default 20)"},
					"offset":       {Type: "integer", Description: "Result offset"},
					"include_cold": {Type: "boolean", Description: "Include L3 cold archive"},
				},
				Required: []string{"query"},
			},
		},
		{
			Name:        "session_bus",
			Description: "Cross-session coordination bus: register, sessions, send, inbox, reply, ack, or thread",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"action":       {Type: "string", Description: "register | sessions | send | inbox | reply | ack | thread"},
					"id":           {Type: "string", Description: "Session ID (for register, inbox, ack, thread)"},
					"harness":      {Type: "string", Description: "Harness name (for register)"},
					"thread":       {Type: "string", Description: "Optional thread label (for register)"},
					"transport":    {Type: "string", Description: "Transport kind (default bus)"},
					"from":         {Type: "string", Description: "Sender session ID (for send, reply)"},
					"to":           {Type: "string", Description: "Recipient session ID or * (for send, reply)"},
					"text":         {Type: "string", Description: "Message or reply body (for send, reply)"},
					"in_reply_to":  {Type: "string", Description: "Message ID being acknowledged (for reply)"},
					"status":       {Type: "string", Description: "DONE | BLOCKED | INFO (for reply, default INFO)"},
					"msg":          {Type: "string", Description: "Message ID to acknowledge (for ack)"},
					"all":          {Type: "boolean", Description: "Acknowledge all pending messages (for ack)"},
					"limit":        {Type: "integer", Description: "Max messages or entries to return (for inbox, thread)"},
					"since":        {Type: "string", Description: "Filter since ms timestamp, RFC3339, or duration like 1h/24h"},
					"exclude_self": {Type: "boolean", Description: "Exclude messages sent by id itself (for inbox, ack)"},
				},
				Required: []string{"action"},
			},
		},
		{
			Name:        "harness_doctor",
			Description: "Inspect 39-harness / 33-matrix readiness from the HyperNexus kernel",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"harness": {Type: "string", Description: "Optional harness ID filter"},
				},
			},
		},
		{
			Name:        "session_context",
			Description: "Get L1/L2 session bootstrap context or set active goal and objective",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"action":    {Type: "string", Description: "get (default) | set"},
					"goal":      {Type: "string", Description: "Active session goal (optional hint for get, saved on set)"},
					"objective": {Type: "string", Description: "Current objective (optional hint for get, saved on set)"},
				},
			},
		},
		{
			Name:        "tool_context",
			Description: "Fetch JIT RepoGraph symbol paths and L2 usage context for a tool",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"toolName":      {Type: "string", Description: "Target tool or symbol name"},
					"activeGoal":    {Type: "string", Description: "Optional active goal context"},
					"lastObjective": {Type: "string", Description: "Optional last objective context"},
				},
				Required: []string{"toolName"},
			},
		},
		{
			Name:        "memory_maintenance",
			Description: "Run lossless memory deduplication/compaction and L2/L3 consolidation",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"prune_noise": {Type: "boolean", Description: "Prune pure zero-info hook/telemetry noise (default true)"},
				},
			},
		},
		{
			Name:        "observability_summary",
			Description: "Return kernel health, memory/RepoGraph counts, cache hit-rates, and route latencies",
			InputSchema: InputSchema{Type: "object", Properties: emptyProperties},
		},
		{
			Name:        "imported_sessions",
			Description: "List, search, inspect, or scan cross-harness imported sessions and transcripts",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"action":      {Type: "string", Description: "list (default) | get | stats | docs | scan"},
					"id":          {Type: "string", Description: "Imported session ID (required for action=get)"},
					"query":       {Type: "string", Description: "Optional search query filter (for action=list)"},
					"source_tool": {Type: "string", Description: "Optional harness/tool filter, e.g. antigravity, claude-code, pi, codex"},
					"limit":       {Type: "integer", Description: "Max sessions to return (default 20, for action=list)"},
				},
			},
		},
	}

	// ─── Root Go Accessory Tools (Always-On) ───
	if s.rootRegistry != nil {
		for _, t := range s.rootRegistry.Tools {
			var schema InputSchema
			if len(t.Parameters) > 0 {
				_ = json.Unmarshal(t.Parameters, &schema)
			}
			if schema.Type == "" {
				schema.Type = "object"
			}
			if schema.Properties == nil {
				schema.Properties = make(map[string]PropertySchema)
			}
			s.tools = append(s.tools, ToolDefinition{
				Name:        t.Name,
				Description: t.Description,
				InputSchema: schema,
			})
		}
	}
}

func (s *MCPServer) HandleRequest(req MCPRequest) MCPResponse {
	resp := MCPResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
	}

	switch req.Method {
	case "initialize":
		ver := strings.TrimSpace(buildinfo.Version)
		if ver == "" {
			ver = "1.0.0"
		}
		resp.Result = map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "hypernexus", "version": ver},
		}
	case "notifications/initialized":
		resp.Result = map[string]any{}
	case "tools/list":
		// Allow tools/list even if params is sent but empty or contains token cursors
		resp.Result = map[string]any{"tools": s.getMergedTools()}
	case "tools/call":
		if len(req.Params) == 0 {
			resp.Error = &MCPError{Code: -32602, Message: "Missing params"}
			return resp
		}
		var params MCPParams
		if err := json.Unmarshal(req.Params, &params); err != nil {
			// Try to unmarshal array parameters if client sent them as array wrappers
			var arrayParams []MCPParams
			if errArray := json.Unmarshal(req.Params, &arrayParams); errArray == nil && len(arrayParams) > 0 {
				params = arrayParams[0]
			} else {
				resp.Error = &MCPError{Code: -32602, Message: fmt.Sprintf("Invalid params: %v", err)}
				return resp
			}
		}

		// Check if it's one of the Go MCP server's built-in tools
		isGoBuiltin := false
		for _, t := range s.tools {
			if t.Name == params.Name {
				isGoBuiltin = true
				break
			}
		}

		if isGoBuiltin {
			result := s.callTool(params.Name, params.Arguments)
			resp.Result = result
		} else {
			log.Printf("[MCP] Forwarding tool %s call to upstream control plane", params.Name)
			result, err := s.forwardToolCallToUpstream(params.Name, params.Arguments)
			if err != nil {
				resp.Error = &MCPError{Code: -32000, Message: fmt.Sprintf("Upstream tool execution failed: %v", err)}
			} else {
				resp.Result = result
			}
		}
	default:
		resp.Error = &MCPError{Code: -32601, Message: fmt.Sprintf("Method not found: %s", req.Method)}
	}

	return resp
}

func (s *MCPServer) callTool(name string, args map[string]any) ToolResult {
	switch name {
	case "list_processes":
		return listProcesses()
	case "kill_process":
		pid, _ := args["pid"].(float64)
		return killProcess(int(pid))
	case "simulate_input":
		keys, _ := args["keys"].(string)
		windowTitle, _ := args["windowTitle"].(string)
		return simulateInput(keys, windowTitle)
	case "detect_chat_surface":
		return detectChatSurface(args)
	case "inspect_window_ui":
		return inspectWindowUI(args)
	case "detect_chat_state":
		return detectChatState(args)
	case "set_chat_input":
		return setChatInput(args)
	case "submit_chat_input":
		return submitChatInput(args)
	case "click_action_buttons":
		return clickActionButtons(args)
	case "click_chat_button":
		return clickChatButton(args)
	case "advance_chat":
		return advanceChat(args)
	case "mcp_list_servers":
		return tnKernelGet(s.tnKernelURL + "/api/mcp/servers")
	case "mcp_list_tools":
		return tnKernelGet(s.tnKernelURL + "/api/mcp/tools")
	case "mcp_call_tool":
		return tnKernelCallTool(s.tnKernelURL, args)
	case "mcp_status":
		return tnKernelGet(s.tnKernelURL + "/api/mcp/status")
	case "mcp_server_test":
		return tnKernelServerTest(s.tnKernelURL, args)
	case "system_status":
		if summary, sErr := tnKernelGetRaw(s.tnKernelURL + "/api/observability/summary"); sErr == nil && strings.Contains(summary, `"ok":true`) {
			return ToolResult{Content: []TextContent{{Type: "text", Text: summary}}}
		}
		health, _ := tnKernelGetRaw(s.tnKernelURL + "/health")
		return ToolResult{Content: []TextContent{{Type: "text", Text: health}}}
	case "billing_status":
		return tnKernelGet(s.tnKernelURL + "/api/billing/status")
	case "list_surface_profiles":
		data, _ := json.MarshalIndent(surfaceProfiles, "", "  ")
		return ToolResult{Content: []TextContent{{Type: "text", Text: string(data)}}}
	case "get_supervisor_settings":
		settings, err := loadSettings()
		if err != nil {
			return ToolResult{Content: []TextContent{{Type: "text", Text: fmt.Sprintf("Error loading settings: %v", err)}}}
		}
		data, _ := json.MarshalIndent(settings, "", "  ")
		return ToolResult{Content: []TextContent{{Type: "text", Text: string(data)}}}
	case "update_supervisor_settings":
		settings, err := loadSettings()
		if err != nil {
			return ToolResult{Content: []TextContent{{Type: "text", Text: fmt.Sprintf("Error loading settings: %v", err)}}}
		}
		if val, ok := args["bumpText"].(string); ok {
			settings.BumpText = val
		}
		if val, ok := args["focusDelayMs"].(float64); ok {
			settings.FocusDelayMs = int(val)
		}
		if val, ok := args["afterClickDelayMs"].(float64); ok {
			settings.AfterClickDelayMs = int(val)
		}
		if val, ok := args["inputSettleDelayMs"].(float64); ok {
			settings.InputSettleDelayMs = int(val)
		}
		err = saveSettings(settings)
		if err != nil {
			return ToolResult{Content: []TextContent{{Type: "text", Text: fmt.Sprintf("Error saving settings: %v", err)}}}
		}
		data, _ := json.MarshalIndent(settings, "", "  ")
		return ToolResult{Content: []TextContent{{Type: "text", Text: string(data)}}}
	case "list_accessory_tools":
		var names []string
		if s.rootRegistry != nil {
			for _, t := range s.rootRegistry.Tools {
				names = append(names, t.Name)
			}
		}
		data, _ := json.MarshalIndent(names, "", "  ")
		return ToolResult{Content: []TextContent{{Type: "text", Text: string(data)}}}
	case "memory_scratchpad_get", "memory_scratchpad_set", "memory_scratchpad_append", "memory_extract_relations",
		"repograph_search", "repograph_find_references", "repograph_definitions", "repograph_stats",
		"memory_fts_search", "session_bus", "harness_doctor",
		"session_context", "tool_context", "memory_maintenance", "observability_summary", "imported_sessions":
		return tnKernelCallNativeTool(s.tnKernelURL, name, args)
	default:
		// 1. Try root registry tools first
		if s.rootRegistry != nil {
			for _, t := range s.rootRegistry.Tools {
				if t.Name == name {
					res, err := t.Execute(args)
					if err != nil {
						return ToolResult{Content: []TextContent{{Type: "text", Text: fmt.Sprintf("Error: %v", err)}}}
					}
					return ToolResult{Content: []TextContent{{Type: "text", Text: res}}}
				}
			}
		}
		// 2. Try mcpimpl dispatch fallback (for 4,500+ generated tools)
		resp, err := mcpimpl.Dispatch(name, context.Background(), args)
		if err == nil {
			return ToolResult{Content: []TextContent{{Type: "text", Text: resp.Content}}}
		}
		return ToolResult{Content: []TextContent{{Type: "text", Text: fmt.Sprintf("Unknown tool: %s. Dispatch error: %v", name, err)}}}
	}
}

// ─── PowerShell-based Windows Tools ───

func mcpPSQuote(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func runPowershell(script string) string {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	out, err := cmd.Output()
	if err != nil {
		return fmt.Sprintf("Error: %v\nOutput: %s", err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func listProcesses() ToolResult {
	script := `Get-Process | Select-Object Id, ProcessName, @{N='MemMB';E={[math]::Round($_.WorkingSet64/1MB,1)}} | ConvertTo-Json -Compress`
	out := runPowershell(script)
	return ToolResult{Content: []TextContent{{Type: "text", Text: out}}}
}

func killProcess(pid int) ToolResult {
	script := fmt.Sprintf(`Stop-Process -Id %d -Force -ErrorAction SilentlyContinue; if ($?) { "Killed PID %d" } else { "Failed to kill PID %d" }`, pid, pid, pid)
	out := runPowershell(script)
	return ToolResult{Content: []TextContent{{Type: "text", Text: out}}}
}

func simulateInput(keys, windowTitle string) ToolResult {
	if strings.TrimSpace(windowTitle) == "" {
		return ToolResult{Content: []TextContent{{Type: "text", Text: "windowTitle is required — refusing to send keys to an arbitrary focused window"}}, IsError: true}
	}
	escWin := mcpPSQuote(windowTitle)
	escKeys := escapeSendKeys(mcpPSQuote(keys))
	script := fmt.Sprintf(`
Add-Type -AssemblyName System.Windows.Forms
if ('%s') {
	$h = Get-Process | Where-Object { $_.MainWindowTitle -like '*%s*' } | Select-Object -First 1
	if ($h) { $h.WaitForInputIdle(1000) | Out-Null; Start-Sleep -Milliseconds 200 }
}
[System.Windows.Forms.SendKeys]::SendWait('%s')
"Sent: %s"
`, escWin, escWin, escKeys, mcpPSQuote(keys))
	out := runPowershell(script)
	return ToolResult{Content: []TextContent{{Type: "text", Text: out}}}
}

func escapeSendKeys(s string) string {
	s = strings.ReplaceAll(s, "+", "{+}")
	s = strings.ReplaceAll(s, "^", "{^}")
	s = strings.ReplaceAll(s, "%", "{%}")
	s = strings.ReplaceAll(s, "~", "{~}")
	s = strings.ReplaceAll(s, "(", "{(}")
	s = strings.ReplaceAll(s, ")", "{)}")
	return s
}

func detectChatSurface(args map[string]any) ToolResult {
	script := `$p = Get-Process | Where-Object { $_.MainWindowTitle -ne '' } | Select-Object -First 5 | Select-Object Id, ProcessName, @{N='Title';E={$_.MainWindowTitle}} | ConvertTo-Json -Compress`
	out := runPowershell(script)
	return ToolResult{Content: []TextContent{{Type: "text", Text: out}}}
}

func inspectWindowUI(args map[string]any) ToolResult {
	windowTitle, _ := args["windowTitle"].(string)
	filter := ""
	if windowTitle != "" {
		filter = fmt.Sprintf(` | Where-Object { $_.MainWindowTitle -like '*%s*' }`, mcpPSQuote(windowTitle))
	}
	script := fmt.Sprintf(`Add-Type -AssemblyName UIAutomationClient; $p = Get-Process%s | Select-Object -First 1; if (!$p) { 'No matching window found'; return }; $r = [System.Windows.Automation.AutomationElement]::RootElement.FindFirst([System.Windows.Automation.TreeScope]::Children, [System.Windows.Automation.Condition]::TrueCondition); $el = [System.Windows.Automation.AutomationElement]::RootElement.FindFirst([System.Windows.Automation.TreeScope]::Descendants, [System.Windows.Automation.Condition]::TrueCondition); 'Window found: ' + $p.MainWindowTitle`, filter)
	out := runPowershell(script)
	return ToolResult{Content: []TextContent{{Type: "text", Text: out}}}
}

func detectChatState(args map[string]any) ToolResult {
	script := `$p = Get-Process | Where-Object { $_.MainWindowTitle -ne '' } | Select-Object -First 1; if (!$p) { 'No active window'; return }; $title = $p.MainWindowTitle; $name = $p.ProcessName; ConvertTo-Json @{activeWindow=$title; processName=$name; timestamp=(Get-Date -Format o)}`
	out := runPowershell(script)
	return ToolResult{Content: []TextContent{{Type: "text", Text: out}}}
}

func setChatInput(args map[string]any) ToolResult {
	text, _ := args["text"].(string)
	windowTitle, _ := args["windowTitle"].(string)
	if strings.TrimSpace(windowTitle) == "" {
		return ToolResult{Content: []TextContent{{Type: "text", Text: "windowTitle is required — refusing to type into an arbitrary focused window"}}, IsError: true}
	}
	escWin := mcpPSQuote(windowTitle)
	escText := escapeSendKeys(mcpPSQuote(text))
	script := fmt.Sprintf(`
Add-Type -AssemblyName System.Windows.Forms
$shell = New-Object -ComObject WScript.Shell
$target = Get-Process | Where-Object { $_.MainWindowTitle -like '*%s*' } | Select-Object -First 1
if (-not $target) { 'ERROR: no window matching ''%s'' — not typing'; exit }
$shell.AppActivate($target.Id) | Out-Null
Start-Sleep -Milliseconds 300
$shell.SendKeys('%s')
"Set text (%d chars) in chat input"
`, escWin, escWin, escText, len(text))
	out := runPowershell(script)
	return ToolResult{Content: []TextContent{{Type: "text", Text: out}}}
}

func submitChatInput(args map[string]any) ToolResult {
	windowTitle, _ := args["windowTitle"].(string)
	if strings.TrimSpace(windowTitle) == "" {
		return ToolResult{Content: []TextContent{{Type: "text", Text: "windowTitle is required — refusing to submit into an arbitrary focused window"}}, IsError: true}
	}
	escWin := mcpPSQuote(windowTitle)
	script := fmt.Sprintf(`
Add-Type -AssemblyName System.Windows.Forms
$shell = New-Object -ComObject WScript.Shell
$target = Get-Process | Where-Object { $_.MainWindowTitle -like '*%s*' } | Select-Object -First 1
if (-not $target) { 'ERROR: no window matching ''%s'' — not submitting'; exit }
$shell.AppActivate($target.Id) | Out-Null
Start-Sleep -Milliseconds 300
[System.Windows.Forms.SendKeys]::SendWait('{ENTER}')
"Submitted chat"
`, escWin, escWin)
	out := runPowershell(script)
	return ToolResult{Content: []TextContent{{Type: "text", Text: out}}}
}

func clickActionButtons(args map[string]any) ToolResult {
	labels, _ := args["labels"].(string)
	windowTitle, _ := args["windowTitle"].(string)
	script := ""
	if labels != "" && windowTitle != "" {
		escWin := mcpPSQuote(windowTitle)
		script = fmt.Sprintf(`$shell = New-Object -ComObject WScript.Shell; $target = Get-Process | Where-Object { $_.MainWindowTitle -like '*%s*' } | Select-Object -First 1; if ($target) { $shell.AppActivate($target.Id) | Out-Null; Start-Sleep -Milliseconds 200 }; 'Focused window: %s'; 'Labels: %s'`, escWin, escWin, mcpPSQuote(labels))
	} else {
		script = `'No specific labels or window targeted'`
	}
	out := runPowershell(script)
	return ToolResult{Content: []TextContent{{Type: "text", Text: out}}}
}

func advanceChat(args map[string]any) ToolResult {
	bumpText, _ := args["bumpText"].(string)
	windowTitle, _ := args["windowTitle"].(string)
	execute, _ := args["execute"].(bool)
	if execute && strings.TrimSpace(windowTitle) != "" {
		settings, _ := loadSettings()
		if bumpText == "" {
			bumpText = settings.BumpText
		}
		for _, label := range settings.ActionLabels {
			res := clickChatButton(map[string]any{"label": label, "windowTitle": windowTitle})
			if len(res.Content) > 0 && strings.HasPrefix(res.Content[0].Text, "Clicked:") {
				return ToolResult{Content: []TextContent{{Type: "text", Text: fmt.Sprintf("Advance chat (%s): %s", windowTitle, res.Content[0].Text)}}}
			}
		}
		if bumpText != "" {
			_ = setChatInput(map[string]any{"text": bumpText, "windowTitle": windowTitle})
			sub := submitChatInput(map[string]any{"windowTitle": windowTitle})
			if len(sub.Content) > 0 {
				return ToolResult{Content: []TextContent{{Type: "text", Text: fmt.Sprintf("Advance chat (%s): typed bump '%s' (%s)", windowTitle, bumpText, sub.Content[0].Text)}}}
			}
		}
	}
	parts := []string{}
	if windowTitle != "" {
		parts = append(parts, fmt.Sprintf("window: %s", windowTitle))
	}
	if bumpText != "" {
		parts = append(parts, fmt.Sprintf("bump: %s", bumpText))
	}
	return ToolResult{Content: []TextContent{{Type: "text", Text: fmt.Sprintf("Advance chat: %s", strings.Join(parts, ", "))}}}
}

// clickChatButton — UIAutomation Invoke on a named button in the target window.
// (Previously advertised but missing from this dispatch table, so it fell
// through to the default branch and returned "Unknown tool".)
func clickChatButton(args map[string]any) ToolResult {
	label, _ := args["label"].(string)
	if label == "" {
		return ToolResult{Content: []TextContent{{Type: "text", Text: "label is required"}}}
	}
	windowTitle, _ := args["windowTitle"].(string)
	escLabel := strings.ReplaceAll(label, "'", "''")
	escWindow := strings.ReplaceAll(windowTitle, "'", "''")
	script := fmt.Sprintf(`
Add-Type -AssemblyName UIAutomationClient
$root = [System.Windows.Automation.AutomationElement]::RootElement
$win = $root
if ('%s') {
  $p = Get-Process | Where-Object { $_.MainWindowTitle -like '*%s*' } | Select-Object -First 1
  if ($p) { $winCond = New-Object System.Windows.Automation.PropertyCondition([System.Windows.Automation.AutomationElement]::ProcessIdProperty, $p.Id); $win = $root.FindFirst([System.Windows.Automation.TreeScope]::Children, $winCond) }
}
$cond = New-Object System.Windows.Automation.PropertyCondition([System.Windows.Automation.AutomationElement]::NameProperty, '%s')
$el = $win.FindFirst([System.Windows.Automation.TreeScope]::Descendants, $cond)
if (!$el) { 'Button not found: %s'; return }
$inv = $el.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern)
$inv.Invoke()
'Clicked: %s'
`, escWindow, escWindow, escLabel, escLabel, escLabel)
	out := runPowershell(script)
	return ToolResult{Content: []TextContent{{Type: "text", Text: out}}}
}

// ─── TN Kernel API Tools ───

func tnKernelGet(url string) ToolResult {
	body, err := tnKernelGetRaw(url)
	if err != nil {
		return ToolResult{Content: []TextContent{{Type: "text", Text: fmt.Sprintf("Error: %v", err)}}}
	}
	return ToolResult{Content: []TextContent{{Type: "text", Text: body}}}
}

func tnKernelGetRaw(url string) (string, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return string(data), nil
}

func tnKernelCallNativeTool(baseURL string, name string, args map[string]any) ToolResult {
	payload := map[string]any{
		"name":      name,
		"arguments": args,
	}
	body, _ := json.Marshal(payload)
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Post(baseURL+"/api/agent/tool", "application/json", strings.NewReader(string(body)))
	if err != nil {
		return ToolResult{Content: []TextContent{{Type: "text", Text: fmt.Sprintf("Error calling native tool: %v", err)}}}
	}
	defer resp.Body.Close()

	var result struct {
		Success bool       `json:"success"`
		Error   string     `json:"error"`
		Data    ToolResult `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return ToolResult{Content: []TextContent{{Type: "text", Text: fmt.Sprintf("Error decoding response: %v", err)}}}
	}

	if !result.Success {
		return ToolResult{
			Content: []TextContent{{Type: "text", Text: fmt.Sprintf("Tool error: %s", result.Error)}},
			IsError: true,
		}
	}

	return result.Data
}

func buildMCPCallToolPayload(args map[string]any) map[string]any {
	serverName, _ := args["serverName"].(string)
	toolName, _ := args["toolName"].(string)
	if toolName == "" {
		toolName, _ = args["name"].(string)
	}

	payload := map[string]any{
		"serverName": serverName,
		"toolName":   toolName,
	}
	switch rawArgs := args["arguments"].(type) {
	case map[string]any:
		payload["arguments"] = rawArgs
	case string:
		if strings.TrimSpace(rawArgs) != "" {
			var parsed map[string]any
			if err := json.Unmarshal([]byte(rawArgs), &parsed); err == nil {
				payload["arguments"] = parsed
			}
		}
	}
	return payload
}

func tnKernelCallTool(baseURL string, args map[string]any) ToolResult {
	payload := buildMCPCallToolPayload(args)
	body, _ := json.Marshal(payload)
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Post(baseURL+"/api/mcp/tools/call", "application/json", strings.NewReader(string(body)))
	if err != nil {
		return ToolResult{Content: []TextContent{{Type: "text", Text: fmt.Sprintf("Error: %v", err)}}}
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return ToolResult{Content: []TextContent{{Type: "text", Text: string(data)}}}
}

func tnKernelServerTest(baseURL string, args map[string]any) ToolResult {
	serverName, _ := args["serverName"].(string)
	operation, _ := args["operation"].(string)
	if operation == "" {
		operation = "tools/list"
	}

	payload := map[string]any{
		"targetKind": "server",
		"serverName": serverName,
		"operation":  operation,
	}
	body, _ := json.Marshal(payload)
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Post(baseURL+"/api/mcp/server-test", "application/json", strings.NewReader(string(body)))
	if err != nil {
		return ToolResult{Content: []TextContent{{Type: "text", Text: fmt.Sprintf("Error: %v", err)}}}
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return ToolResult{Content: []TextContent{{Type: "text", Text: string(data)}}}
}

// upstreamToolsCacheTTL bounds how long a successfully merged inventory is
// reused without a refresh. Fresh enough to skip a round-trip on repeated
// tools/list polling, short enough to pick up kernel-side tool changes quickly.
const upstreamToolsCacheTTL = 15 * time.Second

// upstreamToolsFetchTimeout is deliberately generous: the kernel's
// /api/mcp/tools answers in well under a second when calm, but graph builds,
// memory sweeps, and sibling agents on a loaded box can push it past the old
// 3s timeout. A missing inventory is far worse than a slow tools/list.
const upstreamToolsFetchTimeout = 8 * time.Second

var parityBlockedShellTools = map[string]bool{
	"bash":              true,
	"powershell":        true,
	"run_shell_command": true,
	"cmd":               true,
	"sh":                true,
}

func filterToolsForParity(list []ToolDefinition) []ToolDefinition {
	out := make([]ToolDefinition, 0, len(list))
	for _, t := range list {
		if parityBlockedShellTools[strings.ToLower(t.Name)] {
			continue
		}
		if len(t.Description) > 120 {
			t.Description = t.Description[:117] + "..."
		}
		if len(t.InputSchema.Properties) > 0 {
			props := make(map[string]PropertySchema, len(t.InputSchema.Properties))
			for k, p := range t.InputSchema.Properties {
				if len(p.Description) > 80 {
					p.Description = p.Description[:77] + "..."
				}
				props[k] = p
			}
			t.InputSchema.Properties = props
		}
		out = append(out, t)
	}
	return out
}

func (s *MCPServer) getMergedTools() []ToolDefinition {
	s.mergedMu.Lock()
	if s.mergedOK && time.Since(s.mergedAt) < upstreamToolsCacheTTL {
		cached := s.mergedCache
		s.mergedMu.Unlock()
		return cached
	}
	s.mergedMu.Unlock()

	merged := make([]ToolDefinition, len(s.tools))
	copy(merged, s.tools)

	tools, err := s.fetchUpstreamTools()
	if err != nil {
		// One retry: kernel stalls under load are transient.
		time.Sleep(300 * time.Millisecond)
		tools, err = s.fetchUpstreamTools()
	}
	if err != nil {
		log.Printf("[MCP] Upstream tools unavailable: %v", err)
		s.mergedMu.Lock()
		hadCache := s.mergedOK
		cached := s.mergedCache
		s.mergedMu.Unlock()
		if hadCache {
			log.Printf("[MCP] Serving last-good merged tool list (%d tools)", len(cached))
			return cached
		}
		if s.parityOnly {
			return filterToolsForParity(merged)
		}
		return merged
	}

	// Upstream (kernel registry) schemas are authoritative for arg-taking tools:
	// local static/rootRegistry entries can carry empty schemas (silent Parameter
	// unmarshal failures), which makes tools unusable for model callers. On name
	// collision, let the strictly richer upstream schema/description win.
	localIdx := make(map[string]int, len(merged))
	for i, t := range merged {
		localIdx[t.Name] = i
	}
	for _, ut := range tools {
		if ut.InputSchema.Type == "" {
			ut.InputSchema.Type = "object"
		}
		if ut.InputSchema.Properties == nil {
			ut.InputSchema.Properties = make(map[string]PropertySchema)
		}
		if i, ok := localIdx[ut.Name]; ok {
			if len(ut.InputSchema.Properties) > len(merged[i].InputSchema.Properties) {
				merged[i].InputSchema = ut.InputSchema
				if ut.Description != "" {
					merged[i].Description = ut.Description
				}
			}
			continue
		}
		localIdx[ut.Name] = len(merged)
		merged = append(merged, ut)
	}

	if s.parityOnly {
		merged = filterToolsForParity(merged)
	}

	s.mergedMu.Lock()
	s.mergedCache = merged
	s.mergedAt = time.Now()
	s.mergedOK = true
	s.mergedMu.Unlock()
	return merged
}

func (s *MCPServer) fetchUpstreamTools() ([]ToolDefinition, error) {
	client := &http.Client{Timeout: upstreamToolsFetchTimeout}
	resp, err := client.Get(s.tnKernelURL + "/api/mcp/tools")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upstream returned HTTP status %d", resp.StatusCode)
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read upstream tools body: %w", err)
	}

	// Try flat array format first: { "success": true, "data": [...] }
	var upstreamRespFlat struct {
		Success bool             `json:"success"`
		Data    []ToolDefinition `json:"data"`
	}
	if err := json.Unmarshal(bodyBytes, &upstreamRespFlat); err == nil && upstreamRespFlat.Success && len(upstreamRespFlat.Data) > 0 {
		return upstreamRespFlat.Data, nil
	}

	// Fallback to nested tools format: { "success": true, "data": { "tools": [...] } }
	var upstreamRespNested struct {
		Success bool `json:"success"`
		Data    struct {
			Tools []ToolDefinition `json:"tools"`
		} `json:"data"`
	}
	if err := json.Unmarshal(bodyBytes, &upstreamRespNested); err == nil && upstreamRespNested.Success && len(upstreamRespNested.Data.Tools) > 0 {
		return upstreamRespNested.Data.Tools, nil
	}

	return nil, fmt.Errorf("failed to decode upstream tools")
}

func (s *MCPServer) forwardToolCallToUpstream(name string, args map[string]any) (ToolResult, error) {
	payload := map[string]any{
		"name":      name,
		"arguments": args,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return ToolResult{}, err
	}

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Post(s.tnKernelURL+"/api/mcp/tools/call", "application/json", strings.NewReader(string(body)))
	if err != nil {
		return ToolResult{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return ToolResult{}, fmt.Errorf("upstream returned status %d: %s", resp.StatusCode, string(respBody))
	}

	var apiResp struct {
		Success bool       `json:"success"`
		Error   string     `json:"error"`
		Data    ToolResult `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return ToolResult{}, err
	}

	if !apiResp.Success {
		return ToolResult{}, fmt.Errorf("upstream error: %s", apiResp.Error)
	}

	return apiResp.Data, nil
}

// ─── MCP Stdio Runner ───

func cmdMCP(args []string) int {
	tnKernelURL := ""
	cfg := config.Default()
	if record, err := lockfile.Read(cfg.LockPath()); err == nil && record.Port > 0 {
		tnKernelURL = fmt.Sprintf("http://%s:%d", record.Host, record.Port)
	} else {
		goPort := "7778"
		for i, a := range args {
			if a == "--go-port" && i+1 < len(args) {
				goPort = args[i+1]
			}
		}
		tnKernelURL = fmt.Sprintf("http://127.0.0.1:%s", goPort)
	}

	// Auto-spawn TN Kernel if it is not currently running
	if _, err := http.Get(tnKernelURL + "/health"); err != nil {
		execPath, execErr := os.Executable()
		if execErr == nil {
			workspaceRoot := os.Getenv("HYPERNEXUS_WORKSPACE_ROOT")
			if workspaceRoot == "" {
				workspaceRoot = config.NexusEnv("WORKSPACE_ROOT")
			}
			if workspaceRoot == "" {
				workspaceRoot, _ = os.Getwd()
			}
			cmd := exec.Command(execPath, "serve")
			cmd.Dir = workspaceRoot
			cmd.Stdout = nil
			cmd.Stderr = nil
			// Re-check the serve lock immediately before spawning: a sibling
			// MCP tab may have spawned serve after our /health probe failed
			// (the fleet's tabs auto-spawn together). If a live holder is
			// recorded, a duplicate spawn is exactly the second-serve race —
			// skip it and go straight to the lockfile/health wait below. The
			// serve-side lockfile.Acquire is the hard guarantee behind this;
			// this check only avoids spawning a process just to have it
			// refused. MCP stdio sessions never take the serve lock — this
			// only reads it, as before.
			spawn := true
			if rec, rerr := lockfile.Read(cfg.LockPath()); rerr == nil && lockfile.HolderAlive(rec) {
				log.Printf("[MCP] TN Kernel serve already running or starting (pid %d on %s:%d) — skipping duplicate spawn", rec.PID, rec.Host, rec.Port)
				spawn = false
			}
			started := false
			if spawn {
				if spawnErr := cmd.Start(); spawnErr == nil {
					log.Printf("[MCP] Spawned TN Kernel serve daemon in background")
					started = true
				}
			}
			if !spawn || started {
				// Wait for TN Kernel to start and write lockfile
				for retries := 0; retries < 15; retries++ {
					time.Sleep(200 * time.Millisecond)
					if rec, lfErr := lockfile.Read(cfg.LockPath()); lfErr == nil && rec.Port > 0 {
						tnKernelURL = fmt.Sprintf("http://%s:%d", rec.Host, rec.Port)
						if resp, hcErr := http.Get(tnKernelURL + "/health"); hcErr == nil {
							resp.Body.Close()
							break
						}
					}
				}
			}
		}
	}

	log.SetOutput(os.Stderr)
	log.Printf("[MCP] HyperNexus MCP Server starting (TN Kernel: %s)", tnKernelURL)

	server := NewMCPServer(tnKernelURL)
	for _, a := range args {
		if a == "--parity-only" {
			server.parityOnly = true
		}
	}
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	writer := bufio.NewWriter(os.Stdout)
	var writeMu sync.Mutex
	// Bound concurrent dispatches. A single slow upstream tool call must not
	// block tools/list or other calls behind it (clients correlate by id), but
	// an errant client must not spawn unbounded goroutines either.
	dispatchSem := make(chan struct{}, 16)

	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}

		var req MCPRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			log.Printf("[MCP] Invalid JSON: %v", err)
			continue
		}

		log.Printf("[MCP] Handling Request Method: %s ID: %v", req.Method, req.ID)
		go func(req MCPRequest) {
			dispatchSem <- struct{}{}
			defer func() { <-dispatchSem }()

			resp := server.HandleRequest(req)
			if req.ID == nil {
				return
			}
			respBytes, _ := json.Marshal(resp)
			writeMu.Lock()
			defer writeMu.Unlock()
			log.Printf("[MCP] Sending Response: %s", string(respBytes))
			writer.Write(respBytes)
			writer.Write([]byte{'\n'})
			writer.Flush()
		}(req)
	}

	if err := scanner.Err(); err != nil {
		log.Printf("[MCP] Scanner error: %v", err)
	}

	return 0
}

// Register the MCP subcommand in main.go
func init() {
	// This is registered in main.go via the run() switch
}

// Write the MCP config file helper
func writeMCPConfig(workspaceRoot string) {
	config := map[string]any{
		"mcpServers": map[string]any{
			"hypernexus": map[string]any{
				"command": filepath.Join(workspaceRoot, "hypernexus.exe"),
				"args":    []string{"mcp"},
				"env": map[string]string{
					"HYPERNEXUS_WORKSPACE_ROOT": workspaceRoot,
				},
			},
		},
	}
	data, _ := json.MarshalIndent(config, "", "  ")
	os.WriteFile("hypernexus-mcp-config.json", data, 0644)
	log.Printf("[MCP] Written config template to hypernexus-mcp-config.json")
}
