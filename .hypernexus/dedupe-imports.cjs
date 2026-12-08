// One-shot repair for the "insert-instead-of-replace" seam wave:
// duplicated import lines/blocks across apps/web + packages + scripts.
// SAFETY RULES:
//  - only drops an import line when EVERY identifier it declares is already
//    declared by an earlier import in the same file (zero information loss)
//  - skips files modified in the last 5 minutes (other lanes may be mid-edit)
//  - never touches node_modules/.next/vendor/archive/deploy-artifacts
const fs = require("node:fs");
const path = require("node:path");
const cp = require("node:child_process");

const root = "C:/Users/hyper/workspace/HyperNexus";
const now = Date.now();
const CHURN_MS = 5 * 60 * 1000;

const files = cp
  .execSync("git ls-files", { cwd: root, maxBuffer: 64 * 1024 * 1024 })
  .toString()
  .split("\n")
  .filter((f) => /\.(ts|tsx|mjs|js|jsx|cjs)$/.test(f))
  .filter((f) => !/node_modules|\.next|vendor\/|archive\/|deploy-artifacts|dist\//.test(f));

let fixed = 0, skippedFresh = 0, unchanged = 0;

for (const f of files) {
  const abs = path.join(root, f);
  let st;
  try { st = fs.statSync(abs); } catch { continue; }
  if (now - st.mtimeMs < CHURN_MS) { skippedFresh++; console.log("SKIP(fresh):", f); continue; }

  const text = fs.readFileSync(abs, "utf8");
  const nl = text.includes("\r\n") ? "\r\n" : "\n";
  const lines = text.split(/\r?\n/);
  const seen = new Set();
  const out = [];
  let changed = false;

  for (const line of lines) {
    // side-effect imports: pass through
    if (/^\s*import\s+["'][^"']+["']\s*;?\s*$/.test(line)) { out.push(line); continue; }

    // named/default import on a single line
    const m = line.match(/^\s*import\s+(type\s+)?([^;]*?)\s+from\s+["'][^"']+["']\s*;?\s*$/);
    if (m) {
      const decl = m[2];
      let names = [];
      const braces = decl.match(/\{([^}]*)\}/);
      if (braces) {
        names.push(
          ...braces[1]
            .split(",")
            .map((s) => s.trim())
            .filter(Boolean)
            .map((s) => s.split(/\s+as\s+/).pop().trim())
        );
      }
      const before = decl.replace(/\{[^}]*\}/, "").split(",").map((s) => s.trim()).filter(Boolean);
      names.push(...before.map((s) => s.split(/\s+as\s+/).pop().trim()));
      names = names.filter((n) => /^[\w$]+$/.test(n));

      if (names.length > 0 && names.every((n) => seen.has(n))) {
        changed = true; // fully shadowed duplicate import: drop it
        continue;
      }
      names.forEach((n) => seen.add(n));
      out.push(line);
      continue;
    }
    out.push(line);
  }

  if (changed) {
    fs.writeFileSync(abs, out.join(nl));
    fixed++;
    console.log("FIXED:", f);
  } else {
    unchanged++;
  }
}
console.log(JSON.stringify({ fixed, skippedFresh, unchanged }));
