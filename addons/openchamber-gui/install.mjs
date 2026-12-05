#!/usr/bin/env node
/**
 * install.mjs -- HyperNexus -> OpenChamber GUI integration installer.
 * Installs the HyperNexus MCP server config (mcp.json), model connection
 * (connection.json), Meta model doc and GUI launcher for the OpenChamber GUI harness.
 * Idempotent; byte-compares before writing.
 *
 * Dual-model: META_MODEL env override (default spark, opt-in wonder;
 * meta/ prefix optional). The SOURCE connection.json always stores the
 * spark default; install/check resolve META_MODEL and swap model/altModel
 * in the INSTALLED copy accordingly.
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
// Dual-model: META_MODEL env override (default spark, opt-in wonder; meta/ prefix optional).
const META_MODELS = ["muse-spark-1.3-contributor", "muse-wonder-1.0-contributor"];
const META_RAW = process.env.META_MODEL || "";
const META_NORM = META_RAW.startsWith("meta/") ? META_RAW.slice(5) : META_RAW;
const META_MODEL = META_MODELS.includes(META_NORM) ? META_NORM : META_MODELS[0];
const META_ALT = META_MODELS.find((m) => m !== META_MODEL);
function resolveConnection(srcText) {
  return srcText
    .replace(/"model":\s*"meta\/[^"]+"/, "\"model\": \"meta/" + META_MODEL + "\"")
    .replace(/"altModel":\s*"meta\/[^"]+"/, "\"altModel\": \"meta/" + META_ALT + "\"");
}
const STATIC_FILES = ["mcp.json", "meta-model.openchamber-gui.md", "use-meta-model.ps1"];
function ensureDir(p) { fs.mkdirSync(p, { recursive: true }); }
function readOk(p) { try { return fs.readFileSync(p, "utf8"); } catch { return null; } }
if (MODE === "check") {
  let gaps = [];
  for (const f of STATIC_FILES) {
    const a = readOk(path.join(SRC, f));
    const b = readOk(path.join(TARGET, f));
    if (a === null) gaps.push("missing source " + f);
    else if (a !== b) gaps.push("drift/missing " + f);
  }
  const cs = readOk(path.join(SRC, "connection.json"));
  const ci = readOk(path.join(TARGET, "connection.json"));
  if (cs === null) gaps.push("missing source connection.json");
  else if (resolveConnection(cs) !== ci) gaps.push("drift/missing connection.json (META_MODEL=" + META_MODEL + ")");
  if (gaps.length) { console.error("[" + "openchamber-gui" + "] gaps:\n" + gaps.map((x) => " - " + x).join("\n")); process.exit(1); }
  console.log("[" + "openchamber-gui" + "] install OK (" + TARGET + ", META_MODEL=" + META_MODEL + ")");
} else if (MODE === "uninstall") {
  for (const f of [...STATIC_FILES, "connection.json"]) { try { fs.unlinkSync(path.join(TARGET, f)); } catch {} }
  console.log("[" + "openchamber-gui" + "] uninstalled from " + TARGET);
} else {
  ensureDir(TARGET);
  for (const f of STATIC_FILES) {
    const a = readOk(path.join(SRC, f));
    if (a === null) { console.error("missing source " + f); process.exit(1); }
    const dest = path.join(TARGET, f);
    fs.mkdirSync(path.dirname(dest), { recursive: true });
    if (readOk(dest) !== a) { fs.writeFileSync(dest, a); console.log("wrote " + dest); }
  }
  const cs = readOk(path.join(SRC, "connection.json"));
  if (cs === null) { console.error("missing source connection.json"); process.exit(1); }
  const dest = path.join(TARGET, "connection.json");
  const expected = resolveConnection(cs);
  if (readOk(dest) !== expected) { fs.writeFileSync(dest, expected); console.log("wrote " + dest + " (META_MODEL=" + META_MODEL + ")"); }
  console.log("[" + "openchamber-gui" + "] installed to " + TARGET + " (META_MODEL=" + META_MODEL + "). Mint: node addons/openchamber-gui/bin/meta-muse-key.mjs --check");
}
