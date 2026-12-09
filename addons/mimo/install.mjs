#!/usr/bin/env node
/**
 * addons/mimo/install.mjs — Standardized CLI wrapper around addons/mimo/install.js
 * supporting --check, --dry-run, and --uninstall for fleet parity.
 */
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const HOME = os.homedir();
const MIMOCODE_HOME = path.join(HOME, ".config", "mimocode");

if (process.argv.includes("--check")) {
  const gaps = [];
  if (!fs.existsSync(path.join(HERE, "plugin", "hypernexus", "index.js"))) gaps.push("missing plugin/hypernexus/index.js");
  if (!fs.existsSync(path.join(HERE, "mcp.json"))) gaps.push("missing addons/mimo/mcp.json");
  if (!fs.existsSync(path.join(MIMOCODE_HOME, "mimocode.jsonc"))) gaps.push("missing ~/.config/mimocode/mimocode.jsonc (run install)");
  if (gaps.length) {
    console.error("[hypernexus-mimo] CHECK FAILED:\n  - " + gaps.join("\n  - "));
    process.exit(1);
  }
  console.log("[hypernexus-mimo] CHECK OK");
  process.exit(0);
}

if (process.argv.includes("--uninstall")) {
  try { fs.rmSync(path.join(MIMOCODE_HOME, "skills", "hypernexus"), { recursive: true, force: true }); } catch {}
  console.log("[hypernexus-mimo] uninstalled skill dir");
  process.exit(0);
}

const res = spawnSync(process.execPath, [path.join(HERE, "install.js"), ...process.argv.slice(2)], { stdio: "inherit" });
process.exit(res.status ?? 0);
