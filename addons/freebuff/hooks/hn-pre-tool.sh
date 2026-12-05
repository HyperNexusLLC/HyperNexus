#!/usr/bin/env bash
# hn-pre-tool.sh — HyperNexus PreToolUse gate: fail-open allow-gate (harness-agnostic).
# By-convention twin of crush hn-pre-tool.sh. Harnesses with no PreToolUse hook API (e.g. freebuff) run it by convention,
# so this documents the gate policy and can be run manually. Exit 0 = allow
# (stdout parsed as JSON decision), exit 2 = deny (stderr = reason).
# Performs NO network I/O (hot path stays fast). Never reads credentials, never throws.
TOOL="${CRUSH_TOOL_NAME:-${TOOL_NAME:-}}"
INPUT="$(cat 2>/dev/null)"
case "$TOOL" in
  bash|run_shell_command|powershell|pwsh|powershell.exe|pwsh.exe|"")
    case "$INPUT" in
      *"rm -rf /"*|*"rm -rf ~"*|*"mkfs"*|*":(){:|:&};:"*)
        echo "blocked: destructive shell pattern denied by hypernexus-gate" >&2
        exit 2
        ;;
    esac
    ;;
esac
echo '{"decision":"allow"}'
exit 0
