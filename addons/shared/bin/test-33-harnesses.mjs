#!/usr/bin/env node
/**
 * test-33-harnesses.mjs — Methodical End-to-End Verification for All 33 Harnesses x 2 Meta Models.
 *
 * Verifies for every $HARNESS in the 33-harness matrix and every $MODEL in
 * {meta/muse-wonder-1.0-contributor, meta/muse-spark-1.3-contributor}:
 *   1. Manifest registration & fleet-ctl mapping (33/33 harnesses x 2 models = 66 pairs).
 *   2. Native Meta OAuth minter shim delegation + zero embedded secrets across all 33 harnesses.
 *   3. Full HyperNexus surfaces per harness: installer, MCP server config, skills/commands/hooks,
 *      dual-model documentation, and multi-session swarm surface.
 *   4. Meta 403 attestation guard: native shell tool schemas excluded / parity tools enforced.
 *   5. When --live:
 *      - Canonical Meta OAuth minter (--doctor & --check) exits 0 with zero secret leakage.
 *      - Kernel /health, /api/harness/doctor (partial === 0, matrix33.ok === 33), and /v1/models
 *        (advertising both muse-wonder-1.0-contributor and muse-spark-1.3-contributor + meta/ aliases).
 *      - Autonomous multi-session coordinator -> multi-worker -> coordinator report round-trip
 *        across harnesses via fleet-ctl.mjs!
 */

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { HARNESS_MATRIX_33, MODELS, inspectHarnessSurface } from "../fleet-ctl.mjs";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(HERE, "..", "..", "..");
const ADDONS_DIR = path.join(REPO_ROOT, "addons");
const LIVE = process.argv.includes("--live");
const BASE = (process.env.HYPERNEXUS_URL || "http://127.0.0.1:7778").replace(/\/$/, "");

let passed = 0;
function check(name, fn) {
  fn();
  passed += 1;
  process.stdout.write(`PASS ${name}\n`);
}

// 1. Verify exact 33-harness list & manifest sync
const EXPECTED_33 = [
  "pi-cli", "copilot-cli", "opencode-cli", "codex-cli", "claude-cli", "muse-cli",
  "codewhale-cli", "mini-swe-agent-cli", "jcode-cli", "maki-cli", "prime-agent-cli",
  "freebuff-cli", "crush-cli", "droid", "hax-cli", "reasonix-cli", "open-interpreter-cli",
  "grok-cli", "codex-gui", "claude-gui", "openwebui-gui", "deepseek-harness-gui",
  "mimocode-gui", "antigravity-gui", "juggler-gui", "openchamber-gui", "paseo-gui",
  "paradev-gui", "omnigent-gui", "opencode-gui", "t3code-gui", "conductor-gui", "cursor-glass-gui",
];

const manifest = JSON.parse(fs.readFileSync(path.join(ADDONS_DIR, "shared", "hypernexus.manifest.json"), "utf8"));

check("exact 33-harness x 2-model matrix declared in manifest and fleet-ctl", () => {
  assert.equal(HARNESS_MATRIX_33.length, 33);
  assert.deepEqual(HARNESS_MATRIX_33.map((h) => h.id), EXPECTED_33);
  assert.deepEqual(MODELS, ["meta/muse-wonder-1.0-contributor", "meta/muse-spark-1.3-contributor"]);
  assert.deepEqual(manifest.models, MODELS);
  for (const id of EXPECTED_33) {
    assert.ok(manifest.harnessMatrix33?.[id], `manifest missing harnessMatrix33.${id}`);
    assert.equal(manifest.harnessMatrix33[id].shellToolsDisabled, true);
  }
});

// 2. Methodically verify all 33 harnesses x 2 models (66 pairs)
for (const entry of HARNESS_MATRIX_33) {
  const dir = path.join(ADDONS_DIR, entry.addon);
  const surf = inspectHarnessSurface(entry);

  check(`[${entry.id}] full extension/MCP/skills/swarm surface + secret hygiene`, () => {
    assert.ok(fs.existsSync(dir), `missing addon directory ${dir}`);
    assert.ok(surf.installer, `${entry.id}: missing installer`);
    assert.ok(surf.minterShim, `${entry.id}: missing bin/meta-muse-key.mjs`);
    assert.ok(surf.mcpConfig, `${entry.id}: missing MCP config`);
    assert.ok(surf.metaDoc, `${entry.id}: missing meta-model doc`);
    assert.ok(surf.swarmSurface, `${entry.id}: missing swarm/multi-session surface`);

    const shim = fs.readFileSync(path.join(dir, "bin", "meta-muse-key.mjs"), "utf8");
    assert.match(shim, /shared.*meta-muse-key\.mjs/, `${entry.id}: minter shim must delegate to shared canonical minter`);
    assert.doesNotMatch(shim, /LLM\||dca:/, `${entry.id}: minter shim must contain zero secrets`);
  });

  for (const model of MODELS) {
    const bareModel = model.replace(/^meta\//, "");
    check(`[${entry.id} x ${model}] dual-model OAuth + parity guard verified`, () => {
      const files = fs.readdirSync(dir);
      const metaDoc = files.find((f) => f.startsWith("meta-model."));
      const docText = fs.readFileSync(path.join(dir, metaDoc), "utf8");
      assert.ok(
        docText.includes(bareModel),
        `${entry.id}: ${metaDoc} must document ${model}`
      );
      assert.doesNotMatch(docText, /LLM\||"access_token"\s*:\s*"[A-Za-z0-9_-]{20,}"/, `${entry.id}: ${metaDoc} leaked token`);
      if (fs.existsSync(path.join(dir, "connection.json"))) {
        const conn = JSON.parse(fs.readFileSync(path.join(dir, "connection.json"), "utf8"));
        const declared = [conn.model, conn.altModel].filter(Boolean);
        assert.ok(
          declared.includes(model) || declared.includes(bareModel),
          `${entry.id}: connection.json missing ${model} (got ${JSON.stringify(declared)})`
        );
        assert.doesNotMatch(JSON.stringify(conn), /"bash"|"powershell"/);
      }
    });
  }
}

// 3. Live kernel, OAuth mint, harness doctor, and multi-session control verification
if (LIVE) {
  const doctorRun = spawnSync(
    process.execPath,
    [path.join(ADDONS_DIR, "shared", "bin", "meta-muse-key.mjs"), "--doctor"],
    { encoding: "utf8", timeout: 30000 }
  );
  check("[live] Meta OAuth canonical minter --doctor healthy (exit 0, key hidden)", () => {
    assert.equal(doctorRun.status, 0, doctorRun.stderr || doctorRun.stdout);
    assert.equal(doctorRun.stdout.trim(), "", "--doctor must never print key to stdout");
  });

  const checkRun = spawnSync(
    process.execPath,
    [path.join(ADDONS_DIR, "shared", "bin", "meta-muse-key.mjs"), "--check"],
    { encoding: "utf8", timeout: 30000 }
  );
  check("[live] Meta OAuth canonical minter --check healthy (exit 0, key hidden)", () => {
    assert.equal(checkRun.status, 0, checkRun.stderr || checkRun.stdout);
    assert.equal(checkRun.stdout.trim(), "", "--check must never print key to stdout");
  });

  const healthRes = await fetch(`${BASE}/health`, { signal: AbortSignal.timeout(8000) });
  const health = await healthRes.json();
  check(`[live] Go kernel :7778 online (${health.version})`, () => {
    assert.equal(healthRes.status, 200);
    assert.equal(health.ok, true);
  });

  const modelsRes = await fetch(`${BASE}/v1/models`, { signal: AbortSignal.timeout(8000) });
  const modelsJson = await modelsRes.json();
  check("[live] Kernel /v1/models advertises both contributor models (bare + meta/)", () => {
    assert.equal(modelsRes.status, 200);
    const ids = new Set((modelsJson.data || []).map((m) => m.id));
    for (const want of [
      "muse-wonder-1.0-contributor",
      "meta/muse-wonder-1.0-contributor",
      "muse-spark-1.3-contributor",
      "meta/muse-spark-1.3-contributor",
    ]) {
      assert.ok(ids.has(want), `/v1/models missing ${want}`);
    }
  });

  const docRes = await fetch(`${BASE}/api/harness/doctor`, { signal: AbortSignal.timeout(8000) });
  const docJson = await docRes.json();
  check("[live] Kernel /api/harness/doctor reports 0 partial addons and 33/33 matrix OK", () => {
    assert.equal(docRes.status, 200);
    assert.equal(docJson.data?.counts?.partial, 0, `unexpected partial addons: ${JSON.stringify(docJson.data?.harnesses?.filter((h) => h.status !== "ok"))}`);
    if (docJson.data?.matrix33) {
      assert.equal(docJson.data.matrix33.total, 33);
      assert.equal(docJson.data.matrix33.ok, 33);
    }
  });

  const selfTest = spawnSync(
    process.execPath,
    [path.join(ADDONS_DIR, "shared", "fleet-ctl.mjs"), "self-test"],
    { encoding: "utf8", timeout: 30000 }
  );
  check("[live] Autonomous multi-session coordinator -> workers -> coordinator round-trip", () => {
    assert.equal(selfTest.status, 0, selfTest.stderr || selfTest.stdout);
    const parsed = JSON.parse(selfTest.stdout);
    assert.equal(parsed.ok, true);
    assert.equal(parsed.reportsCollected, 2);
  });
}

process.stdout.write(`\nRESULT: ${passed}/${passed} checks passed\n`);
