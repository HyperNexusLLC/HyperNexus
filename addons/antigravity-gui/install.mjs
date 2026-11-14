#!/usr/bin/env node
/**
 * install.mjs -- HyperNexus -> Antigravity integration installer.
 * Installs staged .antigravity-gui/{mcp.json, connection.json, meta-model.antigravity-gui.md}
 * AND wires Antigravity's native customization roots:
 *   - Workspace: <project>/.agents/mcp_config.json, .agents/rules/hypernexus-parity.md, .agents/hooks/{hooks.json,hn-hook.mjs}
 *   - Global (--global): ~/.gemini/config/mcp_config.json (plus ~/.antigravity-gui/)
 * Idempotent; byte-compares before writing; preserves existing sibling MCP servers.
 *
 * Modes:
 *   node addons/antigravity-gui/install.mjs [--project <dir>]   install into <project>/.antigravity-gui/ + .agents/
 *   node addons/antigravity-gui/install.mjs --global            install into ~/.antigravity-gui/ + ~/.gemini/config/mcp_config.json
 *   node addons/antigravity-gui/install.mjs --check             verify installation (exit 1 on gaps)
 *   node addons/antigravity-gui/install.mjs --uninstall         remove managed files
 */
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(__dirname, "..", "..");
const HOME = os.homedir() || process.env.USERPROFILE || process.env.HOME || "";
const args = process.argv.slice(2);
const projIdx = args.indexOf("--project");
const PROJECT_ROOT = projIdx >= 0 && args[projIdx + 1] ? path.resolve(args[projIdx + 1]) : REPO_ROOT;
const MODE = args.includes("--uninstall") ? "uninstall" : args.includes("--check") ? "check" : "install";
const GLOBAL = args.includes("--global");
const SRC = path.join(REPO_ROOT, "addons", "antigravity-gui");
const TARGET = GLOBAL ? path.join(HOME, ".antigravity-gui") : path.join(PROJECT_ROOT, ".antigravity-gui");
const MCP_CFG_TARGET = GLOBAL
  ? path.join(HOME, ".gemini", "config", "mcp_config.json")
  : path.join(PROJECT_ROOT, ".agents", "mcp_config.json");
const RULE_TARGET = GLOBAL
  ? path.join(HOME, ".gemini", "GEMINI.hypernexus-parity.md")
  : path.join(PROJECT_ROOT, ".agents", "rules", "hypernexus-parity.md");
const HOOK_JSON_TARGET = GLOBAL
  ? path.join(HOME, ".gemini", "hooks", "hooks.json")
  : path.join(PROJECT_ROOT, ".agents", "hooks", "hooks.json");
const HOOK_SCRIPT_TARGET = GLOBAL
  ? path.join(HOME, ".gemini", "hooks", "hn-hook.mjs")
  : path.join(PROJECT_ROOT, ".agents", "hooks", "hn-hook.mjs");

const FILES = ["mcp.json", "connection.json", "meta-model.antigravity-gui.md"];

function ensureDir(p) { fs.mkdirSync(p, { recursive: true }); }
function readOk(p) { try { return fs.readFileSync(p, "utf8"); } catch { return null; } }
function writeIfChanged(dest, content) {
  ensureDir(path.dirname(dest));
  if (readOk(dest) !== content) {
    fs.writeFileSync(dest, content, "utf8");
    console.log("wrote " + dest);
  }
}

function resolveHypernexusMcpEntry() {
  const srcMcp = JSON.parse(fs.readFileSync(path.join(SRC, "mcp.json"), "utf8"));
  const base = srcMcp.mcpServers.hypernexus;
  const binCandidates = [
    process.env.HYPERNEXUS_BIN || "",
    path.join(REPO_ROOT, "bin", process.platform === "win32" ? "hypernexus.exe" : "hypernexus"),
    path.join(HOME, "AppData", "Local", "HyperNexus", "hypernexus.exe"),
  ].filter(Boolean);
  const cmd = (binCandidates.find((p) => fs.existsSync(p)) || base.command).replace(/\\/g, "/");
  return {
    command: cmd,
    args: ["mcp"],
    env: {
      HYPERNEXUS_URL: process.env.HYPERNEXUS_URL || "http://127.0.0.1:7778",
      HYPERNEXUS_WORKSPACE_ROOT: PROJECT_ROOT.replace(/\\/g, "/"),
    },
  };
}

if (MODE === "check") {
  const gaps = [];
  for (const f of FILES) {
    const a = readOk(path.join(SRC, f));
    const b = readOk(path.join(TARGET, f));
    if (a === null) gaps.push("missing source " + f);
    else if (a !== b) gaps.push("drift/missing " + f);
  }
  const mcpRaw = readOk(MCP_CFG_TARGET);
  if (!mcpRaw) gaps.push("missing native MCP config " + MCP_CFG_TARGET);
  else {
    try {
      const parsed = JSON.parse(mcpRaw);
      if (!parsed?.mcpServers?.hypernexus) gaps.push("missing mcpServers.hypernexus in " + MCP_CFG_TARGET);
    } catch {
      gaps.push("invalid JSON in " + MCP_CFG_TARGET);
    }
  }
  if (!readOk(RULE_TARGET)) gaps.push("missing parity rule " + RULE_TARGET);
  if (!readOk(HOOK_SCRIPT_TARGET)) gaps.push("missing hook script " + HOOK_SCRIPT_TARGET);
  if (gaps.length) {
    console.error("[antigravity-gui] gaps:\n" + gaps.map((x) => " - " + x).join("\n"));
    process.exit(1);
  }
  console.log("[antigravity-gui] install OK (" + TARGET + " + " + MCP_CFG_TARGET + ")");
} else if (MODE === "uninstall") {
  for (const f of FILES) { try { fs.unlinkSync(path.join(TARGET, f)); } catch {} }
  for (const f of [RULE_TARGET, HOOK_SCRIPT_TARGET, HOOK_JSON_TARGET]) { try { fs.unlinkSync(f); } catch {} }
  const mcpRaw = readOk(MCP_CFG_TARGET);
  if (mcpRaw) {
    try {
      const parsed = JSON.parse(mcpRaw);
      if (parsed?.mcpServers?.hypernexus) {
        delete parsed.mcpServers.hypernexus;
        writeIfChanged(MCP_CFG_TARGET, JSON.stringify(parsed, null, 2) + "\n");
      }
    } catch {}
  }
  console.log("[antigravity-gui] uninstalled from " + TARGET);
} else {
  ensureDir(TARGET);
  for (const f of FILES) {
    const a = readOk(path.join(SRC, f));
    if (a === null) { console.error("missing source " + f); process.exit(1); }
    writeIfChanged(path.join(TARGET, f), a);
  }
  let mcpObj = {};
  const existingMcp = readOk(MCP_CFG_TARGET);
  if (existingMcp) {
    try { mcpObj = JSON.parse(existingMcp); } catch { mcpObj = {}; }
  }
  mcpObj.mcpServers = mcpObj.mcpServers && typeof mcpObj.mcpServers === "object" ? mcpObj.mcpServers : {};
  mcpObj.mcpServers.hypernexus = resolveHypernexusMcpEntry();
  writeIfChanged(MCP_CFG_TARGET, JSON.stringify(mcpObj, null, 2) + "\n");
  writeIfChanged(RULE_TARGET, fs.readFileSync(path.join(SRC, "rules", "hypernexus-parity.md"), "utf8"));
  writeIfChanged(HOOK_SCRIPT_TARGET, fs.readFileSync(path.join(SRC, "hooks", "hn-hook.mjs"), "utf8"));
  writeIfChanged(HOOK_JSON_TARGET, fs.readFileSync(path.join(SRC, "hooks", "hooks.json"), "utf8"));
  console.log("[antigravity-gui] installed to " + TARGET + " + " + MCP_CFG_TARGET + ". Mint: node addons/antigravity-gui/bin/meta-muse-key.mjs --check");
}
