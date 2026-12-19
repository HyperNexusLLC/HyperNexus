package tools

import (
	"context"
	"runtime"
	"strings"
	"testing"
)

// echoHello returns a platform-appropriate "print hello" command.
func echoHello() string {
	if runtime.GOOS == "windows" {
		return "Write-Output hello"
	}
	return "echo hello"
}

// sleepCmd returns a platform-appropriate "sleep ~5s" command.
func sleepCmd() string {
	if runtime.GOOS == "windows" {
		return "Start-Sleep -Seconds 5"
	}
	return "sleep 5"
}

func TestExecuteCommandEcho(t *testing.T) {
	resp, err := HandleExecuteCommand(context.Background(), map[string]interface{}{
		"command": echoHello(),
	})
	if err != nil {
		t.Fatalf("HandleExecuteCommand error: %v", err)
	}
	if resp.IsError {
		t.Fatalf("IsError = true, want false (resp=%+v)", resp)
	}
	if len(resp.Content) != 1 {
		t.Fatalf("expected 1 content block, got %d", len(resp.Content))
	}
	text := resp.Content[0].Text
	if !strings.Contains(text, "exit_code: 0") {
		t.Errorf("output missing exit_code 0: %q", text)
	}
	if !strings.Contains(text, "hello") {
		t.Errorf("stdout missing hello: %q", text)
	}
}

func TestExecuteCommandNonZeroExitIsResultNotError(t *testing.T) {
	resp, err := HandleExecuteCommand(context.Background(), map[string]interface{}{
		"command": "exit 3",
	})
	if err != nil {
		t.Fatalf("non-zero exit must not be a Go error, got: %v", err)
	}
	if !resp.IsError {
		t.Errorf("IsError = false, want true for exit 3")
	}
	if len(resp.Content) != 1 || !strings.Contains(resp.Content[0].Text, "exit_code: 3") {
		t.Errorf("output missing exit_code 3: %+v", resp.Content)
	}
}

func TestExecuteCommandTimeout(t *testing.T) {
	_, err := HandleExecuteCommand(context.Background(), map[string]interface{}{
		"command":        sleepCmd(),
		"timeoutSeconds": 1,
	})
	if err == nil {
		t.Fatal("expected a tool error on timeout, got nil")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "timed out") {
		t.Errorf("timeout error should mention timeout, got: %v", err)
	}
}

func TestRegistryHasFollowonTools(t *testing.T) {
	r := NewRegistry()
	if !r.HasTool("hypernexus_session_search") {
		t.Error("registry missing hypernexus_session_search")
	}
	if !r.HasTool("hypernexus_execute_command") {
		t.Error("registry missing hypernexus_execute_command")
	}
}
