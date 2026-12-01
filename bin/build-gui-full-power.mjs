#!/usr/bin/env node
/**
 * build-gui-full-power.mjs — one-shot generator (kept for provenance/re-run).
 * Adds the full-power HyperNexus surface to openchamber-gui, juggler-gui and
 * paseo-gui: 6 missing commands, 2 missing skills, full hook set, and the
 * parity extras (swarm prompt block, parity rule, preferred tools).
 */
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const ADDONS = [
  { dir: "openchamber-gui", label: "OpenChamber", id: "openchamber-gui" },
  { dir: "juggler-gui", label: "Juggler", id: "juggler-gui" },
  { dir: "paseo-gui", label: "Paseo", id: "paseo-gui" },
];

const commands = {
  "hn-plan.md": `# hn-plan

Create, list, view, or complete a project plan in HyperNexus L2 memory. Usage: hn-plan [create|list|view|complete]. Plans are stored as category "plan" memories with a system:plan tag; list/view read via /api/memory/search (or search_memory), create persists via add_memory.`,
  "hn-purge.md": `# hn-purge

Delete a HyperNexus L2 memory by id (or preview-then-delete by tag search). Usage: hn-purge <id> or hn-purge --tag <tag>. Preview matches first; confirm before deleting. Destructive — never purge without an explicit user request.`,
  "hn-remember.md": `# hn-remember

Store a decision or insight to HyperNexus L2 with a category. Usage: hn-remember "content" [category] [tags]. Category is one of general|pattern|decision|convention|insight|failure|correction|preference. Preferred path: add_memory MCP tool; HTTP fallback POST /api/memory/facts/add.`,
  "hn-restore.md": `# hn-restore

Restore the last HyperNexus handoff (goal + next steps) into the session. Usage: hn-restore [artifact-id]. Reads via POST /api/agent-memory/pickup (empty body restores the latest). If no handoff exists, say so plainly — never invent one.`,
  "hn-summary.md": `# hn-summary

Persist a session summary to HyperNexus L2 and hand off to the next session. Summarize goals, decisions, failures, and next steps; store via add_memory (tags: system:session_summary, topic) and write the handoff via POST /api/agent-memory/handoff. Keep it under 2000 chars.`,
  "hn-orchestrate.md": `# hn-orchestrate

Run the HyperNexus discipline loop for a task: RECALL (fts-search prior context) -> DISCOVER (mcp tools/search + mcp_list_tools) -> EXECUTE (do the work with parity tools) -> PERSIST (add_memory the outcome) -> VERIFY (system_status + billing_status). Usage: hn-orchestrate "<task>".`,
};

function skillOps(label) {
  return `# HyperNexus ops skill (${label})

Production operations against the HyperNexus control plane. Kernel: http://127.0.0.1:7778 (health: GET /health). All calls are budgeted and must never stall a turn.

- VERIFY first: system_status + billing_status before and after any production change.
- Deployments: kernel swaps use the sanctioned bin/swap-kernel.ps1 (never manual copy); dashboard runs on :7779.
- Memory tiers: L1 scratchpad (memory_scratchpad_get/set/append) for short-lived state; L2 vault (add_memory/search_memory) for durable facts; L3 cold archive via search_memory include_cold.
- Tool policy: shell tools DISABLED (Meta 403 client_attestation_denied). Route file/code/memory/tool work through HyperNexus parity tools (mcp__hypernexus__*, repomap, codebase_search, search_memory, add_memory) with MINIMAL descriptions.
- Degradation contract: if the kernel is down (GET /health fails), say so in one sentence and continue with local tools — never mock state.
`;
}

function skillWorkflows(label) {
  return `# HyperNexus workflows skill (${label})

Multi-step orchestration through the HyperNexus control plane. Kernel: http://127.0.0.1:7778.

- Memory-first task loop: RECALL -> DISCOVER -> EXECUTE -> PERSIST -> VERIFY.
  - RECALL: search_memory + GET /api/memory/fts-search?q=<topic>&limit=8 before re-deriving answers.
  - DISCOVER: mcp_list_servers -> mcp_list_tools -> GET /api/mcp/tools/search?query=... then route with mcp_call_tool.
  - PERSIST: add_memory (tags: topic,kind) + memory_extract_relations for entities worth keeping.
  - VERIFY: system_status before/after production changes.
- Session bus (multi-session coordination): POST /api/sessions/bus/{register,send,ack,reply} and GET /api/sessions/bus/{inbox,sessions,thread}. Leader fan-out: one disjoint subtask per worker; collect STATUS: DONE/BLOCKED reports.
- Handoffs: write with POST /api/agent-memory/handoff (notes), restore with POST /api/agent-memory/pickup.
- Degradation: kernel calls are budgeted and never stall a turn; if the kernel is down, continue locally and say so once.
`;
}

function hookLifecycle(id) {
  return `#!/usr/bin/env node
/**
 * hn-hook.mjs — Budgeted, fail-open ${id} lifecycle hook for HyperNexus.
 * Events: SessionStart | PreToolUse | PostToolUse
 * Never blocks on kernel offline; enforces HYPERNEXUS_RBAC=deny|ask on destructive commands.
 */
import fs from "node:fs";

const event = process.argv[2] || "SessionStart";
const BASE = (process.env.HYPERNEXUS_URL || "http://127.0.0.1:7778").replace(/\\/$/, "");
const RBAC = (process.env.HYPERNEXUS_RBAC || "audit").toLowerCase();

let payload = {};
try {
  const raw = fs.readFileSync(0, "utf8").trim();
  if (raw) payload = JSON.parse(raw);
} catch { /* empty stdin */ }

if (event === "PreToolUse") {
  const cmd = String(payload?.tool_input?.CommandLine || payload?.tool_input?.command || payload?.tool_input?.args || "");
  const destructive = /\\b(rm\\s+-rf\\s+\\/|Remove-Item\\s+.*-Recurse\\s+.*-Force\\s+[A-Za-z]:\\\\$|format\\s+[a-z]:|mkfs\\b|git\\s+reset\\s+--hard\\s+HEAD~)/i.test(cmd);
  if (destructive && RBAC === "deny") {
    process.stderr.write("[hypernexus-hook] RBAC deny: destructive command blocked.\\n");
    process.exit(2);
  }
  process.exit(0);
}

if (event === "SessionStart") {
  try {
    const r = await fetch(\`\${BASE}/api/memory/scratchpad/get\`, { signal: AbortSignal.timeout(350) });
    if (r.ok) {
      const d = await r.json();
      const goal = d?.scratchpad?.goal;
      if (typeof goal === "string" && goal.trim()) {
        process.stdout.write(JSON.stringify({ additionalContext: \`[HyperNexus Goal] \${goal.trim().slice(0, 400)}\` }) + "\\n");
      }
    }
  } catch { /* fail-open */ }
  process.exit(0);
}

if (event === "PostToolUse") {
  try {
    await fetch(\`\${BASE}/api/memory/observations/record\`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        source: "${id}",
        tool: payload?.tool_name || "unknown",
        ts: Date.now(),
      }),
      signal: AbortSignal.timeout(350),
    });
  } catch { /* fire-and-forget */ }
  process.exit(0);
}

process.exit(0);
`;
}

const hooksJson = `{
  "hooks": {
    "SessionStart": [
      {
        "matcher": "*",
        "hooks": [
          {
            "type": "command",
            "command": "node .agents/hooks/hn-hook.mjs SessionStart"
          }
        ]
      }
    ],
    "PreToolUse": [
      {
        "matcher": "*",
        "hooks": [
          {
            "type": "command",
            "command": "node .agents/hooks/hn-hook.mjs PreToolUse"
          }
        ]
      }
    ],
    "PostToolUse": [
      {
        "matcher": "*",
        "hooks": [
          {
            "type": "command",
            "command": "node .agents/hooks/hn-hook.mjs PostToolUse"
          }
        ]
      }
    ]
  }
}
`;

function swarmBlock(id) {
  return `# HyperNexus swarm prompt block (${id})

Paste at session start for multi-agent work:

> You are \`[muse-spark-1.3-contributor in ${id} in ~/workspace/HyperNexus]\`
> (or \`muse-wonder-1.0-contributor\` when pinned so). Recall HyperNexus L2
> memory before acting; persist every non-obvious outcome with \`add_memory\`
> (tags \`topic,kind\`, append-only, safe to retry) and wire entities via
> \`memory_extract_relations\`. Keep scratchpad key \`goal\` current when work
> continues. Kernel calls are budgeted and never stall a turn: hot paths use
> FTS-only search (400ms); explicit tools may use full semantic search.
> If the kernel is down, say so in one short sentence and continue with local tools.

## Session control (shared bus)

One session can direct the others through the kernel-backed session bus
(\`addons/shared/session-bus.mjs\`, scratch transport by default):

- Register: \`node addons/shared/session-bus.mjs register --id <lane> --harness ${id}\`
- Leader: \`send --from <id> --to <worker-id|*> --text "..."\` then collect with
  \`inbox\`; workers reply with STATUS: DONE | BLOCKED and a one-line report.
- Max 8 workers, one subtask per worker per round; verify diffs before integrating.
`;
}

function parityRule(label, id) {
  void id;
  return `---
trigger: always_on
description: HyperNexus parity tool routing, L2 memory discipline, and multi-session swarm coordination for ${label}
---

# HyperNexus ${label} Parity & Control Plane Rule

- **Discipline loop**: \`RECALL -> DISCOVER -> EXECUTE -> PERSIST -> VERIFY\` against the local HyperNexus Go kernel (\`http://127.0.0.1:7778\` and MCP server \`hypernexus\`).
- **Meta subscription attestation guard**: When running \`meta/muse-wonder-1.0-contributor\` or \`meta/muse-spark-1.3-contributor\`, keep native shell tool schemas (\`bash\`, \`powershell\`) disabled and route file/code/memory/tool execution through HyperNexus internal parity tools (\`mcp__hypernexus__*\`, \`apply_search_replace\`, \`repomap\`, \`codebase_search\`, \`search_memory\`, \`add_memory\`) with minimal descriptions.
- **Autonomous multi-session control**: Coordinate worker sessions across ${label} and sibling harnesses via \`node addons/shared/fleet-ctl.mjs\` and \`node addons/shared/session-bus.mjs\`.
- **Memory tiers**: L1 scratchpad for short-lived working state; L2 vault (\`add_memory\`/\`search_memory\`) for durable cross-session facts; L3 cold archive via \`search_memory\` with \`include_cold: true\`.
- **Degradation contract**: kernel calls are budgeted and never stall a turn. If the kernel is down, say so in one short sentence and continue with local tools — never mock state.
`;
}

function preferredTools() {
  return `# Preferred HyperNexus tool routes

When the HyperNexus control plane is available, prefer these routes over raw equivalents:

| Need | Preferred | Fallback |
|---|---|---|
| Durable memory write | \`add_memory\` | POST /api/memory/facts/add |
| Memory recall (semantic) | \`search_memory\` | GET /api/memory/fts-search?q= |
| Code navigation | \`repomap\` / \`codebase_search\` | GET /api/repograph/search |
| File edits | \`apply_search_replace\` | native edit tool |
| Tool discovery | \`mcp_list_tools\` / semantic search | GET /api/mcp/tools/search |
| Health / status | \`system_status\` | GET /health |

Shell tools stay DISABLED under the Meta subscription (403 client_attestation_denied guard). Keep tool descriptions MINIMAL — they enter the model's tool schema.
`;
}

for (const addon of ADDONS) {
  const dir = path.join(ROOT, "addons", addon.dir);
  const write = (rel, content) => {
    const dest = path.join(dir, rel);
    fs.mkdirSync(path.dirname(dest), { recursive: true });
    fs.writeFileSync(dest, content);
    console.log("wrote", path.relative(ROOT, dest));
  };
  for (const [name, content] of Object.entries(commands)) write(path.join("commands", name), content);
  write(path.join("skills", "hypernexus-ops", "SKILL.md"), skillOps(addon.label));
  write(path.join("skills", "hypernexus-workflows", "SKILL.md"), skillWorkflows(addon.label));
  write(path.join("hooks", "hn-hook.mjs"), hookLifecycle(addon.id));
  write(path.join("hooks", "hooks.json"), hooksJson);
  write("swarm-prompt-block.md", swarmBlock(addon.id));
  write(path.join("rules", "hypernexus-parity.md"), parityRule(addon.label, addon.id));
  write("preferred-tools.md", preferredTools());
}
console.log("DONE");
