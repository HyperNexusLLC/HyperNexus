#!/usr/bin/env node
// HyperNexus Prime Agent extension battery wrapper.
// Runs addons/prime-agent/tests/test_prime_agent_ext.py with the first available Python.
import { spawnSync } from "node:child_process";
import { existsSync } from "node:fs";
import os from "node:os";
import path from "node:path";

const root = path.resolve(path.dirname(new URL(import.meta.url).pathname.replace(/^\//, "")), "..");
const script = path.join(root, "addons", "prime-agent", "tests", "test_prime_agent_ext.py");

const candidates = [
  path.join(os.homedir(), ".prime", "agent", "kernel-venv", "Scripts", "python.exe"),
  path.join(os.homedir(), ".prime", "agent", "kernel-venv", "bin", "python"),
  "python3",
  "python",
];
function probe(cmd) {
  try {
    const r = spawnSync(cmd, ["--version"], { encoding: "utf8", timeout: 15000 });
    return !r.error && r.status === 0;
  } catch { return false; }
}
const py = candidates.find((c) => (c === "python3" || c === "python" ? probe(c) : existsSync(c) && probe(c)));

// Fail closed with a clear diagnostic: this battery's Python target has
// never existed in this repo (no tests/ dir in addons/prime-agent, no git
// history for it), so spawning Python only produces a raw ENOENT crash
// that reads like a product failure. Report the stale battery honestly.
if (!existsSync(script)) {
  console.error(`BATTERY STALE: ${script} does not exist.`);
  console.error("addons/prime-agent ships no tests/ directory in this repo; restore the Python battery there or retire bin/test-prime-agent-ext.mjs.");
  process.exit(2);
}
if (!py) {
  console.error("BATTERY BLOCKED: no Python interpreter found (checked .prime kernel-venv, python3, python).");
  process.exit(2);
}

const run = spawnSync(py, [script, ...process.argv.slice(2)], { stdio: "inherit" });
process.exit(run.status ?? 1);
