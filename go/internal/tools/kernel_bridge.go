package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// This file registers the kernel-bridging MCP tools that were previously only
// reachable through the stdio MCP server's local switch, so every advertised
// tool also works through the HTTP tool router (/api/agent/tool) used by the
// harness adapters' mcp_call surfaces. Handlers are thin self-proxies onto the
// kernel's own HTTP API — identical output to the stdio server implementations
// in cmd/tormentnexus/mcp_server.go.

// KernelBaseURL returns the kernel's own HTTP base URL for self-referential
// tool proxies. HYPERNEXUS_URL wins; otherwise the default local endpoint.
func KernelBaseURL() string {
	if v := strings.TrimSpace(os.Getenv("HYPERNEXUS_URL")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "http://127.0.0.1:7778"
}

func kernelGet(path string) (ToolResponse, error) {
	client := &http.Client{Timeout: 15 * time.Second}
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

// HandleSessionBus — session_bus: register, sessions, send, inbox, reply, or thread.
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
		return kernelGet("/api/sessions/bus/inbox?id=" + url.QueryEscape(id))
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
	case "thread":
		id := strArg(args, "id")
		if id == "" {
			return err("id is required for action=thread")
		}
		return kernelGet("/api/sessions/bus/thread?id=" + url.QueryEscape(id))
	default:
		return err("invalid action; expected register, sessions, send, inbox, reply, or thread")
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
		if hm, ok := h.(map[string]any); ok {
			id, _ := hm["id"].(string)
			name, _ := hm["name"].(string)
			if strings.Contains(strings.ToLower(id), filter) || strings.Contains(strings.ToLower(name), filter) {
				matched = append(matched, hm)
			}
		}
	}
	raw, _ := json.Marshal(map[string]any{
		"filter":    filter,
		"count":     len(matched),
		"harnesses": matched,
		"summary":   data["summary"],
		"matrix33":  data["matrix33"],
	})
	return ok(string(raw))
}

