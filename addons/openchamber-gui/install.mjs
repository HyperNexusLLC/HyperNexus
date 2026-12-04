#!/usr/bin/env node
/**
 * install.mjs -- HyperNexus -> Codex GUI integration installer.
 * Installs the HyperNexus MCP server config (mcp.json), model connection
 * (connection.json) and Meta model doc for the Codex GUI harness.
 * Idempotent; byte-compares before writing.
 *
 * Modes:
 *   node addons/openchamber-gui/install.mjs               install into <repo>/.openchamber-gui/
 *   node addons/openchamber-gui/install.mjs --global      install into ~/.openchamber-gui/
 *   node addons/openchamber-gui/install.mjs --check       verify installation (exit 1 on gaps)
 *   node addons/openchamber-gui/install.mjs --uninstall   remove managed files
 */
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
const __dirname = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(__dirname, "..", "..");
const HOME = process.env.USERPROFILE || process.env.HOME || "";
const MODE = process.argv.includes("--uninstall") ? "uninstall" : process.argv.includes("--check") ? "check" : "install";
const GLOBAL = process.argv.includes("--global");
const SRC = path.join(REPO_ROOT, "addons", "openchamber-gui");
const TARGET = GLOBAL ? path.join(HOME, ".openchamber-gui") : path.join(REPO_ROOT, ".openchamber-gui");
const FILES = ["mcp.json","connection.json","meta-model.openchamber-gui.md","prompt-overlay.md","swarm-prompt-block.md","preferred-tools.md","rules/hypernexus-parity.md","agent/swarm-leader.md","agent/swarm-worker.md","hooks/hn-pre-tool.mjs","hooks/hn-hook.mjs","hooks/hooks.json","commands/hn-context.md","commands/hn-report.md","commands/hn-search.md","commands/hn-session.md","commands/hn-status.md","commands/hn-store.md","commands/hn-swarm.md","commands/hn-tools.md","commands/hn-plan.md","commands/hn-purge.md","commands/hn-remember.md","commands/hn-restore.md","commands/hn-summary.md","commands/hn-orchestrate.md","skills/hypernexus/SKILL.md","skills/hypernexus-orchestrator/SKILL.md","skills/hypernexus-ops/SKILL.md","skills/hypernexus-workflows/SKILL.md"];
function ensureDir(p) { fs.mkdirSync(p, { recursive: true }); }
function readOk(p) { try { return fs.readFileSync(p, "utf8"); } catch { return null; } }
if (MODE === "check") {
  let gaps = [];
  for (const f of FILES) {
    const a = readOk(path.join(SRC, f));
    const b = readOk(path.join(TARGET, f));
    if (a === null) gaps.push("missing source " + f);
    else if (a !== b) gaps.push("drift/missing " + f);
  }
  if (gaps.length) { console.error("[" + "openchamber-gui" + "] gaps:\n" + gaps.map((x) => " - " + x).join("\n")); process.exit(1); }
  console.log("[" + "openchamber-gui" + "] install OK (" + TARGET + ")");
} else if (MODE === "uninstall") {
  for (const f of FILES) { try { fs.unlinkSync(path.join(TARGET, f)); } catch {} }
  console.log("[" + "openchamber-gui" + "] uninstalled from " + TARGET);
} else {
  ensureDir(TARGET);
  for (const f of FILES) {
    const a = readOk(path.join(SRC, f));
    if (a === null) { console.error("missing source " + f); process.exit(1); }
    const dest = path.join(TARGET, f);
    fs.mkdirSync(path.dirname(dest), { recursive: true });
    if (readOk(dest) !== a) { fs.writeFileSync(dest, a); console.log("wrote " + dest); }
  }
  console.log("[" + "openchamber-gui" + "] installed to " + TARGET + ". Mint: node addons/openchamber-gui/bin/meta-muse-key.mjs --check");
}
