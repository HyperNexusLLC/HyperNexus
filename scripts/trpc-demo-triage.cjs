#!/usr/bin/env node
/**
 * Demo-blocker triage: enumerate every tRPC procedure the dashboard references,
 * cross-check against the kernel's getCompatRoute dispatch table, and classify:
 *   - supported        (compat table has it)
 *   - stale-reference  (pre-rename names — bugs, fix regardless)
 *   - demo-path breaks (unsupported AND reachable from the home/demo surface)
 *   - non-demo breaks  (unsupported on legacy/low-traffic pages — cut-list area)
 *
 * Usage: node scripts/trpc-demo-triage.cjs   (run from repo root)
 */
const fs = require("node:fs");
const path = require("node:path");

const WEB = "apps/web/src";
const PKG_UI = "packages/ui/src";
const HANDLER = "go/internal/httpapi/trpc_handler.go";

// Stale names from the TormentNexus -> HyperNexus rename. Note:
// agentMemory.stats is a stale alias but the kernel still accepts it
// (multi-value case in getCompatRoute) — it is supported, not a break.
const STALE = {
	"tormentnexusContext.list": "hypernexusContext.list -> /api/context/list",
	"tormentnexusContext.add": "hypernexusContext.add -> /api/context/add",
	"tormentnexusContext.remove":
		"hypernexusContext.remove -> /api/context/remove",
	"tormentnexusContext.clear": "hypernexusContext.clear -> /api/context/clear",
};

// 1. Extract procedures (strip React tRPC hook suffixes: .useQuery/.useMutation/.useSubscription/.useInfiniteQuery)
const procs = new Map();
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
					const name = m[2];
					if (
						/^(useQuery|useMutation|useSubscription|useInfiniteQuery)$/.test(
							name,
						)
					) {
						// trpc.<proc>.useQuery — the procedure is the first segment
						const proc = m[1];
						if (!procs.has(proc)) procs.set(proc, new Set());
						procs.get(proc).add(p);
						continue;
					}
					const proc = `${m[1]}.${m[2]}`;
					if (!procs.has(proc)) procs.set(proc, new Set());
					procs.get(proc).add(p);
				}
			}
		}
	};
	if (fs.existsSync(dir)) walk(dir);
}

// 2. Kernel compat table (keys only). Multi-value cases like
//    case "a", "b": must contribute every quoted name.
const handler = fs.readFileSync(HANDLER, "utf8");
const supported = new Set();
for (const line of handler.split(String.fromCharCode(10))) {
	const cm = line.match(/^\s*case (.+):\s*$/);
	if (!cm) continue;
	for (const q of cm[1].matchAll(/"([A-Za-z0-9_.]+)"/g)) supported.add(q[1]);
}

// 3. Classify. Demo-path heuristic: home view, its sections, session-replay,
//    shared components the home header renders.
const DEMO_PATH =
	/dashboard-(home|consolidated|memory|system-recovery|workflow)|DashboardHomeClient|session-replay|ConnectionStatus|StreamStatus|HealthDashboard|MetricsPage|PulsePage|SkillsPage|WorkflowsPage|SecurityPage|AuditDashboard|CognitiveBrainDashboard|HealerDashboard|IndexingStatus|SuggestionsPanel/;
const buckets = { supported: [], stale: [], demoBreak: [], otherBreak: [] };
for (const [proc, files] of [...procs.entries()].sort()) {
	const rec = { proc, files: [...files] };
	if (STALE[proc]) {
		rec.fix = STALE[proc];
		buckets.stale.push(rec);
	} else if (supported.has(proc)) {
		buckets.supported.push(rec);
	} else if (rec.files.some((f) => DEMO_PATH.test(f))) {
		buckets.demoBreak.push(rec);
	} else {
		buckets.otherBreak.push(rec);
	}
}

console.log(
	`procedures referenced: ${procs.size}  | kernel table: ${supported.size}`,
);
console.log(`\n✅ supported:        ${buckets.supported.length}`);
console.log(
	`\n🟥 STALE pre-rename (bugs — fix regardless): ${buckets.stale.length}`,
);
for (const r of buckets.stale) console.log(`   ${r.proc}  ->  ${r.fix}`);
console.log(
	`\n🎯 DEMO-PATH BREAKS (fix first — a prospect can hit these): ${buckets.demoBreak.length}`,
);
for (const r of buckets.demoBreak) {
	console.log(`   ✗ ${r.proc}`);
	for (const f of r.files.slice(0, 3)) console.log(`       ${f}`);
}
console.log(
	`\n💤 non-demo breaks (cut-list / legacy pages — honest-unavailable or later): ${buckets.otherBreak.length}`,
);
for (const r of buckets.otherBreak) console.log(`   ✗ ${r.proc}`);
