#!/usr/bin/env node
// HyperNexus juggler-gui extension - hermetic battery (no kernel, no network).
// Run: node addons/juggler-gui/bin/test-juggler-gui-ext.mjs [--live]
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(HERE, "..", "..", "..");
const DIR = path.join(ROOT, "addons", "juggler-gui");
let passed = 0;
function check(name, fn) {
	fn();
	passed += 1;
	process.stdout.write("PASS " + name + "\n");
}
function src(f) {
	return fs.readFileSync(path.join(DIR, f), "utf8");
}
check("connection pins meta model via kernel proxy", () => {
	const c = JSON.parse(src("connection.json"));
	assert.equal(c.model, "meta/muse-spark-1.3-contributor");
	assert.match(c.baseUrl, /127\.0\.0\.1:7778\/v1/);
	assert.ok(c.envKey, "envKey required");
	assert.ok(c.altModel, "altModel required (dual-model)");
function check(name, fn) { fn(); passed += 1; process.stdout.write("PASS " + name + "\n"); }
function src(f) { return fs.readFileSync(path.join(DIR, f), "utf8"); }
check("connection pins spark default + wonder alt via kernel proxy", () => {
  const c = JSON.parse(src("connection.json"));
  assert.equal(c.model, "meta/muse-spark-1.3-contributor");
  assert.equal(c.altModel, "meta/muse-wonder-1.0-contributor");
  assert.equal(c.envKey, "META_MUSE_API_KEY");
  assert.match(c.baseUrl, /127\.0\.0\.1:7778\/v1/);
});
check("installer honors META_MODEL (spark default, wonder opt-in)", () => {
  const i = src("install.mjs");
  assert.match(i, /META_MODEL/);
  assert.match(i, /muse-spark-1.3-contributor/); assert.match(i, /muse-wonder-1.0-contributor/);
  assert.match(i, /resolveConnection/);
});
check("launcher mints live + resolves META_MODEL, no stored key", () => {
  const p = path.join(DIR, "use-meta-model.ps1");
  assert.ok(fs.existsSync(p), "use-meta-model.ps1 required");
  const s = fs.readFileSync(p, "utf8");
  assert.match(s, /META_MODEL/); assert.match(s, /META_MUSE_API_KEY/);
  assert.match(s, /meta-muse-key/);
  assert.ok(!/\b(sk-|meta_muse_|muse_key_)[A-Za-z0-9]+/.test(s), "launcher must not embed a key literal");
});
check("mcp.json registers hypernexus stdio server", () => {
	const m = JSON.parse(src("mcp.json"));
	const srv = m.mcpServers && m.mcpServers.hypernexus;
	assert.ok(srv, "mcpServers.hypernexus required");
	assert.match(srv.command || "", /hypernexus/);
	assert.equal(srv.env && srv.env.HYPERNEXUS_URL, "http://127.0.0.1:7778");
});
check("minter shim delegates to canonical shared minter", () => {
	const s = src("bin/meta-muse-key.mjs");
	assert.match(s, /shared.*meta-muse-key/);
	assert.ok(
		!/refresh|api_key/i.test(s.replace(/OAuth refresh/g, "")),
		"shim must not embed secrets",
	);
});
check("meta-model doc pins model + 403 guard, no secrets", () => {
	const d = src("meta-model.juggler-gui.md");
	assert.match(d, /meta\/muse-spark-1\.3-contributor/);
	assert.match(d, /client_attestation_denied/);
	assert.match(d, /MINIMAL|minimal/i);
check("meta-model doc pins dual models + 403 guard, no secrets", () => {
  const d = src("meta-model.juggler-gui.md");
  assert.match(d, /meta\/muse-spark-1.3-contributor/);
  assert.match(d, /meta\/muse-wonder-1.0-contributor/);
  assert.match(d, /META_MODEL/); assert.match(d, /META_MUSE_API_KEY/);
  assert.match(d, /client_attestation_denied/);
  assert.match(d, /MINIMAL|minimal/i);
});
check("installer supports install/check/uninstall", () => {
	const i = src("install.mjs");
	assert.match(i, /--check/);
	assert.match(i, /--uninstall/);
	assert.match(i, /--global/);
});
check("README documents model, mcp, parity policy", () => {
	const r = src("README.md");
	assert.match(r, /muse-spark-1\.3-contributor/);
	assert.match(r, /parity tools/);
	assert.match(r, /shell tools disabled/i);
check("README documents dual models, mcp, parity policy", () => {
  const r = src("README.md");
  assert.match(r, /muse-spark-1.3-contributor/);
  assert.match(r, /muse-wonder-1.0-contributor/);
  assert.match(r, /META_MODEL/);
  assert.match(r, /parity tools/);
  assert.match(r, /shell tools disabled/i);
});
check("skills + commands + swarm present", () => {
	assert.ok(
		fs.existsSync(path.join(DIR, "skills", "hypernexus", "SKILL.md")),
		"skills/hypernexus/SKILL.md",
	);
	assert.ok(
		fs.existsSync(path.join(DIR, "commands", "hn-status.md")),
		"commands/hn-status.md",
	);
	assert.ok(
		fs.existsSync(path.join(DIR, "commands", "hn-swarm.md")),
		"commands/hn-swarm.md",
	);
	assert.ok(
		fs.existsSync(path.join(DIR, "commands", "hn-report.md")),
		"commands/hn-report.md",
	);
	assert.ok(
		fs.existsSync(
			path.join(DIR, "skills", "hypernexus-orchestrator", "SKILL.md"),
		),
		"skills/hypernexus-orchestrator/SKILL.md",
	);
	assert.ok(
		fs.existsSync(path.join(DIR, "agent", "swarm-leader.md")),
		"agent/swarm-leader.md",
	);
	assert.ok(
		fs.existsSync(path.join(DIR, "agent", "swarm-worker.md")),
		"agent/swarm-worker.md",
	);
	assert.ok(
		fs.existsSync(path.join(DIR, "prompt-overlay.md")),
		"prompt-overlay.md",
	);
});
check("no shell tool names in mcp/connection config", () => {
	const all = src("mcp.json") + src("connection.json");
	assert.ok(
		!/"bash"|"powershell"/.test(all),
		"shell tool names must not appear in config",
	);
});
check("full command set (14 hn-commands)", () => {
	for (const c of [
		"hn-context",
		"hn-report",
		"hn-search",
		"hn-session",
		"hn-status",
		"hn-store",
		"hn-swarm",
		"hn-tools",
		"hn-plan",
		"hn-purge",
		"hn-remember",
		"hn-restore",
		"hn-summary",
		"hn-orchestrate",
	]) {
		assert.ok(
			fs.existsSync(path.join(DIR, "commands", c + ".md")),
			"commands/" + c + ".md",
		);
	}
});
check("full skill set (4 skills)", () => {
	for (const s of [
		"hypernexus",
		"hypernexus-orchestrator",
		"hypernexus-ops",
		"hypernexus-workflows",
	]) {
		assert.ok(
			fs.existsSync(path.join(DIR, "skills", s, "SKILL.md")),
			"skills/" + s + "/SKILL.md",
		);
	}
});
check("lifecycle hooks + manifest wire 3 events, fail-open", () => {
	assert.ok(
		fs.existsSync(path.join(DIR, "hooks", "hn-hook.mjs")),
		"hooks/hn-hook.mjs",
	);
	assert.ok(
		fs.existsSync(path.join(DIR, "hooks", "hn-pre-tool.mjs")),
		"hooks/hn-pre-tool.mjs",
	);
	const m = JSON.parse(src("hooks/hooks.json"));
	for (const ev of ["SessionStart", "PreToolUse", "PostToolUse"]) {
		assert.ok(m.hooks[ev] && m.hooks[ev].length > 0, "hooks.json wires " + ev);
	}
	const hook = src("hooks/hn-hook.mjs");
	assert.match(hook, /SessionStart/);
	assert.match(hook, /PreToolUse/);
	assert.match(hook, /PostToolUse/);
	assert.match(hook, /fail-open/);
	assert.match(hook, /AbortSignal\.timeout/);
});
check("parity extras present (rules, swarm block, preferred tools)", () => {
	assert.ok(
		fs.existsSync(path.join(DIR, "rules", "hypernexus-parity.md")),
		"rules/hypernexus-parity.md",
	);
	assert.ok(
		fs.existsSync(path.join(DIR, "swarm-prompt-block.md")),
		"swarm-prompt-block.md",
	);
	assert.ok(
		fs.existsSync(path.join(DIR, "preferred-tools.md")),
		"preferred-tools.md",
	);
});
check("installer manages the full surface", () => {
	const i = src("install.mjs");
	for (const f of [
		"commands/hn-plan.md",
		"skills/hypernexus-ops/SKILL.md",
		"hooks/hn-hook.mjs",
		"rules/hypernexus-parity.md",
		"swarm-prompt-block.md",
	]) {
		assert.ok(i.includes(f), "install FILES covers " + f);
	}
});
if (process.argv.includes("--live")) {
	const health = await (await fetch("http://127.0.0.1:7778/health")).json();
	assert.equal(health.ok, true);
	process.stdout.write("PASS live kernel health (" + health.version + ")\n");
	passed += 1;
  const health = await (await fetch("http://127.0.0.1:7778/health")).json();
  assert.equal(health.ok, true);
  process.stdout.write("PASS live kernel health (" + health.version + ")\n");
  passed += 1;
  const c = JSON.parse(src("connection.json"));
  const key = execFileSync(process.execPath, [path.join(DIR, "bin", "meta-muse-key.mjs")], { encoding: "utf8" }).trim();
  assert.ok(key.length > 10, "minted key required for live PONG");
  for (const model of [c.model, c.altModel]) {
    const res = await fetch(c.baseUrl + "/chat/completions", {
      method: "POST",
      headers: { "Content-Type": "application/json", Authorization: "Bearer " + key },
      body: JSON.stringify({ model, messages: [{ role: "user", content: "PONG" }], max_tokens: 8 }),
    });
    assert.equal(res.status, 200, "PONG " + model + " must be 200 via proxy");
    const j = await res.json();
    assert.ok(j.choices && j.choices.length, "PONG " + model + " needs choices");
    process.stdout.write("PASS live PONG 200 " + model + "\n");
    passed += 1;
  }
}
process.stdout.write("RESULT pass=" + passed + " fail=0\n");
