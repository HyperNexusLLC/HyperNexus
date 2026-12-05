const fs = require("node:fs");
const path = require("node:path");

// Harness-neutral wording map for the SHARED skill/extension surfaces.
// Longest-first so overlapping phrases hit the most specific rule.
const MAP = [
  ["for the current task from Freebuff", "for the current task"],
  ["by id (or by tag) from Freebuff", "by id (or by tag)"],
  ["route calls from Freebuff", "route calls across the fleet"],
  ["kernel from Freebuff:", "kernel from any harness:"],
  ["control plane from Freebuff:", "control plane:"],
  ["Persist a Freebuff session summary", "Persist a session summary"],
  ["with tags from Freebuff", "with tags"],
  ["researcher from Freebuff \u2014", "researcher \u2014"],
  ["researcher from Freebuff --", "researcher --"],
  ["## Freebuff Tools (via", "## Harness Tools (via"],
  ["Freebuff loads this skill from", "Your harness loads this skill from"],
  ["Freebuff loads this from", "Your harness loads this from"],
  ["Freebuff maps the loop", "The harness maps the loop"],
  ["Freebuff has no permission-hook surface", "Harnesses without a permission-hook surface"],
  ["`freebuff --continue` reopens the chat", "Your harness\u2019s resume command (e.g. `freebuff --continue`) reopens the chat"],
  ["`freebuff --continue` reopens the chat.", "Your harness\u2019s resume command (e.g. `freebuff --continue`) reopens the chat."],
  ["with tags `plan,freebuff`", "with tags `plan,<your-harness>`"],
  ["`decision` and `freebuff` plus", "`decision` and the invoking harness\u2019s name (e.g. `freebuff`) plus"],
  ["default `freebuff`)", "default `general`)"],
  [" (Freebuff)", ""],
  ["# HyperNexus (Freebuff reference)", "# HyperNexus control-plane overlay (harness-agnostic)"],
  ["## HyperNexus Discipline (Freebuff prompt overlay)", "## HyperNexus Discipline (prompt overlay)"],
];

const targets = [];
const push = (p) => { if (fs.existsSync(p)) targets.push(p); };

// A. Git-tracked sources (so reinstalls don't regress)
const srcRoots = [
  "C:/Users/hyper/workspace/HyperNexus/addons/freebuff/commands",
  "C:/Users/hyper/workspace/HyperNexus/addons/freebuff/agent",
  "C:/Users/hyper/workspace/HyperNexus/addons/freebuff/skills",
];
for (const root of srcRoots) {
  const walk = (d) => {
    for (const e of fs.readdirSync(d, { withFileTypes: true })) {
      const f = path.join(d, e.name);
      if (e.isDirectory()) walk(f);
      else if (e.name.endsWith(".md")) push(f);
    }
  };
  if (fs.existsSync(root)) walk(root);
}

// B. Git-tracked shared layer + overlay
push("C:/Users/hyper/workspace/HyperNexus/.agents/HYPERNEXUS.md");
for (const dir of [
  "C:/Users/hyper/workspace/HyperNexus/.agents/skills",
  "C:/Users/hyper/workspace/HyperNexus/.agents/hooks",
]) {
  if (!fs.existsSync(dir)) continue;
  const walk = (d) => {
    for (const e of fs.readdirSync(d, { withFileTypes: true })) {
      const f = path.join(d, e.name);
      if (e.isDirectory()) walk(f);
      else if (e.name.endsWith(".md")) push(f);
    }
  };
  walk(dir);
}

// C. Live installed copies across harness homes
for (const dir of [
  "C:/Users/hyper/.pi/agent/skills",
  "C:/Users/hyper/.codex/skills",
  "C:/Users/hyper/.config/hax/skills",
  "C:/Users/hyper/.config/grok/skills",
  "C:/Users/hyper/.config/opencode/skills",
  "C:/Users/hyper/.agents/skills",
]) {
  if (!fs.existsSync(dir)) continue;
  const walk = (d) => {
    for (const e of fs.readdirSync(d, { withFileTypes: true })) {
      const f = path.join(d, e.name);
      if (e.isDirectory()) walk(f);
      else if (e.name.endsWith(".md")) push(f);
    }
  };
  walk(dir);
}

let files = 0, hits = 0;
for (const f of targets) {
  let s = fs.readFileSync(f, "utf8");
  const before = s;
  for (const [from, to] of MAP) {
    if (s.includes(from)) {
      const n = s.split(from).length - 1;
      hits += n;
      s = s.split(from).join(to);
    }
  }
  if (s !== before) {
    fs.writeFileSync(f, s);
    files++;
    console.log("fixed: " + f.replace("C:/Users/hyper/", ""));
  }
}
console.log(`\ndone: ${files} file(s), ${hits} replacement(s) across ${targets.length} scanned`);
