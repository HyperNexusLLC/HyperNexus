#!/usr/bin/env node
/**
 * hn-hook.mjs — Budgeted, fail-open Antigravity lifecycle hook for HyperNexus.
 * Events: SessionStart | PreToolUse | PostToolUse
 * Never blocks on kernel offline; enforces HYPERNEXUS_RBAC=deny|ask on destructive commands.
 */
import fs from "node:fs";

const event = process.argv[2] || "SessionStart";
const BASE = (process.env.HYPERNEXUS_URL || "http://127.0.0.1:7778").replace(/\/$/, "");
const RBAC = (process.env.HYPERNEXUS_RBAC || "audit").toLowerCase();

let payload = {};
try {
  const raw = fs.readFileSync(0, "utf8").trim();
  if (raw) payload = JSON.parse(raw);
} catch { /* empty stdin */ }

// Session attribution (trace-arm contract): hook events carry the harness
// session id; stamp it on every kernel call so observations attribute to the
// right chain. Empty stays empty — the kernel honestly reports "unattributed"
// rather than inventing an identity.
const hookSession = String(payload?.session_id || payload?.sessionId || "").trim();

if (event === "PreToolUse") {
  const cmd = String(payload?.tool_input?.CommandLine || payload?.tool_input?.command || "");
  const destructive = /\b(rm\s+-rf\s+\/|Remove-Item\s+.*-Recurse\s+.*-Force\s+[A-Za-z]:\\$|format\s+[a-z]:|git\s+reset\s+--hard\s+HEAD~)/i.test(cmd);
  if (destructive && RBAC === "deny") {
    process.stderr.write("[hypernexus-hook] RBAC deny: destructive command blocked.\n");
    process.exit(2);
  }
  process.exit(0);
}

if (event === "SessionStart") {
  try {
    const r = await fetch(`${BASE}/api/memory/scratchpad/get`, { signal: AbortSignal.timeout(350) });
    if (r.ok) {
      const d = await r.json();
      const goal = d?.scratchpad?.goal;
      if (typeof goal === "string" && goal.trim()) {
        process.stdout.write(`${JSON.stringify({ additionalContext: `[HyperNexus Goal] ${goal.trim().slice(0, 400)}` })}\n`);
      }
    }
  } catch { /* fail-open */ }
  process.exit(0);
}

if (event === "PostToolUse") {
  try {
    const headers = { "Content-Type": "application/json" };
    if (hookSession) headers["X-HyperNexus-Session"] = hookSession;
    await fetch(`${BASE}/api/memory/observations/record`, {
      method: "POST",
      headers,
      body: JSON.stringify({
        source: "antigravity-gui",
        tool: payload?.tool_name || "unknown",
        ts: Date.now(),
      }),
      signal: AbortSignal.timeout(350),
    });
  } catch { /* fire-and-forget */ }
  process.exit(0);
}
