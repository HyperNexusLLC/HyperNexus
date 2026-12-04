#!/usr/bin/env node
/**
 * addons/prime-agent/install.mjs — Node wrapper around addons/prime-agent/install.py
 * so Node fleet controllers can invoke install / --check / --uninstall uniformly.
 */
import path from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const pyCmd = process.platform === "win32" ? "python" : "python3";
const res = spawnSync(pyCmd, [path.join(HERE, "install.py"), ...process.argv.slice(2)], { stdio: "inherit" });
process.exit(res.status ?? 0);
