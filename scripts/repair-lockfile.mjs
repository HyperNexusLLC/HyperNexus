#!/usr/bin/env node
// scripts/repair-lockfile.mjs — pnpm-lock.yaml corruption check/repair (IDEAS.md 2026-12-08 #3)
//
// WHY THIS EXISTS: racing lanes merge pnpm-lock.yaml both-sides and produce
// corruption classes this repo has now hit repeatedly:
//   1. duplicate importer/dependency keys (merged-both-sides debris)
//   2. mid-literal splices (a string cut in half mid-line by a merge)
//   3. null debris / trailing half-lines from conflict-marker removal
// The repair recipe below was proven against a real 1.2MB-file corruption on
// 2026-12-07 (manual recovery): a TOLERANT parse catches duplicate keys
// without throwing, and re-emitting from the resolved value drops the dupes
// (emitting from the AST would PRESERVE them — do not "fix" this to
// doc.toString(); that is exactly the trap that kept the dupes alive).
//
// Modes:
//   node scripts/repair-lockfile.mjs --check          validate only; exit 2 on corruption
//   node scripts/repair-lockfile.mjs                  backup + repair + validate
//   node scripts/repair-lockfile.mjs --install        also run `pnpm install` to reconcile
//   node scripts/repair-lockfile.mjs --file <path>    target another workspace lockfile
//
// Hard syntax corruption (mid-literal splices) is NOT auto-rewritten — that
// path destroyed enough structure that the safe recovery is git restore +
// pnpm install, and this tool says so instead of guessing.

import { readFileSync, writeFileSync, copyFileSync, existsSync } from "node:fs";
import { execSync } from "node:child_process";
import { resolve } from "node:path";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
let YAML;
try {
  // Prefer the workspace yaml package (what pnpm itself uses); fall back to js-yaml.
  YAML = require("yaml");
} catch {
  try {
    YAML = require("js-yaml");
  } catch {
    console.error("repair-lockfile: need the `yaml` or `js-yaml` package on the resolution path");
    process.exit(1);
  }
}

const args = process.argv.slice(2);
const checkOnly = args.includes("--check");
const doInstall = args.includes("--install");
const fileIdx = args.indexOf("--file");
const lockfile = resolve(fileIdx >= 0 ? args[fileIdx + 1] : "pnpm-lock.yaml");

if (!existsSync(lockfile)) {
  console.error(`repair-lockfile: no such file: ${lockfile}`);
  process.exit(1);
}

const src = readFileSync(lockfile, "utf8");

// ---- detection pass: STRICT parse counts duplicate keys; the tolerant parse
// (uniqueKeys:false) SUPPRESSES those errors entirely rather than recording
// them, so detection must not use it (learned by fixture test: the tolerant
// pass reported "OK" on a file with two react: keys).
let duplicateKeys = 0;
try {
  const strict = YAML.parseDocument(src, { uniqueKeys: true });
  duplicateKeys = (strict.errors ?? []).filter((e) => /duplicated key|keys must be unique/i.test(String(e.message))).length;
} catch {
  // hard corruption handled by the tolerant pass below
}

// ---- repair-parse: tolerant parse gets PAST the duplicates without throwing.
let doc;
try {
  doc = YAML.parseDocument(src, { uniqueKeys: false });
  const errs = doc.errors ?? [];
  if (errs.length > 0) {
    // Errors here are hard syntax corruption (splices, broken lits) — the
    // tolerant pass already forgave duplicate keys.
    console.error("repair-lockfile: HARD SYNTAX CORRUPTION (merge splices) — not auto-repairable.");
    console.error("Proven recovery: git checkout HEAD -- pnpm-lock.yaml  (or git restore)");
    console.error("then run `pnpm install` to regenerate lockfile content from manifests.");
    for (const e of errs.slice(0, 5)) console.error("  -", e.message?.split("\n")[0]);
    process.exit(checkOnly ? 2 : 3);
  }
} catch (e) {
  console.error("repair-lockfile: YAML PARSE FAILED — hard syntax corruption.");
  console.error("Proven recovery: git restore pnpm-lock.yaml && pnpm install");
  console.error(String(e.message ?? e).split("\n")[0]);
  process.exit(checkOnly ? 2 : 3);
}

// ---- structural sanity: Node-side parse of the resolved value
const value = doc.toJS();
const importers = value?.importers ?? {};
const importerCount = Object.keys(importers).length;
if (importerCount === 0) {
  console.error("repair-lockfile: parse OK but importers=0 — file is structurally empty. Recovery: git restore + pnpm install.");
  process.exit(checkOnly ? 2 : 3);
}

if (checkOnly) {
  if (duplicateKeys > 0) {
    console.error(`repair-lockfile --check: ${duplicateKeys} duplicate-key error(s) in ${lockfile} — run without --check to repair.`);
    process.exit(2);
  }
  console.log(`repair-lockfile --check: OK (${importerCount} importers, no duplicate keys)`);
  process.exit(0);
}

if (duplicateKeys === 0) {
  console.log(`repair-lockfile: nothing to repair (${importerCount} importers, no duplicate keys). Use --check for CI.`);
  process.exit(0);
}

// ---- repair pass
console.log(`repair-lockfile: ${duplicateKeys} duplicate-key error(s); repairing…`);
copyFileSync(lockfile, `${lockfile}.backup-${Date.now()}`);
console.log(`  backup written: ${lockfile}.backup-${Date.now()} (timestamped copy beside the file)`);

// Emit from the RESOLVED VALUE, not the AST: that is what drops duplicate keys.
// (Re-verified on the real corruption: doc.toString() kept the dupes alive.)
writeFileSync(lockfile, YAML.stringify(value));

// ---- post-repair validation
const after = YAML.parseDocument(readFileSync(lockfile, "utf8"), { uniqueKeys: true });
if ((after.errors ?? []).length > 0) {
  console.error("repair-lockfile: re-emitted file still has errors — restore the backup and use the git-restore path.");
  process.exit(3);
}
console.log(`repair-lockfile: re-emitted clean (${Object.keys(after.toJS()?.importers ?? {}).length} importers).`);

if (doInstall) {
  console.log("repair-lockfile: running `pnpm install` to reconcile content…");
  try {
    execSync("pnpm install", { stdio: "inherit", cwd: resolve(lockfile, "..") });
    console.log("repair-lockfile: pnpm install completed. Verify with `pnpm install --frozen-lockfile`.");
  } catch {
    console.error("repair-lockfile: pnpm install failed — manifests and lockfile disagree; inspect importers manually (workspace-link entries are the usual gap).");
    process.exit(4);
  }
} else {
  console.log("repair-lockfile: content reconciliation NOT run — run `pnpm install` to match manifests (or re-run with --install).");
}
