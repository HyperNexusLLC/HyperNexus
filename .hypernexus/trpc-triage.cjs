#!/usr/bin/env node
/**
 * Demo-blocker triage: enumerate every tRPC procedure the dashboard references,
 * cross-check against the kernel's getCompatRoute dispatch table, and report
 * which UI calls land on "not supported natively". Those are the demo breaks.
 */
const fs = require("node:fs");
const path = require("node:path");

const WEB = "apps/web/src";
const PKG_UI = "packages/ui/src";
const HANDLER = "go/internal/httpapi/trpc_handler.go";

// 1. Extract procedures referenced by the frontend (trpc.<ns>.<name> and
//    useQuery/useMutation string literals).
const procs = new Map(); // proc -> Set(files)
for (const dir of [WEB, PKG_UI]) {
	const walk = (d) => {
		for (const e of fs.readdirSync(d, { withFileTypes: true })) {
			const p = path.join(d, e.name);
			if (e.isDirectory()) walk(p);
			else if (/\.(ts|tsx)$/.test(e.name)) {
				const src = fs.readFileSync(p, "utf8");
				for (const m of src.matchAll(
					/\btrpc\.([A-Za-z0-9_]+)\.([A-Za-z0-9_]+)/g,
				)) {
					const proc = `${m[1]}.${m[2]}`;
					if (!procs.has(proc)) procs.set(proc, new Set());
					procs.get(proc).add(p);
				}
			}
		}
	};
	if (fs.existsSync(dir)) walk(dir);
}

// 2. Extract the kernel's supported dispatch table keys.
const handler = fs.readFileSync(HANDLER, "utf8");
const supported = new Set();
for (const m of handler.matchAll(/"([A-Za-z0-9_]+\.[A-Za-z0-9_]+)"\s*:/g)) {
	supported.add(m[1]);
}
// Single-word procedures (e.g. "executeTool") also appear in the table.
for (const m of handler.matchAll(/"([A-Za-z0-9_]+)"\s*:\s*"/g)) {
	if (!m[1].includes(".")) supported.add(m[1]);
}

// 3. Diff.
const rows = [];
for (const [proc, files] of [...procs.entries()].sort()) {
	const ok = supported.has(proc);
	rows.push({ proc, ok, files: [...files] });
}
const missing = rows.filter((r) => !r.ok);
console.log(`frontend procedures referenced: ${rows.length}`);
console.log(`kernel compat table entries:   ${supported.size}`);
console.log(`\nUNSUPPORTED (demo breaks) — ${missing.length}:`);
for (const r of missing) {
	console.log(`  ✗ ${r.proc}`);
	for (const f of r.files.slice(0, 4)) console.log(`      ${f}`);
}
