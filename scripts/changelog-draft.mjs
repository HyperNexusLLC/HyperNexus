#!/usr/bin/env node
// changelog-draft.mjs — derive a CHANGELOG draft section from git log.
//
// The repo governance (AGENTS.md §4) keeps CHANGELOG.md/HANDOFF.md as
// curated, hand-written records; this helper cuts the mechanical part:
// it lists commits since the last release marker grouped by type so the
// curator pastes and edits instead of retyping hashes and subjects.
//
// Usage:
//   node scripts/changelog-draft.mjs [--since <ref>] [--version <x.y.z>]
//
// Default --since: the most recent commit touching VERSION, exclusive.
// Output is Markdown on stdout; nothing is written to disk.

import { execSync } from "node:child_process";

const args = process.argv.slice(2);
const opt = (name, fallback) => {
  const i = args.indexOf(`--${name}`);
  return i >= 0 && args[i + 1] ? args[i + 1] : fallback;
};

const version = opt("version", execSync("git show HEAD:VERSION", { encoding: "utf8" }).trim());
let since = opt("since", "");
if (!since) {
  since = execSync("git log -1 --format=%H -- VERSION", { encoding: "utf8" }).trim();
}

const log = execSync(`git log ${since}..HEAD --format=%H%x09%s`, { encoding: "utf8" })
  .trim()
  .split("\n")
  .filter(Boolean)
  .map((line) => {
    const [hash, subject] = line.split("\t");
    return { hash: hash.slice(0, 10), subject };
  });

const groups = new Map();
for (const entry of log) {
  const m = entry.subject.match(/^(\w+)(?:\(([^)]+)\))?:\s*(.*)$/);
  const type = m ? m[1] : "other";
  const text = m ? `${m[2] ? `**${m[2]}**: ` : ""}${m[3]}` : entry.subject;
  if (!groups.has(type)) groups.set(type, []);
  groups.get(type).push(`- ${text} ([${entry.hash}](https://gitlab.com/HyperNexusLLC/HyperNexus/-/commit/${entry.hash}))`);
}

const order = ["feat", "fix", "docs", "refactor", "test", "chore", "other"];
const labels = { feat: "Added", fix: "Fixed", docs: "Documentation", refactor: "Changed", test: "Tests", chore: "Maintenance", other: "Other" };
const today = new Date().toISOString().slice(0, 10);

console.log(`## [${version}] - ${today} (draft from ${log.length} commits since ${since.slice(0, 10)})`);
for (const type of order) {
  const items = groups.get(type);
  if (!items?.length) continue;
  console.log(`\n### ${labels[type]}`);
  console.log(items.join("\n"));
}
