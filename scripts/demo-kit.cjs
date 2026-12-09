#!/usr/bin/env node
/**
 * Demo Kit — one command that proves demo-readiness and coaches the founder.
 *
 * Why this exists (cross-model consensus, Position A: "the recorder is the
 * company"): the product's proof is a prospect watching their OWN session get
 * replayed. A demo must never discover a broken precondition in front of a
 * prospect — this script fails loudly BEFORE the meeting, in private.
 *
 * Contract:
 *   node scripts/demo-kit.cjs           -> preflight + founder walkthrough
 *   node scripts/demo-kit.cjs --json    -> machine-readable readiness
 *   exit 0 = demo-ready, exit 1 = NOT ready (missing preconditions listed)
 *
 * Honesty rules: a check that cannot be evaluated reports "unknown" and is
 * treated as NOT ready — never assumed green.
 */

const KERNEL = process.env.HN_KERNEL_URL || "http://127.0.0.1:7778";
const DASH = process.env.HN_DASH_URL || "http://127.0.0.1:7779";
const AS_JSON = process.argv.includes("--json");

const checks = [];

async function probe(name, required, fn) {
	try {
		const detail = await fn();
		checks.push({ name, ok: true, required, detail: detail ?? "" });
	} catch (e) {
		checks.push({ name, ok: false, required, detail: String(e?.message || e) });
	}
}

async function fetchJson(url, ms = 8000) {
	const res = await fetch(url, {
		headers: { accept: "application/json" },
		signal: AbortSignal.timeout(ms),
	});
	if (!res.ok) throw new Error(`HTTP ${res.status} from ${url}`);
	const j = await res.json();
	if (j?.success === false)
		throw new Error(`kernel reported failure for ${url}`);
	return j?.data ?? j;
}

async function main() {
	// ── Preflight: hard requirements (demo cannot run without these) ──
	await probe("Kernel healthy", true, async () => {
		const h = await fetchJson(`${KERNEL}/health`);
		if (!h?.ok && h?.status !== "healthy") throw new Error("kernel unhealthy");
		return `v${h.version ?? "?"} up ${Math.round((h.uptimeSec ?? 0) / 60)}m`;
	});
	await probe("Dashboard serving", true, async () => {
		const res = await fetch(`${DASH}/dashboard/session-replay`, {
			signal: AbortSignal.timeout(8000),
		});
		if (!res.ok) throw new Error(`session-replay page HTTP ${res.status}`);
		return "session-replay page reachable";
	});
	let activation = null;
	await probe("Recorder has captured activity", true, async () => {
		activation = await fetchJson(`${KERNEL}/api/replay/activation`);
		if (!activation?.captured) {
			throw new Error("no activity captured yet — run one agent session first");
		}
		return `${activation.observationCount} observations / ${activation.distinctTools} tools`;
	});
	await probe(
		"User prompts on record (demo needs at least one)",
		true,
		async () => {
			if (!activation) throw new Error("activation unknown");
			if ((activation.userPromptCount ?? 0) < 1) {
				throw new Error(
					"no user prompts captured — the demo story starts with a prompt; run one real session",
				);
			}
			return `${activation.userPromptCount} prompts`;
		},
	);

	// ── Soft checks (demo is better with these; warn only) ──
	await probe(
		"Tracer arm (:7781) for live decision traces",
		false,
		async () => {
			const res = await fetch("http://127.0.0.1:7781/api/traces", {
				signal: AbortSignal.timeout(4000),
			});
			if (!res.ok) throw new Error("traces endpoint not serving");
			return "optional";
		},
	);

	const requiredFailed = checks.filter((c) => c.required && !c.ok);
	const ready = requiredFailed.length === 0;

	if (AS_JSON) {
		console.log(JSON.stringify({ ready, checks, activation }, null, 2));
		process.exitCode = ready ? 0 : 1;
		return;
	}

	// ── Report ──
	console.log("🎯 HYPERNEXUS DEMO KIT — preflight");
	console.log("─".repeat(64));
	for (const c of checks) {
		let mark = "⚠️ ";
		if (c.ok) mark = "✅";
		else if (c.required) mark = "❌";
		const suffix = !c.ok && !c.required ? " (optional)" : "";
		const detail = c.detail ? ` — ${c.detail}` : "";
		console.log(`${mark} ${c.name}${detail}${suffix}`);
	}
	console.log("─".repeat(64));
	if (!ready) {
		console.log(
			"NOT demo-ready. Fix the ❌ items above before booking the room.",
		);
		for (const c of requiredFailed) console.log(`   • ${c.name}: ${c.detail}`);
		process.exitCode = 1;
		return;
	}

	const a = activation ?? {};
	console.log("✅ DEMO-READY. Founder walkthrough (≈3 minutes):\n");
	console.log(`1. OPEN  ${DASH}/dashboard/session-replay`);
	console.log(
		`   "Everything you're about to see is replayed from what agents actually ran."`,
	);
	console.log(
		`   Live proof: ${Number(a.observationCount ?? 0).toLocaleString()} tool observations, ${a.distinctTools ?? 0} distinct tools.`,
	);
	console.log(`2. POINT at the activation header — time-to-first-observation.`);
	console.log(
		`   "This is our onboarding metric. From a user's first prompt to their first`,
	);
	console.log(
		`   captured action: ${a.timeToFirstObservationMs != null ? Math.round(a.timeToFirstObservationMs / 1000) + "s" : "seconds"}."`,
	);
	console.log(
		`3. FILTER to '👤 User prompts', click one, then '🔧 Tool calls'.`,
	);
	console.log(
		`   "Your prompt, then exactly which tools ran, which files they touched,`,
	);
	console.log(`   and whether they succeeded. This is the flight recorder."`);
	console.log(
		`4. CLOSE with the honest state: the empty state is truthful guidance,`,
	);
	console.log(
		`   errors are errors, capped scans say 'capped'. "Nothing here is simulated."`,
	);
	console.log(
		`\nHand them the URL and let them filter it themselves — the recorder is the company.`,
	);
	process.exitCode = 0;
}

main().catch((e) => {
	// A crash in the kit itself must not look like readiness.
	console.error(`demo-kit crashed: ${e?.message || e}`);
	process.exitCode = 1;
});
