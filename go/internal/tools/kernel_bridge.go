package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// This file registers the kernel-bridging MCP tools that were previously only
// reachable through the stdio MCP server's local switch, so every advertised
// tool also works through the HTTP tool router (/api/agent/tool) used by the
// harness adapters' mcp_call surfaces. Handlers are thin self-proxies onto the
// kernel's own HTTP API — identical output to the stdio server implementations
// in cmd/nexus/mcp_server.go.

// KernelBaseURL returns the kernel's own HTTP base URL for self-referential
// tool proxies. HYPERNEXUS_URL wins; otherwise the default local endpoint.
func KernelBaseURL() string {
	if v := strings.TrimSpace(os.Getenv("HYPERNEXUS_URL")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "http://127.0.0.1:7778"
}

func kernelGet(path string) (ToolResponse, error) {
	return kernelGetTimeout(path, 15*time.Second)
}

func kernelGetTimeout(path string, timeout time.Duration) (ToolResponse, error) {
	client := &http.Client{Timeout: timeout}
	resp, getErr := client.Get(KernelBaseURL() + path)
	if getErr != nil {
		return err(fmt.Sprintf("kernel bridge error: %v", getErr))
	}
	defer resp.Body.Close()
	data, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return err(fmt.Sprintf("kernel bridge read error: %v", readErr))
	}
	return ok(string(data))
}

func kernelPost(path string, payload map[string]any, timeout time.Duration) (ToolResponse, error) {
	body, marshalErr := json.Marshal(payload)
	if marshalErr != nil {
		return err(fmt.Sprintf("encode error: %v", marshalErr))
	}
	client := &http.Client{Timeout: timeout}
	resp, postErr := client.Post(KernelBaseURL()+path, "application/json", strings.NewReader(string(body)))
	if postErr != nil {
		return err(fmt.Sprintf("kernel bridge error: %v", postErr))
	}
	defer resp.Body.Close()
	data, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return err(fmt.Sprintf("kernel bridge read error: %v", readErr))
	}
	return ok(string(data))
}

// HandleMCPStatus — mcp_status: kernel MCP bridge status.
func HandleMCPStatus(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	return kernelGet("/api/mcp/status")
}

// HandleMCPServersList — mcp_list_servers: configured + runtime MCP servers.
func HandleMCPServersList(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	return kernelGet("/api/mcp/servers")
}

// HandleMCPListTools — mcp_list_tools: MCP tool inventory.
func HandleMCPListTools(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	return kernelGet("/api/mcp/tools")
}

// HandleMCPCallTool — mcp_call_tool: {serverName, toolName, arguments}.
func HandleMCPCallTool(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	serverName := strArg(args, "serverName", "server")
	toolName := strArg(args, "toolName", "tool", "name")
	if toolName == "" {
		return err("toolName is required")
	}
	payload := map[string]any{
		"serverName": serverName,
		"toolName":   toolName,
	}
	switch a := args["arguments"].(type) {
	case string:
		var parsed map[string]any
		if jsonErr := json.Unmarshal([]byte(a), &parsed); jsonErr == nil {
			payload["arguments"] = parsed
		}
	case map[string]any:
		payload["arguments"] = a
	}
	return kernelPost("/api/mcp/tools/call", payload, 30*time.Second)
}

// HandleMCPServerTest — mcp_server_test: {serverName, operation}.
func HandleMCPServerTest(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	serverName := strArg(args, "serverName", "server", "name")
	operation := strArg(args, "operation")
	if operation == "" {
		operation = "tools/list"
	}
	payload := map[string]any{
		"targetKind": "server",
		"serverName": serverName,
		"operation":  operation,
	}
	return kernelPost("/api/mcp/server-test", payload, 15*time.Second)
}

// HandleInspectWindowUI — inspect_window_ui: read-only UIAutomation inspection
// of the active window (same behavior as the stdio MCP server implementation).
func HandleInspectWindowUI(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	windowTitle := strArg(args, "windowTitle", "title")
	filter := ""
	if windowTitle != "" {
		filter = fmt.Sprintf(` | Where-Object { $_.MainWindowTitle -like '*%s*' }`, strings.ReplaceAll(windowTitle, "'", "''"))
	}
	script := fmt.Sprintf(`Add-Type -AssemblyName UIAutomationClient; $p = Get-Process%s | Select-Object -First 1; if (!$p) { 'No matching window found'; return }; $r = [System.Windows.Automation.AutomationElement]::RootElement.FindFirst([System.Windows.Automation.TreeScope]::Children, [System.Windows.Automation.Condition]::TrueCondition); $el = [System.Windows.Automation.AutomationElement]::RootElement.FindFirst([System.Windows.Automation.TreeScope]::Descendants, [System.Windows.Automation.Condition]::TrueCondition); 'Window found: ' + $p.MainWindowTitle`, filter)
	out, cmdErr := runPowerShellScript(ctx, script)
	if cmdErr != nil {
		return err(fmt.Sprintf("inspect failed: %v", cmdErr))
	}
	return ok(out)
}

// HandleSessionBus — session_bus: register, sessions, send, inbox, reply, ack, or thread.
func HandleSessionBus(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	action := strings.ToLower(strings.TrimSpace(strArg(args, "action")))
	switch action {
	case "register":
		id := strArg(args, "id")
		harness := strArg(args, "harness")
		if id == "" || harness == "" {
			return err("id and harness are required for action=register")
		}
		return kernelPost("/api/sessions/bus/register", map[string]any{
			"id":        id,
			"harness":   harness,
			"thread":    strArg(args, "thread"),
			"transport": strArg(args, "transport"),
		}, 10*time.Second)
	case "sessions":
		return kernelGet("/api/sessions/bus/sessions")
	case "send":
		from := strArg(args, "from")
		to := strArg(args, "to")
		text := strArg(args, "text")
		if from == "" || to == "" || text == "" {
			return err("from, to, and text are required for action=send")
		}
		return kernelPost("/api/sessions/bus/send", map[string]any{
			"from": from,
			"to":   to,
			"text": text,
		}, 10*time.Second)
	case "inbox":
		id := strArg(args, "id")
		if id == "" {
			return err("id is required for action=inbox")
		}
		params := url.Values{}
		params.Set("id", id)
		if limit, ok := getInt(args, "limit"); ok && limit > 0 {
			params.Set("limit", strconv.Itoa(limit))
		}
		if since := strArg(args, "since"); since != "" {
			params.Set("since", since)
		}
		if ex, ok := getBool(args, "exclude_self"); ok && ex {
			params.Set("excludeSelf", "1")
		} else if ex2, ok2 := getBool(args, "excludeSelf"); ok2 && ex2 {
			params.Set("excludeSelf", "1")
		}
		return kernelGet("/api/sessions/bus/inbox?" + params.Encode())
	case "reply":
		from := strArg(args, "from")
		to := strArg(args, "to")
		text := strArg(args, "text")
		if from == "" || to == "" || text == "" {
			return err("from, to, and text are required for action=reply")
		}
		status := strArg(args, "status")
		if status == "" {
			status = "INFO"
		}
		return kernelPost("/api/sessions/bus/reply", map[string]any{
			"from":      from,
			"to":        to,
			"inReplyTo": strArg(args, "in_reply_to", "inReplyTo"),
			"status":    status,
			"text":      text,
		}, 10*time.Second)
	case "ack":
		id := strArg(args, "id")
		if id == "" {
			return err("id is required for action=ack")
		}
		msg := strArg(args, "msg", "in_reply_to", "inReplyTo")
		allFlag, _ := getBool(args, "all")
		excludeSelf, _ := getBool(args, "exclude_self")
		if !excludeSelf {
			excludeSelf, _ = getBool(args, "excludeSelf")
		}
		if msg == "" && !allFlag {
			return err("msg or all=true is required for action=ack")
		}
		return kernelPost("/api/sessions/bus/ack", map[string]any{
			"id":          id,
			"msg":         msg,
			"all":         allFlag,
			"since":       strArg(args, "since"),
			"excludeSelf": excludeSelf,
		}, 10*time.Second)
	case "thread":
		id := strArg(args, "id")
		if id == "" {
			return err("id is required for action=thread")
		}
		params := url.Values{}
		params.Set("id", id)
		if limit, ok := getInt(args, "limit"); ok && limit > 0 {
			params.Set("limit", strconv.Itoa(limit))
		}
		if since := strArg(args, "since"); since != "" {
			params.Set("since", since)
		}
		return kernelGet("/api/sessions/bus/thread?" + params.Encode())
	default:
		return err("invalid action; expected register, sessions, send, inbox, reply, ack, or thread")
	}
}

// HandleHarnessDoctor — harness_doctor: inspect 39-harness / 33-matrix readiness.
func HandleHarnessDoctor(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	filter := strings.ToLower(strings.TrimSpace(strArg(args, "harness")))
	resp, gErr := kernelGet("/api/harness/doctor")
	if gErr != nil || filter == "" || len(resp.Content) == 0 {
		return resp, gErr
	}
	var parsed map[string]any
	if json.Unmarshal([]byte(resp.Content[0].Text), &parsed) != nil {
		return resp, nil
	}
	data, _ := parsed["data"].(map[string]any)
	harnesses, _ := data["harnesses"].([]any)
	if len(harnesses) == 0 {
		return resp, nil
	}
	matched := make([]any, 0)
	for _, h := range harnesses {
		hm, ok := h.(map[string]any)
		if !ok {
			continue
		}
		id, _ := hm["id"].(string)
		name, _ := hm["name"].(string)
		hit := strings.Contains(strings.ToLower(id), filter) || strings.Contains(strings.ToLower(name), filter)
		if !hit {
			if aliases, ok := hm["aliases"].([]any); ok {
				for _, al := range aliases {
					if as, ok := al.(string); ok && strings.Contains(strings.ToLower(as), filter) {
						hit = true
						break
					}
				}
			}
		}
		if hit {
			matched = append(matched, hm)
		}
	}
	summary := data["counts"]
	if summary == nil {
		summary = data["summary"]
	}
	matchedMatrix := make([]any, 0)
	if m33, ok := data["matrix33"].(map[string]any); ok {
		if entries, ok := m33["entries"].([]any); ok {
			for _, ent := range entries {
				if em, ok := ent.(map[string]any); ok {
					hid, _ := em["harness"].(string)
					addon, _ := em["addon"].(string)
					if strings.Contains(strings.ToLower(hid), filter) || strings.Contains(strings.ToLower(addon), filter) {
						matchedMatrix = append(matchedMatrix, em)
					}
				}
			}
		}
	}
	raw, _ := json.Marshal(map[string]any{
		"filter":        filter,
		"count":         len(matched),
		"harnesses":     matched,
		"matrixMatches": matchedMatrix,
		"counts":        summary,
		"summary":       summary,
		"matrix33":      data["matrix33"],
	})
	return ok(string(raw))
}

// HandleSessionContext — session_context: get L1/L2 session bootstrap or set active goal/objective.
func HandleSessionContext(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	action := strings.ToLower(strings.TrimSpace(strArg(args, "action")))
	goal := strings.TrimSpace(strArg(args, "goal", "activeGoal"))
	objective := strings.TrimSpace(strArg(args, "objective", "lastObjective"))
	if action == "" {
		if goal != "" || objective != "" {
			// Default to get with optional query hints unless explicitly action=set/save
			action = "get"
		} else {
			action = "get"
		}
	}
	switch action {
	case "get", "read", "bootstrap":
		q := url.Values{}
		if goal != "" {
			q.Set("activeGoal", goal)
		}
		if objective != "" {
			q.Set("lastObjective", objective)
		}
		path := "/api/sessions/context"
		if enc := q.Encode(); enc != "" {
			path += "?" + enc
		}
		// Cold bootstrap (first call after kernel start: embedding model +
		// vecCache load) takes ~10s and exceeded the generic 15s bridge
		// timeout under load, failing session_context while the direct
		// endpoint succeeded. Warm calls complete in <1s.
		return kernelGetTimeout(path, 60*time.Second)
	case "set", "save", "update":
		if goal == "" && objective == "" {
			return err("goal or objective is required when action=set")
		}
		payload := map[string]any{}
		if goal != "" {
			payload["goal"] = goal
		}
		if objective != "" {
			payload["objective"] = objective
		}
		return kernelPost("/api/memory/context/save", payload, 10*time.Second)
	default:
		return err("invalid action; expected get or set")
	}
}

// HandleConnectorSessions — connector_sessions: web-client sessions
// registered through the Web Connector extension, with online state.
func HandleConnectorSessions(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	return kernelGet("/api/connector/sessions")
}

// HandleFederationStatus — federation_status: cross-machine federation
// peer count and seen-envelope count for this kernel.
func HandleFederationStatus(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	return kernelGet("/api/federation/status")
}

// HandleEnclaveStatus — enclave_status: secure enclave (VRL-1 radial
// secret vault) occupancy and lockout summary.
func HandleEnclaveStatus(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	return kernelGet("/api/enclave/status")
}

// HandleEnclaveAudit — enclave_audit: recent enclave audit entries.
func HandleEnclaveAudit(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	return kernelGet("/api/enclave/audit")
}

// HandleWorkflowList — workflow_list: list workflow definitions from the local workflow engine.
func HandleWorkflowList(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	return kernelGet("/api/workflows")
}

// HandleWorkflowExecutions — workflow_executions: list recent workflow executions.
func HandleWorkflowExecutions(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	return kernelGet("/api/workflows/executions")
}

// HandleWorkflowStart — workflow_start: start a workflow run by id.
func HandleWorkflowStart(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	workflowID := strings.TrimSpace(strArg(args, "workflowId", "workflow_id", "id"))
	if workflowID == "" {
		return err("workflowId is required")
	}
	// Runs execute in the background in the kernel; a generous timeout
	// covers a cold workflow-engine start.
	return kernelPost("/api/workflows/start", map[string]any{"workflowId": workflowID}, 60*time.Second)
}

// HandleServerHealthCheck — server_health_check: health metadata for one MCP server by uuid/config key.
func HandleServerHealthCheck(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	serverUUID := strings.TrimSpace(strArg(args, "serverUuid", "server_uuid", "server", "name"))
	if serverUUID == "" {
		return err("serverUuid is required")
	}
	return kernelGet("/api/server-health/check?serverUuid=" + url.QueryEscape(serverUUID))
}

// HandleSkillsSummary — skills_summary: list local skill folders with progressive-disclosure metadata.
func HandleSkillsSummary(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	path := "/api/skills/summary"
	if q := strings.TrimSpace(strArg(args, "query", "q")); q != "" {
		path += "?query=" + url.QueryEscape(q)
	}
	return kernelGet(path)
}

// HandleSkillsRead — skills_read: read a skill's full content by name.
func HandleSkillsRead(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	name := strings.TrimSpace(strArg(args, "name", "skill", "id"))
	if name == "" {
		return err("name is required")
	}
	return kernelGet("/api/skills/read?name=" + url.QueryEscape(name))
}

// HandleAuditQuery — audit_query: query the local file-backed audit log by action/agent/level.
func HandleAuditQuery(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	q := url.Values{}
	if v := strings.TrimSpace(strArg(args, "action")); v != "" {
		q.Set("action", v)
	}
	if v := strings.TrimSpace(strArg(args, "agentId", "agent_id", "userId")); v != "" {
		q.Set("agentId", v)
	}
	if v := strings.TrimSpace(strArg(args, "level", "result")); v != "" {
		q.Set("level", v)
	}
	if limit, ok := getInt(args, "limit"); ok && limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	path := "/api/audit/query"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	return kernelGet(path)
}

// HandleToolContext — tool_context: JIT RepoGraph symbol paths + L2 tool usage context.
func HandleToolContext(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	toolName := strings.TrimSpace(strArg(args, "toolName", "tool", "name"))
	if toolName == "" {
		return err("toolName is required")
	}
	q := url.Values{}
	q.Set("toolName", toolName)
	if g := strings.TrimSpace(strArg(args, "activeGoal", "goal")); g != "" {
		q.Set("activeGoal", g)
	}
	if o := strings.TrimSpace(strArg(args, "lastObjective", "objective")); o != "" {
		q.Set("lastObjective", o)
	}
	return kernelGet("/api/tools/context?" + q.Encode())
}

// HandleMemoryMaintenance — memory_maintenance: lossless memories.json compaction + L2/L3 consolidation/decay.
func HandleMemoryMaintenance(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	payload := map[string]any{}
	if prune, has := getBool(args, "prune_noise"); has {
		payload["pruneNoise"] = prune
	}
	return kernelPost("/api/memory/maintenance", payload, 30*time.Second)
}

// HandleObservabilitySummary — observability_summary: unified health, cache hit-rates, RepoGraph counts, and route latencies.
func HandleObservabilitySummary(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	return kernelGet("/api/observability/summary")
}

// HandleImportedSessions — imported_sessions: list/search, get full transcript, maintenance stats, or scan cross-harness sessions.
func HandleImportedSessions(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	action := strings.ToLower(strings.TrimSpace(strArg(args, "action")))
	id := strings.TrimSpace(strArg(args, "id", "session_id", "sessionId"))
	if action == "" {
		if id != "" {
			action = "get"
		} else {
			action = "list"
		}
	}
	switch action {
	case "list", "search":
		q := url.Values{}
		limit := 20
		if l, has := getInt(args, "limit"); has && l > 0 {
			limit = l
		}
		q.Set("limit", fmt.Sprintf("%d", limit))
		if query := strings.TrimSpace(strArg(args, "query", "q")); query != "" {
			q.Set("query", query)
		}
		if st := strings.TrimSpace(strArg(args, "source_tool", "sourceTool")); st != "" {
			q.Set("sourceTool", st)
		}
		return kernelGet("/api/sessions/imported/list?" + q.Encode())
	case "get", "read":
		if id == "" {
			return err("id is required when action=get")
		}
		return kernelGet("/api/sessions/imported/get?id=" + url.QueryEscape(id))
	case "stats", "maintenance":
		return kernelGet("/api/sessions/imported/maintenance-stats")
	case "docs", "instructions":
		return kernelGet("/api/sessions/imported/instruction-docs")
	case "scan":
		return kernelPost("/api/sessions/imported/scan", map[string]any{}, 30*time.Second)
	default:
		return err("invalid action; expected list, get, stats, docs, or scan")
	}
}


