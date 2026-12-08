#!/usr/bin/env node
/**
 * Trace Arm — per-session causal chains over the fleet's event sources (port 7781).
 *
 * Why: the deployment-blocker episode proved the value — an agent's decision is
 * explainable only when its intent (prompt) can be linked to its actions
 * (tool observations) and their effects. This service keeps that chain
 * queryable: GET /api/traces -> recent chain summaries,
 * GET /api/traces/:sessionId -> one full chain. Consumed by the demo kit
 * (soft check) and available to the Session Replay page.
 *
 * Source: .hypernexus/agent_memory/memories.json — the same store the kernel's
 * replay surface reads. Record predicates mirror the kernel's exactly
 * (go/internal/httpapi/server.go localStructured* helpers):
 *   metadata.structuredObservation      (needs title + contentHash)
 *   metadata.structuredUserPrompt       (needs content + recordedAt > 0)
 *   metadata.structuredSessionSummary   (needs sessionId + status)
 *
 * Honesty: unparseable lines and shape drift are counted and surfaced in the
 * payload — never silently dropped. Missing source is a normal empty state.
 */

const http = require("node:http");
const fs = require("node:fs");
const path = require("node:path");

const ROOT = path.resolve(__dirname, "..");
const STORE = path.join(ROOT, ".hypernexus", "agent_memory", "memories.json");
const PORT = Number(process.env.TRACE_ARM_PORT || 7781);
const LIMIT = 20000; // per-source parse cap — keep the arm cheap

const parseErrors = [];

function tsOf(record) {
	// Prefer the structured payload's own timestamp, then record.createdAt.
	const s = record.metadata?.structuredObservation;
	const u = record.metadata?.structuredUserPrompt;
	if (u?.recordedAt > 0) return Number(u.recordedAt);
	if (s?.firstSeenAt) {
		const t = Date.parse(s.firstSeenAt);
		if (t > 0) return t;
	}
	const t = Date.parse(record.createdAt ?? 0);
	return t > 0 ? t : 0;
}

function sessionOf(record) {
	return (
		record.metadata?.structuredSessionSummary?.sessionId ||
		record.metadata?.structuredUserPrompt?.sessionId ||
		record.metadata?.structuredObservation?.sessionId ||
		// Top-level metadata.sessionId is what the kernel's observation/prompt
		// writers actually stamp (agent_memory_local.go) — the probe list used
		// to miss it, which is why 5241/5242 chains collapsed into
		// "unattributed" (BOX_DIAGNOSIS_2026-12-06). Keep it ahead of the
		// looser legacy shapes below.
		record.metadata?.sessionId ||
		record.metadata?.session ||
		record.sessionId ||
		null
	);
}

function collect() {
	let records = [];
	try {
		const raw = fs.readFileSync(STORE, "utf8");
		const parsed = JSON.parse(raw);
		records = (Array.isArray(parsed) ? parsed : (parsed.memories ?? [])).slice(
			-LIMIT,
		);
	} catch (e) {
		// Missing store = honest empty; unreadable/corrupt = surfaced error.
		if (e.code !== "ENOENT") parseErrors.push(`memories.json: ${e.message}`);
		return { chains: [], errors: [...new Set(parseErrors)] };
	}

	const events = [];
	for (const record of records) {
		const md = record.metadata ?? {};
		try {
			if (
				md.structuredObservation?.title &&
				md.structuredObservation?.contentHash
			) {
				const obs = md.structuredObservation;
				events.push({
					kind: "observation",
					ts: tsOf(record),
					session: sessionOf(record),
					tool: md.toolName ?? obs.toolName ?? "?",
					ok: md.status !== "err" && obs.status !== "err",
					title: String(obs.title).slice(0, 100),
					occurrences: Number(md.occurrences ?? 1),
					filesModified: (md.filesModified ?? []).slice(0, 5),
					filesRead: (md.filesRead ?? []).slice(0, 5),
				});
			} else if (
				md.structuredUserPrompt?.content &&
				Number(md.structuredUserPrompt.recordedAt) > 0
			) {
				events.push({
					kind: "user_prompt",
					ts: tsOf(record),
					session: sessionOf(record),
					title: String(md.structuredUserPrompt.content).slice(0, 100),
				});
			} else if (
				md.structuredSessionSummary?.sessionId &&
				md.structuredSessionSummary?.status
			) {
				events.push({
					kind: "session_summary",
					ts: tsOf(record),
					session: sessionOf(record),
					title: `session ${md.structuredSessionSummary.sessionId} — ${md.structuredSessionSummary.status}`,
				});
			}
		} catch {
			parseErrors.push("record with unparseable structured metadata");
		}
	}

	// Group into chains by session id (unattributed events share one chain),
	// then sort each chain chronologically.
	const chains = new Map();
	for (const ev of events) {
		const key = ev.session ?? "unattributed";
		if (!chains.has(key)) chains.set(key, []);
		chains.get(key).push(ev);
	}
	const out = [];
	for (const [session, evs] of chains) {
		evs.sort((a, b) => a.ts - b.ts);
		out.push({
			session,
			count: evs.length,
			first: evs[0]?.ts ?? 0,
			last: evs[evs.length - 1]?.ts ?? 0,
			events: evs,
		});
	}
	out.sort((a, b) => b.last - a.last);
	return { chains: out, errors: [...new Set(parseErrors)] };
}

const server = http.createServer((req, res) => {
	res.setHeader("access-control-allow-origin", "*");
	res.setHeader("content-type", "application/json");
	const url = new URL(req.url ?? "/", `http://127.0.0.1:${PORT}`);
	try {
		const data = collect();
		if (url.pathname === "/api/traces") {
			// Summary form: chains without the full event payload.
			const summary = data.chains.map(({ events: _drop, ...rest }) => rest);
			res.end(
				JSON.stringify({
					success: true,
					data: { chains: summary, errors: data.errors },
				}),
			);
			return;
		}
		const m = url.pathname.match(/^\/api\/traces\/([^/]+)$/);
		if (m) {
			const chain = data.chains.find(
				(c) => c.session === decodeURIComponent(m[1]),
			);
			if (!chain) {
				res.statusCode = 404;
				res.end(
					JSON.stringify({
						success: false,
						error: "no trace for that session",
					}),
				);
				return;
			}
			res.end(JSON.stringify({ success: true, data: chain }));
			return;
		}
		res.statusCode = 404;
		res.end(JSON.stringify({ success: false, error: "not found" }));
	} catch (e) {
		res.statusCode = 500;
		res.end(JSON.stringify({ success: false, error: String(e?.message || e) }));
	}
});

server.listen(PORT, "127.0.0.1", () => {
	console.log(`[trace-arm] listening on http://127.0.0.1:${PORT}/api/traces`);
});
