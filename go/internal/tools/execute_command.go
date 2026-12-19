package tools

// hypernexus_execute_command — native Go implementation (follow-on 9b,
// drafted Dec 18, 2026 under Robert's direct ruling: "Implement
// execute_command, gated ON by default").
//
// Disposition history: the session-search audit offered (a) implement
// behind the native-tools.json explicit-enable gate (default
// disabled) or (b) remove from the advertised set. Robert chose
// implementation with the gate defaulting to ENABLED — the tool is
// live unless an operator adds it to native-tools.json's disabled
// list (the /api/agent/tool dispatch already honors that file).
// The default-ON state is a recorded ruling, not a drift.
//
// Args: command (string), timeoutSeconds (int, default 60, max 600),
// cwd (string, optional). The command runs through the platform
// shell: powershell -NoProfile -Command on Windows, sh -c elsewhere.
// Output: exit code + stdout/stderr, each capped at 64 KiB with a
// truncation marker. Non-zero exit is a result, not a tool error;
// a timeout is a tool error.

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"time"
)

const execOutputCap = 64 * 1024

func capped(b []byte) string {
	if len(b) > execOutputCap {
		return string(b[:execOutputCap]) + "\n…[truncated at 64KiB]"
	}
	return string(b)
}

// shellCommand builds the platform-shell invocation for command.
func shellCommand(ctx context.Context, command string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command", command)
	}
	return exec.CommandContext(ctx, "sh", "-c", command)
}

// HandleExecuteCommand implements hypernexus_execute_command.
func HandleExecuteCommand(ctx context.Context, args map[string]interface{}) (ToolResponse, error) {
	command, _ := getString(args, "command")
	if command == "" {
		return err("command is required")
	}
	timeoutSec, _ := getInt(args, "timeoutSeconds")
	if timeoutSec <= 0 {
		timeoutSec = 60
	}
	if timeoutSec > 600 {
		timeoutSec = 600
	}
	cwd, _ := getString(args, "cwd")

	runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()
	cmd := shellCommand(runCtx, command)
	if cwd != "" {
		cmd.Dir = cwd
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	exitCode := 0
	if runErr != nil {
		// Check the timeout first: a killed process also surfaces as
		// an *exec.ExitError, and a timeout must be a tool error.
		if runCtx.Err() == context.DeadlineExceeded {
			return err(fmt.Sprintf("command timed out after %ds", timeoutSec))
		}
		if exitErr, ok := runErr.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			return err(fmt.Sprintf("command failed to run: %v", runErr))
		}
	}
	text := fmt.Sprintf("exit_code: %d\n--- stdout ---\n%s\n--- stderr ---\n%s",
		exitCode, capped(stdout.Bytes()), capped(stderr.Bytes()))
	return ToolResponse{
		Content: []TextContent{{Type: "text", Text: text}},
		IsError: exitCode != 0,
	}, nil
}
