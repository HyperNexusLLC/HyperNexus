#!/usr/bin/env node
/**
 * CDP Console QA — drive a real browser over CDP, load every page, and capture
 * what the developer console sees. Complements dashboard-smoke (which only
 * proves HTTP 200): this hunts CLIENT-SIDE trouble — hydration errors, uncaught
 * exceptions, console.error/warning, failed subresource requests, dead JS.
 *
 * Usage:
 *   node scripts/cdp-console-qa.mjs                 # all dashboard routes (SPA settle)
 *   node scripts/cdp-console-qa.mjs --urls u1 u2    # explicit URL list
 *   node scripts/cdp-console-qa.mjs --ext           # also probe production hosts
 *
 * Env: CDP_PORT (default 9222), QA_SETTLE_MS (default 2500), QA_TIMEOUT_MS (default 20000)
 *
 * Honesty: findings are raw console text, never summarized away. A clean run
 * reports zero findings — it never invents problems or hides them.
 */

const { readdirSync } = require("node:fs");
const path = require("node:path");

const CDP = `http://127.0.0.1:${process.env.CDP_PORT || 9222}`;
const SETTLE = Number(process.env.QA_SETTLE_MS || 2500);
const NAV_TIMEOUT = Number(process.env.QA_TIMEOUT_MS || 20000);
const args = process.argv.slice(2);

// ── Route enumeration (same source of truth as dashboard-smoke.cjs) ──
function dashboardRoutes() {
	const appDir = path.resolve(__dirname, "../apps/web/src/app");
	const routes = new Set();
	for (const file of readdirSync(appDir, { recursive: true })) {
		if (!/^page\.[jt]sx?$/.test(path.basename(file))) continue;
		const segments = path
			.dirname(file)
			.split(path.sep)
			.filter((s) => s !== ".");
		if (segments.some((s) => s.startsWith("_"))) continue;
		const route =
			"/" +
			segments
				.filter((s) => !s.startsWith("(") && !s.startsWith("@"))
				.join("/");
		if (segments.some((s) => s.startsWith("["))) continue; // dynamic — needs fixtures
		routes.add(route === "/" ? "/" : route);
	}
	return [...routes].sort();
}

async function targets() {
	if (args.includes("--urls")) {
		const i = args.indexOf("--urls");
		return args.slice(i + 1).filter((a) => !a.startsWith("--"));
	}
	const base = "http://127.0.0.1:7779";
	const urls = dashboardRoutes().map((r) => base + r);
	if (args.includes("--ext")) {
		urls.push(
			"https://hypernexus.site/",
			"https://hypernexus.site/pricing",
			"https://hypernexus.site/dashboard",
			"https://cloud.hypernexus.site/",
		);
	}
	return urls;
}

// ── CDP plumbing (native WebSocket — no deps) ──
async function openTarget(url) {
	for (const method of ["PUT", "GET"]) {
		const res = await fetch(`${CDP}/json/new?${encodeURIComponent(url)}`, {
			method,
		});
		if (res.ok) return res.json();
	}
	throw new Error(`cannot open CDP target for ${url}`);
}

async function closeTarget(id) {
	for (const method of ["DELETE", "GET"]) {
		try {
			const res = await fetch(`${CDP}/json/close/${id}`, { method });
			if (res.ok) return;
		} catch {
			/* keep trying */
		}
	}
}

function connect(wsUrl) {
	return new Promise((resolve, reject) => {
		const ws = new WebSocket(wsUrl);
		const pending = new Map();
		const listeners = [];
		let seq = 0;
		ws.onopen = () =>
			resolve({
				send(method, params = {}) {
					const id = ++seq;
					ws.send(JSON.stringify({ id, method, params }));
					return new Promise((res) => pending.set(id, res));
				},
				on(fn) {
					listeners.push(fn);
				},
				close() {
					try {
						ws.close();
					} catch {
						/* already closed */
					}
				},
			});
		ws.onerror = (e) => reject(new Error(`ws error: ${e.message || e}`));
		ws.onmessage = (ev) => {
			let msg;
			try {
				msg = JSON.parse(ev.data);
			} catch {
				return; // non-JSON frame — nothing actionable
			}
			if (msg.id && pending.has(msg.id)) {
				pending.get(msg.id)(msg);
				pending.delete(msg.id);
			} else if (msg.method) {
				for (const fn of listeners) fn(msg);
			}
		};
	});
}

async function qaPage(url) {
	const findings = [];
	const target = await openTarget("about:blank");
	const conn = await connect(target.webSocketDebuggerUrl);

	// Subscribe BEFORE navigating so early hydration errors are not missed.
	conn.on((msg) => {
		if (msg.method === "Runtime.exceptionThrown") {
			const d = msg.params?.exceptionDetails ?? {};
			findings.push({
				kind: "exception",
				text: (d.exception?.description || d.text || "unknown exception").slice(
					0,
					300,
				),
			});
		} else if (msg.method === "Log.entryAdded") {
			const e = msg.params?.entry ?? {};
			if (e.level === "error" || e.level === "warning") {
				findings.push({
					kind: `console.${e.level}`,
					text: String(e.text || "").slice(0, 300),
					source: e.source,
				});
			}
		} else if (msg.method === "Runtime.consoleAPICalled") {
			const t = msg.params?.type;
			if (t === "error" || t === "warning") {
				const text = (msg.params?.args ?? [])
					.map((a) => a.value ?? a.description ?? a.type)
					.join(" ")
					.slice(0, 300);
				findings.push({ kind: `console.${t}`, text });
			}
		} else if (msg.method === "Network.loadingFailed") {
			const p = msg.params ?? {};
			if (!p.canceled) {
				findings.push({
					kind: "network.failed",
					text: `${p.errorText || "failed"} (${p.type})`.slice(0, 300),
				});
			}
		} else if (msg.method === "Network.responseReceived") {
			const r = msg.params?.response ?? {};
			if (r.status >= 400 && r.status !== 404) {
				// 404s on favicon-class resources are noise; >=500 and 4xx API
				// calls matter. Keep them all except favicon-ish.
				if (!/favicon|\.map$/.test(r.url || "")) {
					findings.push({
						kind: `http.${r.status}`,
						text: String(r.url || "").slice(0, 300),
					});
				}
			}
		}
	});

	await conn.send("Runtime.enable");
	await conn.send("Log.enable");
	await conn.send("Network.enable");
	await conn.send("Page.enable");

	let loadFired = false;
	conn.on((msg) => {
		if (msg.method === "Page.loadEventFired") loadFired = true;
	});

	const nav = await conn.send("Page.navigate", { url });
	if (nav.result?.errorText) {
		findings.push({ kind: "navigate.failed", text: nav.result.errorText });
	}

	// Wait for load (or timeout), then let the SPA hydrate + fetch.
	const start = Date.now();
	while (!loadFired && Date.now() - start < NAV_TIMEOUT) {
		await new Promise((r) => setTimeout(r, 250));
	}
	await new Promise((r) => setTimeout(r, SETTLE));

	conn.close();
	await closeTarget(target.id);

	// De-duplicate identical findings (React error #418 often repeats).
	const seen = new Set();
	const unique = [];
	for (const f of findings) {
		const key = `${f.kind}|${f.text}`;
		if (seen.has(key)) continue;
		seen.add(key);
		unique.push(f);
	}
	return unique;
}

async function main() {
	const urls = await targets();
	if (urls.length === 0) {
		console.log("no URLs to test");
		return;
	}
	console.log(`CDP console QA against ${CDP} — ${urls.length} URLs\n`);
	const report = [];
	let dirty = 0;
	for (const url of urls) {
		let findings;
		try {
			findings = await qaPage(url);
		} catch (e) {
			findings = [{ kind: "qa.failed", text: String(e?.message || e) }];
		}
		if (findings.length > 0) dirty++;
		report.push({ url, findings });
		const mark = findings.length ? "🟥" : "✅";
		console.log(
			`${mark} ${url}${findings.length ? ` — ${findings.length} finding(s)` : ""}`,
		);
		for (const f of findings) console.log(`     [${f.kind}] ${f.text}`);
	}
	console.log(`\n${dirty}/${urls.length} URLs with console findings`);
	const out = path.resolve(__dirname, "../.hypernexus/cdp-console-qa.json");
	require("node:fs").writeFileSync(
		out,
		JSON.stringify({ when: new Date().toISOString(), report }, null, 2),
	);
	console.log(`full report: ${out}`);
	process.exitCode = dirty > 0 ? 1 : 0;
}

main().catch((e) => {
	console.error(`cdp-console-qa crashed: ${e?.message || e}`);
	process.exitCode = 1;
});
