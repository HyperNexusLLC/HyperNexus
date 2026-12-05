const { execSync } = require("node:child_process");
const fs = require("node:fs");
const path = require("node:path");
const root = "C:/Users/hyper/workspace/HyperNexus";
const files = [
  "apps/web/src/components/mcp/nav-config.ts",
  "apps/web/src/app/api/tools/list/route.ts",
  "apps/web/src/components/ContextWidget.tsx",
  "apps/web/src/app/dashboard/memory/nexus/nexus-status.ts",
  "apps/web/src/app/dashboard/health/connectivity/view.tsx",
  "apps/web/src/app/api/shutdown/route.ts",
  "apps/web/src/app/api/tools/native/route.ts",
  "apps/web/src/app/dashboard/skills/view.tsx",
  "apps/web/src/app/dashboard/healer/view.tsx",
  "apps/web/src/app/dashboard/metrics/view.tsx",
  "apps/web/src/app/dashboard/mcp/nexus/view.tsx",
  "apps/web/src/app/dashboard/cloud-orchestrator/view.tsx",
  "apps/web/src/app/api/go/[...path]/route.ts",
  "apps/web/src/components/LoginPage.tsx",
];
for (const f of files) {
  const full = path.join(root, f);
  const cur = fs.readFileSync(full, "utf8");
  const curLines = cur.split(/\r?\n/);
  let parent = null;
  try {
    parent = execSync(`git -C "${root}" show f5841fcfe8:${f}`, { encoding: "utf8", maxBuffer: 64 * 1024 * 1024 });
  } catch {
    console.log(`${f}\n  PARENT: none (new since merge)`);
    continue;
  }
  const parLines = parent.split(/\r?\n/);
  // duplication fingerprint: identical adjacent-ish lines repeated
  const seen = new Map();
  let dups = 0;
  for (const l of curLines) {
    const t = l.trim();
    if (t.length > 12 && !t.startsWith("//") && !t.startsWith("*")) {
      seen.set(t, (seen.get(t) || 0) + 1);
    }
  }
  for (const [t, n] of seen) if (n > 1 && /^(export |function |const |type |interface |func )/.test(t)) dups += n - 1;
  console.log(`${f}\n  current: ${curLines.length} lines | parent: ${parLines.length} lines | delta: ${curLines.length - parLines.length} | dup-decls: ${dups}`);
}
