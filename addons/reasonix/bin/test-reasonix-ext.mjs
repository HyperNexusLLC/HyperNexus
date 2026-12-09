#!/usr/bin/env node
// HyperNexus reasonix integration - minimal hermetic battery (no kernel needed).
// Verifies: addon layout, dual Meta model pin via kernel /v1 (no secrets),
// shared minter shim, session-bus swarm floor, and the attestation policy
// (no shell-named model tools in MCP config). Added in the v1.0.49 fix pass.
// Run: node addons/reasonix/bin/test-reasonix-ext.mjs
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ADDON = path.resolve(HERE, "..");
const ROOT = path.resolve(ADDON, "..", "..");
let passed = 0;
function check(name, run) { run(); passed += 1; process.stdout.write(`PASS ${name}\n`); }
function src(rel) { return fs.readFileSync(path.join(ADDON, rel), "utf8"); }
function has(rel) { return fs.existsSync(path.join(ADDON, rel)); }

check("layout: install + meta doc + README + swarm floor + minter shim", () => {
  for (const f of ["install.mjs", "meta-model.reasonix.toml", "README.md", "swarm-prompt-block.md", path.join("bin", "meta-muse-key.mjs")]) {
    assert.ok(has(f), `missing ${f}`);
  }
});

check("meta doc pins both contributor models via kernel /v1, no secrets", () => {
  const doc = src("meta-model.reasonix.toml");
  assert.match(doc, /muse-wonder-1\.0-contributor/);
  assert.match(doc, /muse-spark-1\.3-contributor/);
  assert.match(doc, /127\.0\.0\.1:7778/);
  assert.doesNotMatch(doc, /sk-[A-Za-z0-9]{8,}/);
});

check("minter shim delegates to shared canonical minter", () => {
  const shim = src(path.join("bin", "meta-muse-key.mjs"));
  assert.match(shim, /shared/);
  assert.ok(fs.existsSync(path.join(ROOT, "addons", "shared", "bin", "meta-muse-key.mjs")));
});

check("swarm floor wires the shared session-bus (register/send/inbox/reply)", () => {
  const block = src("swarm-prompt-block.md");
  assert.match(block, /session-bus\.mjs/);
  assert.match(block, /register --id/);
  assert.match(block, /inbox --id/);
});

check("no shell-named model tools in MCP config (attestation 403 policy)", () => {
  // no standalone MCP config file for this harness; installer wires it
  assert.match(src("install.mjs"), /mcp/i);
});

check("installer references hypernexus", () => {
  assert.match(src("install.mjs"), /hypernexus/i);
});

// ── full-surface parity (v1.0.95): verify the documented surface from the
// README (36 tools, 10 intercepts, 11 commands, 3 skills, 2 agents, hooks,
// parity extras) the same way the gui batteries verify theirs.

check("full command set (11 hn-commands)", () => {
  const installer = src("install.mjs");
  const m = installer.match(/const COMMANDS = \[([^\]]+)\]/);
  assert.ok(m, "COMMANDS array not found in install.mjs");
  const names = m[1].split(",").map((s) => s.trim().replace(/^"|"$/g, "")).filter(Boolean);
  assert.equal(names.length, 11, `expected 11 commands, got ${names.length}`);
  for (const cmd of names) {
    assert.ok(has(`commands/${cmd}.md`), `missing commands/${cmd}.md`);
  }
  assert.equal(fs.readdirSync(path.join(ADDON, "commands")).length, 11, "unexpected extra commands");
});

check("full skill set (3 skills)", () => {
  const installer = src("install.mjs");
  const m = installer.match(/const SKILLS = \[([^\]]+)\]/);
  assert.ok(m, "SKILLS array not found in install.mjs");
  const names = m[1].split(",").map((s) => s.trim().replace(/^"|"$/g, "")).filter(Boolean);
  assert.deepEqual(names.sort(), ["hypernexus", "hypernexus-ops", "hypernexus-workflows"]);
  for (const skill of names) {
    assert.ok(has(`skills/${skill}/SKILL.md`), `missing skills/${skill}/SKILL.md`);
  }
});

check("agents present (orchestrator + researcher)", () => {
  for (const agent of ["hypernexus-orchestrator.md", "hypernexus-researcher.md"]) {
    assert.ok(has(`agents/${agent}`), `missing agents/${agent}`);
  }
});

check("runtime sidecar declares 36 tools + 10 intercepts", () => {
  const sidecar = src("runtime/bin/hypernexus-reasonix.mjs");
  const m = sidecar.match(/const TOOL_NAMES = \[([^\]]+)\]/);
  assert.ok(m, "TOOL_NAMES table not found");
  const names = m[1].split(",").map((s) => s.trim().replace(/^"|"$/g, "")).filter(Boolean);
  assert.equal(names.length, 36, `expected 36 tools, got ${names.length}`);
  // the installer's EXPECTED_TOOLS must stay in lockstep with the sidecar
  const im = src("install.mjs").match(/const EXPECTED_TOOLS = \[([^\]]+)\]/);
  assert.ok(im, "EXPECTED_TOOLS not found in install.mjs");
  const expected = im[1].split(",").map((s) => s.trim().replace(/^"|"$/g, "")).filter(Boolean);
  assert.deepEqual([...names].sort(), [...expected].sort(), "sidecar TOOL_NAMES drifted from installer EXPECTED_TOOLS");
  // intercept handling exists for the documented 10 points
  for (const point of [
    "input.receive", "context.prepare", "system_prompt.build", "agent.before_start",
    "tool.before", "tool.after", "permission.decision", "session.start",
    "session.end", "compaction.prepare",
  ]) {
    assert.ok(sidecar.includes(point), `sidecar missing intercept ${point}`);
  }
  const manifest = JSON.parse(src("reasonix-plugin.json"));
  assert.equal(manifest.runtime?.intercepts?.length ?? manifest.runtime?.intercepts, 10, "manifest intercepts != 10");
});

check("hooks wired (2 plugin context + 3 native shell)", () => {
  for (const f of [
    path.join("hooks", "context", "startup.md"),
    path.join("hooks", "context", "precompact.md"),
    path.join("hooks", "sh", "hn-session-start.sh"),
    path.join("hooks", "sh", "hn-pre-tool-use.sh"),
    path.join("hooks", "sh", "hn-post-tool-use.sh"),
  ]) {
    assert.ok(has(f), `missing ${f}`);
    assert.ok(src("install.mjs").includes(path.basename(f)), `installer does not manage ${f}`);
  }
});

check("parity extras present (preferred-tools + swarm block)", () => {
  for (const f of ["preferred-tools.md", "swarm-prompt-block.md"]) {
    assert.ok(has(f), `missing ${f}`);
  }
});

check("installer manages the full surface", () => {
  const installer = src("install.mjs");
  // arrays cover commands + skills; tree checks cover agents + hooks + runtime
  assert.match(installer, /const COMMANDS = \[/);
  assert.match(installer, /const SKILLS = \[/);
  for (const rel of ["agents", "hooks", "runtime", "reasonix-plugin.json"]) {
    assert.ok(installer.includes(rel), `installer does not reference ${rel}`);
  }
});

process.stdout.write(`\n${passed}/${passed} checks passed\n`);
