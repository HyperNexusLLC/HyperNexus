#!/usr/bin/env node
/**
 * hn-hook.mjs — Budgeted, fail-open Antigravity lifecycle hook for HyperNexus.
 * Events: SessionStart | PreToolUse | PostToolUse
 * Never blocks on kernel offline; enforces HYPERNEXUS_RBAC=deny|ask on destructive commands.
 */
import fs from "node:fs";

// Ensure loopback sidecars (:7778) bypass ambient HTTP_PROXY inside sandboxed shells.
for (const k of ["NO_PROXY", "no_proxy"]) {
  const cur = process.env[k] || "";
  const missing = ["127.0.0.1", "localhost", "::1"].filter((h) => !cur.includes(h));
  if (missing.length) process.env[k] = cur ? `${cur},${missing.join(",")}` : missing.join(",");
}

const event = process.argv[2] || "SessionStart";
const BASE = (process.env.HYPERNEXUS_URL || "http://127.0.0.1:7778").replace(/\/$/, "");
const RBAC = (process.env.HYPERNEXUS_RBAC || "audit").toLowerCase();

const READ_ONLY_TOOLS = new Set([
  "read_file",
  "grep_search",
  "find_by_name",
  "list_dir",
  "view_file_outline",
  "view_code_item",
  "Read",
  "Glob",
  "Grep",
  "LS",
]);

if (event === "SessionStart") {
  try {
    const r = await fetch(`${BASE}/api/sessions/context`, { signal: AbortSignal.timeout(900) });
    if (r.ok) {
      const env = await r.json();
      const data = env?.data ?? env;
      const prompt = String(data?.bootstrap?.prompt || "").trim();
      const goal = String(data?.activeGoal || data?.bootstrap?.goal || "").trim();
      if (prompt && !prompt.endsWith("No relevant prior memory was found.")) {
        process.stdout.write(JSON.stringify({ additionalContext: `[HyperNexus Session Bootstrap]\n${prompt.slice(0, 900)}` }) + "\n");
        process.exit(0);
      }
      if (goal) {
        process.stdout.write(JSON.stringify({ additionalContext: `[HyperNexus Goal] ${goal.slice(0, 400)}` }) + "\n");
        process.exit(0);
      }
    }
    const sp = await fetch(`${BASE}/api/memory/scratchpad/get`, { signal: AbortSignal.timeout(350) });
    if (sp.ok) {
      const d = await sp.json();
      const goal = d?.scratchpad?.goal || d?.data?.goal;
      if (typeof goal === "string" && goal.trim()) {
        process.stdout.write(JSON.stringify({ additionalContext: `[HyperNexus Goal] ${goal.trim().slice(0, 400)}` }) + "\n");
      }
    }
  } catch { /* fail-open */ }
  process.exit(0);
}

let payload = {};
try {
  const raw = fs.readFileSync(0, "utf8").trim();
  if (raw) payload = JSON.parse(raw);
} catch { /* empty stdin */ }

if (event === "PreToolUse") {
  const cmd = String(payload?.tool_input?.CommandLine || payload?.tool_input?.command || "");
  const destructive = /\b(rm\s+-rf\s+\/|Remove-Item\s+.*-Recurse\s+.*-Force\s+[A-Za-z]:\\$|format\s+[a-z]:|git\s+reset\s+--hard\s+HEAD~)/i.test(cmd);
  if (destructive && RBAC === "deny") {
    process.stderr.write("[hypernexus-hook] RBAC deny: destructive command blocked.\n");
    process.exit(2);
  }
  process.exit(0);
}

if (event === "PostToolUse") {
  const toolName = String(payload?.tool_name || "").trim();
  if (!toolName || READ_ONLY_TOOLS.has(toolName)) {
    process.exit(0);
  }
  try {
    await fetch(`${BASE}/api/memory/observations/record`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        content: `[antigravity-gui] executed tool ${toolName}`,
        type: "tool_execution",
        namespace: "session",
        source: "antigravity-gui",
        tool: toolName,
        ts: Date.now(),
      }),
      signal: AbortSignal.timeout(350),
    });
  } catch { /* fire-and-forget */ }
  process.exit(0);
}
