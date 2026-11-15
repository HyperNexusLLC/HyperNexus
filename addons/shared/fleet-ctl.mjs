#!/usr/bin/env node
/**
 * fleet-ctl.mjs -- Autonomous 33-Harness Multi-Session Controller for HyperNexus.
 * ================================================================================
 * Enables any main coordinator session inside any of the 33 supported harnesses
 * to discover, spawn/register, dispatch tasks to, monitor, and collect status
 * reports from worker sessions inside the same harness or across all 33 harnesses.
 *
 * Supported $MODEL targets (native Meta OAuth via pi/muse auth stores + kernel /v1):
 *   - meta/muse-wonder-1.0-contributor
 *   - meta/muse-spark-1.3-contributor
 *
 * Commands:
 *   node addons/shared/fleet-ctl.mjs matrix
 *   node addons/shared/fleet-ctl.mjs doctor [--live]
 *   node addons/shared/fleet-ctl.mjs register --id <sid> --harness <harness> [--model <model>] [--role coordinator|worker]
 *   node addons/shared/fleet-ctl.mjs sessions [--harness <harness>]
 *   node addons/shared/fleet-ctl.mjs assign --from <coord-id> --to <worker-id> [--harness <harness>] [--model <model>] --task "..."
 *   node addons/shared/fleet-ctl.mjs broadcast --from <coord-id> [--harness <harness|*>] [--model <model>] --task "..."
 *   node addons/shared/fleet-ctl.mjs inbox --id <worker-id>
 *   node addons/shared/fleet-ctl.mjs report --from <worker-id> --to <coord-id> [--in-reply-to <msg-id>] [--status DONE|BLOCKED|INFO] --text "..."
 *   node addons/shared/fleet-ctl.mjs collect --id <coord-id> [--harness <harness>]
 *   node addons/shared/fleet-ctl.mjs self-test
 *
 * Zero native shell tool schemas or secret values are ever emitted (Meta 403 guard).
 */

import fs from "node:fs";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

// Ensure loopback sidecars (:7778, :7779, :9222) bypass ambient HTTP_PROXY in sandboxed shells.
for (const _k of ["NO_PROXY", "no_proxy"]) {
  const _cur = process.env[_k] || "";
  const _need = ["127.0.0.1", "localhost", "::1"].filter((h) => !_cur.includes(h));
  if (_need.length) process.env[_k] = _cur ? `${_cur},${_need.join(",")}` : _need.join(",");
}

const HERE = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(HERE, "..", "..");
const ADDONS_DIR = path.join(REPO_ROOT, "addons");
const BASE = (process.env.HYPERNEXUS_URL || "http://127.0.0.1:7778").replace(/\/$/, "");
const TIMEOUT_MS = Number(process.env.HN_TIMEOUT_MS || 20000);

export const MODELS = [
  "meta/muse-wonder-1.0-contributor",
  "meta/muse-spark-1.3-contributor",
];

export const HARNESS_MATRIX_33 = [
  { id: "pi-cli", addon: "pi", kind: "cli" },
  { id: "copilot-cli", addon: "copilot-cli", kind: "cli" },
  { id: "opencode-cli", addon: "opencode", kind: "cli" },
  { id: "codex-cli", addon: "codex-cli", kind: "cli" },
  { id: "claude-cli", addon: "claude-code", kind: "cli" },
  { id: "muse-cli", addon: "muse-code", kind: "cli" },
  { id: "codewhale-cli", addon: "codewhale", kind: "cli" },
  { id: "mini-swe-agent-cli", addon: "mini-swe-agent", kind: "cli" },
  { id: "jcode-cli", addon: "jcode", kind: "cli" },
  { id: "maki-cli", addon: "maki", kind: "cli" },
  { id: "prime-agent-cli", addon: "prime-agent", kind: "cli" },
  { id: "freebuff-cli", addon: "freebuff", kind: "cli" },
  { id: "crush-cli", addon: "crush", kind: "cli" },
  { id: "droid", addon: "droid", kind: "cli" },
  { id: "hax-cli", addon: "hax", kind: "cli" },
  { id: "reasonix-cli", addon: "reasonix", kind: "cli" },
  { id: "open-interpreter-cli", addon: "open-interpreter", kind: "cli" },
  { id: "grok-cli", addon: "grok", kind: "cli" },
  { id: "codex-gui", addon: "codex-gui", kind: "gui" },
  { id: "claude-gui", addon: "claude-gui", kind: "gui" },
  { id: "openwebui-gui", addon: "openwebui-gui", kind: "gui" },
  { id: "deepseek-harness-gui", addon: "deepseek-harness-gui", kind: "gui" },
  { id: "mimocode-gui", addon: "mimocode-gui", kind: "gui" },
  { id: "antigravity-gui", addon: "antigravity-gui", kind: "gui" },
  { id: "juggler-gui", addon: "juggler-gui", kind: "gui" },
  { id: "openchamber-gui", addon: "openchamber-gui", kind: "gui" },
  { id: "paseo-gui", addon: "paseo-gui", kind: "gui" },
  { id: "paradev-gui", addon: "paradev-gui", kind: "gui" },
  { id: "omnigent-gui", addon: "omnigent-gui", kind: "gui" },
  { id: "opencode-gui", addon: "opencode-gui", kind: "gui" },
  { id: "t3code-gui", addon: "t3code-gui", kind: "gui" },
  { id: "conductor-gui", addon: "conductor-gui", kind: "gui" },
  { id: "cursor-glass-gui", addon: "cursor-glass-gui", kind: "gui" },
];

export function resolveHarness(input) {
  if (!input || input === "*") return null;
  const norm = input.trim().toLowerCase();
  return (
    HARNESS_MATRIX_33.find((h) => h.id === norm || h.addon === norm) || {
      id: norm,
      addon: norm,
      kind: norm.endsWith("-gui") ? "gui" : "cli",
    }
  );
}

function opt(name) {
  const i = process.argv.indexOf(name);
  return i >= 0 && process.argv[i + 1] && !process.argv[i + 1].startsWith("--")
    ? process.argv[i + 1]
    : null;
}

function out(obj) {
  process.stdout.write(JSON.stringify(obj, null, 2) + "\n");
}

function fail(msg) {
  process.stderr.write(`[fleet-ctl] FAIL: ${msg}\n`);
  process.exit(1);
}

async function kernelReq(method, endpoint, body) {
  const r = await fetch(BASE + endpoint, {
    method,
    headers: { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
    signal: AbortSignal.timeout(TIMEOUT_MS),
  });
  const text = await r.text();
  let data = null;
  try { data = JSON.parse(text); } catch { data = { raw: text.slice(0, 400) }; }
  return { status: r.status, ok: r.ok, data };
}

async function scratchSet(key, obj) {
  const r = await kernelReq("POST", "/api/memory/scratchpad/set", {
    key,
    value: JSON.stringify(obj),
  });
  if (!r.ok) throw new Error(`scratchpad set failed (HTTP ${r.status})`);
}

async function scratchMap() {
  const r = await kernelReq("GET", "/api/memory/scratchpad/get");
  if (!r.ok) throw new Error(`scratchpad get failed (HTTP ${r.status})`);
  return r.data?.scratchpad || {};
}

function scratchRows(map, prefix) {
  const rows = [];
  for (const [k, v] of Object.entries(map)) {
    if (!k.startsWith(prefix)) continue;
    try { rows.push(JSON.parse(v)); } catch { /* ignore */ }
  }
  return rows;
}

export function inspectHarnessSurface(entry) {
  const dir = path.join(ADDONS_DIR, entry.addon);
  const exists = (rel) => fs.existsSync(path.join(dir, rel));
  const files = fs.existsSync(dir) ? fs.readdirSync(dir) : [];
  const metaDocFile = files.find((f) => f.startsWith("meta-model."));
  const metaText = metaDocFile ? fs.readFileSync(path.join(dir, metaDocFile), "utf8") : "";
  return {
    harness: entry.id,
    addon: entry.addon,
    kind: entry.kind,
    installer: exists("install.mjs") || exists("install.py") || exists("install.js"),
    minterShim: exists("bin/meta-muse-key.mjs"),
    mcpConfig:
      files.some((f) => f === "mcp.json" || f === "mcp_config.json" || /^mcp\..+\.(json|jsonc|snippet|toml)$/.test(f)) ||
      exists("plugin/hypernexus/.mcp.json") ||
      exists("plugin/hypernexus/mcp.json"),
    metaDoc: Boolean(metaDocFile),
    dualModelWonder: metaText.includes("muse-wonder-1.0-contributor"),
    dualModelSpark: metaText.includes("muse-spark-1.3-contributor"),
    swarmSurface:
      exists("swarm-prompt-block.md") ||
      exists("swarm.mjs") ||
      exists("agent/swarm-leader.md") ||
      exists("skills/hn-swarm/SKILL.md"),
    models: MODELS,
  };
}

async function cmdMatrix() {
  const rows = HARNESS_MATRIX_33.map(inspectHarnessSurface);
  const ready = rows.filter(
    (r) => r.installer && r.minterShim && r.mcpConfig && r.metaDoc && r.dualModelWonder && r.dualModelSpark && r.swarmSurface
  );
  out({
    ok: ready.length === HARNESS_MATRIX_33.length,
    totalHarnesses: HARNESS_MATRIX_33.length,
    readyHarnesses: ready.length,
    models: MODELS,
    pairsTotal: HARNESS_MATRIX_33.length * MODELS.length,
    harnesses: rows,
  });
}

async function cmdDoctor() {
  const live = process.argv.includes("--live");
  const rows = HARNESS_MATRIX_33.map(inspectHarnessSurface);
  const surfaceGaps = rows.filter(
    (r) => !(r.installer && r.minterShim && r.mcpConfig && r.metaDoc && r.dualModelWonder && r.dualModelSpark && r.swarmSurface)
  );
  const report = {
    ok: surfaceGaps.length === 0,
    matrixCount: rows.length,
    models: MODELS,
    surfaceGaps,
  };
  if (live) {
    const minter = spawnSync(
      process.execPath,
      [path.join(ADDONS_DIR, "shared", "bin", "meta-muse-key.mjs"), "--doctor"],
      { encoding: "utf8", timeout: 30000 }
    );
    report.oauthDoctorExit = minter.status;
    report.oauthHealthy = minter.status === 0;
    const [health, modelsRes, docRes] = await Promise.all([
      kernelReq("GET", "/health"),
      kernelReq("GET", "/v1/models"),
      kernelReq("GET", "/api/harness/doctor"),
    ]);
    report.kernelHealth = { status: health.status, version: health.data?.version || null };
    const modelIds = (modelsRes.data?.data || []).map((m) => m.id);
    report.kernelModels = MODELS.every((m) => modelIds.includes(m));
    report.kernelHarnessDoctor = docRes.data?.data?.counts || null;
    report.ok =
      report.ok &&
      report.oauthHealthy &&
      health.ok &&
      report.kernelModels &&
      (docRes.data?.data?.counts?.partial ?? 0) === 0;
  }
  out(report);
  if (!report.ok) process.exit(1);
}

async function cmdRegister() {
  const id = opt("--id");
  const hIn = opt("--harness") || "pi-cli";
  if (!id) fail("register requires --id <session-id>");
  const resolved = resolveHarness(hIn);
  const model = opt("--model") || MODELS[0];
  const role = opt("--role") || "worker";
  const rec = {
    id,
    harness: resolved.id,
    addon: resolved.addon,
    model,
    role,
    thread: opt("--thread") || id,
    transport: "bus",
    ts: Date.now(),
  };
  await scratchSet(`bus:reg:${id}`, rec);
  out({ ok: true, registered: rec });
}

async function cmdSessions() {
  const filterHarness = opt("--harness");
  const resolved = filterHarness ? resolveHarness(filterHarness) : null;
  const map = await scratchMap();
  let sessions = scratchRows(map, "bus:reg:");
  if (resolved) {
    sessions = sessions.filter((s) => s.harness === resolved.id || s.addon === resolved.addon || s.harness === filterHarness);
  }
  out({ ok: true, count: sessions.length, filter: resolved ? resolved.id : null, sessions });
}

async function cmdAssign() {
  const from = opt("--from") || "fleet-main";
  const to = opt("--to");
  const task = opt("--task") || opt("--text");
  if (!to) fail("assign requires --to <worker-session-id>");
  if (!task) fail("assign requires --task \"...\"");
  const hIn = opt("--harness");
  const resolved = hIn ? resolveHarness(hIn) : null;
  const model = opt("--model") || MODELS[0];
  const map = await scratchMap();
  if (!map[`bus:reg:${to}`] && resolved) {
    await scratchSet(`bus:reg:${to}`, {
      id: to,
      harness: resolved.id,
      addon: resolved.addon,
      model,
      role: "worker",
      thread: to,
      transport: "bus",
      ts: Date.now(),
    });
  }
  const msgId = `bm-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`;
  const msg = {
    msg: msgId,
    from,
    to,
    harness: resolved ? resolved.id : undefined,
    model,
    text: task,
    ts: Date.now(),
  };
  await scratchSet(`bus:msg:${msgId}`, msg);
  out({ ok: true, assigned: msg });
}

async function cmdBroadcast() {
  const from = opt("--from") || "fleet-main";
  const targetHarness = opt("--harness") || "*";
  const task = opt("--task") || opt("--text");
  if (!task) fail("broadcast requires --task \"...\"");
  const model = opt("--model") || MODELS[0];
  const map = await scratchMap();
  if (targetHarness === "*") {
    const msgId = `bm-${Date.now().toString(36)}-all`;
    const msg = { msg: msgId, from, to: "*", model, text: task, ts: Date.now() };
    await scratchSet(`bus:msg:${msgId}`, msg);
    out({ ok: true, broadcast: "*", msg: msgId });
    return;
  }
  const resolved = resolveHarness(targetHarness);
  const targets = scratchRows(map, "bus:reg:").filter(
    (s) => (s.harness === resolved.id || s.addon === resolved.addon) && s.id !== from
  );
  const sent = [];
  for (const t of targets) {
    const msgId = `bm-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`;
    await scratchSet(`bus:msg:${msgId}`, {
      msg: msgId,
      from,
      to: t.id,
      harness: resolved.id,
      model,
      text: task,
      ts: Date.now(),
    });
    sent.push({ to: t.id, msg: msgId });
  }
  out({ ok: true, harness: resolved.id, count: sent.length, sent });
}

async function cmdInbox() {
  const id = opt("--id");
  if (!id) fail("inbox requires --id <session-id>");
  const map = await scratchMap();
  const outs = scratchRows(map, "bus:out:");
  const replied = new Set(outs.map((o) => o.inReplyTo).filter(Boolean));
  const messages = scratchRows(map, "bus:msg:").filter(
    (m) => (m.to === id || m.to === "*") && (!replied.has(m.msg) || m.to === "*")
  );
  out({ ok: true, id, pending: messages.length, messages });
}

async function cmdReport() {
  const from = opt("--from");
  const to = opt("--to") || "fleet-main";
  const text = opt("--text") || opt("--report");
  const inReplyTo = opt("--in-reply-to") || "";
  const status = (opt("--status") || "DONE").toUpperCase();
  if (!from) fail("report requires --from <worker-id>");
  if (!text) fail("report requires --text \"...\"");
  if (!["DONE", "BLOCKED", "INFO"].includes(status)) fail("--status must be DONE|BLOCKED|INFO");
  const outId = `bo-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`;
  const rec = { out: outId, from, to, inReplyTo, status, text, ts: Date.now() };
  await scratchSet(`bus:out:${outId}`, rec);
  out({ ok: true, reported: rec });
}

async function cmdCollect() {
  const id = opt("--id") || "fleet-main";
  const hFilter = opt("--harness");
  const resolved = hFilter ? resolveHarness(hFilter) : null;
  const map = await scratchMap();
  const regs = new Map(scratchRows(map, "bus:reg:").map((r) => [r.id, r]));
  let sent = scratchRows(map, "bus:msg:").filter((m) => m.from === id);
  let reports = scratchRows(map, "bus:out:").filter((o) => o.to === id);
  if (resolved) {
    sent = sent.filter((m) => m.harness === resolved.id || regs.get(m.to)?.harness === resolved.id);
    reports = reports.filter((o) => regs.get(o.from)?.harness === resolved.id);
  }
  const repliedIds = new Set(reports.map((r) => r.inReplyTo).filter(Boolean));
  const pending = sent.filter((m) => m.to !== "*" && !repliedIds.has(m.msg));
  out({
    ok: true,
    coordinator: id,
    dispatched: sent.length,
    completedReports: reports.length,
    pendingWorkers: pending.length,
    reports,
    pending,
  });
}

async function cmdSelfTest() {
  const runId = Date.now().toString(36);
  const coord = `coord-${runId}`;
  const w1 = `w-wonder-${runId}`;
  const w2 = `w-spark-${runId}`;
  await scratchSet(`bus:reg:${coord}`, {
    id: coord,
    harness: "antigravity-gui",
    model: MODELS[0],
    role: "coordinator",
    ts: Date.now(),
  });
  await scratchSet(`bus:reg:${w1}`, {
    id: w1,
    harness: "pi-cli",
    model: MODELS[0],
    role: "worker",
    ts: Date.now(),
  });
  await scratchSet(`bus:reg:${w2}`, {
    id: w2,
    harness: "codex-gui",
    model: MODELS[1],
    role: "worker",
    ts: Date.now(),
  });
  const m1 = `bm-${runId}-1`;
  const m2 = `bm-${runId}-2`;
  await scratchSet(`bus:msg:${m1}`, { msg: m1, from: coord, to: w1, harness: "pi-cli", model: MODELS[0], text: "verify wonder parity", ts: Date.now() });
  await scratchSet(`bus:msg:${m2}`, { msg: m2, from: coord, to: w2, harness: "codex-gui", model: MODELS[1], text: "verify spark parity", ts: Date.now() });

  await scratchSet(`bus:out:bo-${runId}-1`, { out: `bo-${runId}-1`, from: w1, to: coord, inReplyTo: m1, status: "DONE", text: "pi-cli wonder OK", ts: Date.now() });
  await scratchSet(`bus:out:bo-${runId}-2`, { out: `bo-${runId}-2`, from: w2, to: coord, inReplyTo: m2, status: "DONE", text: "codex-gui spark OK", ts: Date.now() });

  const map = await scratchMap();
  const reports = scratchRows(map, "bus:out:").filter((o) => o.to === coord);
  if (reports.length !== 2) fail(`expected 2 worker reports, got ${reports.length}`);
  out({ ok: true, coordinator: coord, workers: [w1, w2], reportsCollected: reports.length });
}

const isMain = process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);
if (isMain) {
  const cmd = process.argv[2];
  const handlers = {
    matrix: cmdMatrix,
    doctor: cmdDoctor,
    register: cmdRegister,
    sessions: cmdSessions,
    assign: cmdAssign,
    broadcast: cmdBroadcast,
    inbox: cmdInbox,
    report: cmdReport,
    collect: cmdCollect,
    "self-test": cmdSelfTest,
  };
  if (!handlers[cmd]) {
    out({
      usage: "node addons/shared/fleet-ctl.mjs <matrix|doctor|register|sessions|assign|broadcast|inbox|report|collect|self-test>",
      harnesses: HARNESS_MATRIX_33.length,
      models: MODELS,
    });
    process.exit(cmd === "--help" || cmd === "-h" ? 0 : 1);
  }
  handlers[cmd]().catch((e) => fail(e.message || String(e)));
}
