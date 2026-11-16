"use client";

import { useEffect, useState } from "react";

// Operator APIs: backend families that previously had no dashboard surface
// (Milestone 7 coverage audit, 2026-11-16). Read-only live status per family
// via the /api/go proxy; errors render as errors, never as empty success.

interface Family {
	id: string;
	label: string;
	tooltip: string;
	endpoint: string | null; // null = intentionally not fetched from the browser
	note: string;
	summarize: (data: unknown) => string;
}

function countOf(data: unknown): string {
	if (Array.isArray(data)) return `${data.length} item(s)`;
	if (data && typeof data === "object") {
		const obj = data as Record<string, unknown>;
		const inner = (obj.data ?? obj) as Record<string, unknown>;
		if (Array.isArray(inner)) return `${inner.length} item(s)`;
		if (inner && typeof inner === "object") {
			if (typeof inner.count === "number") return `${inner.count} total`;
			return `${Object.keys(inner).length} field(s) reported`;
		}
	}
	return "responded";
}

const FAMILIES: Family[] = [
	{
		id: "tool-chains",
		label: "Tool Chains & Aliases",
		tooltip: "Chain tools together and register aliases/lazy tools via /api/tool-chains/*. Create/execute stays API-driven; this card proves the router is reachable.",
		endpoint: "/api/go/api/tool-chains",
		note: "12 routes: chains, aliases, lazy tool registry",
		summarize: countOf,
	},
	{
		id: "clouddev",
		label: "Cloud Dev Sessions",
		tooltip: "Cloud development providers, sessions, messages, plans, and logs via /api/clouddev/*. Session creation stays in the cloud-dev workflow; stats are read here.",
		endpoint: "/api/go/api/clouddev/stats",
		note: "14 routes: providers, sessions, messages, plans, logs",
		summarize: countOf,
	},
	{
		id: "autodev",
		label: "AutoDev Loops",
		tooltip: "Autonomous development loops via /api/autodev/*. Start/cancel stays API-driven so a stray click cannot launch a loop.",
		endpoint: "/api/go/api/autodev/loops",
		note: "5 routes: start, cancel, list, read, clear completed",
		summarize: countOf,
	},
	{
		id: "code-mode",
		label: "Code Mode",
		tooltip: "Code Mode status via /api/code-mode/status. Enable/disable/execute are deliberate API actions, not toggled from this read-only card.",
		endpoint: "/api/go/api/code-mode/status",
		note: "4 routes: status, enable, disable, execute",
		summarize: (d) => {
			const obj = (d ?? {}) as Record<string, unknown>;
			const inner = (obj.data ?? obj) as Record<string, unknown>;
			return inner && typeof inner === "object" && "enabled" in inner
				? `enabled: ${String(inner.enabled)}`
				: countOf(d);
		},
	},
	{
		id: "browser-controls",
		label: "Browser Controls",
		tooltip: "Browser scrape/history/console-log pipeline via /api/browser-controls/*. Fed by the browser extension; stats read here.",
		endpoint: "/api/go/api/browser-controls/stats",
		note: "6 routes: scrape, history, console logs, stats",
		summarize: countOf,
	},
	{
		id: "director-config",
		label: "Director Config",
		tooltip: "Director readiness settings via /api/director-config. Updates stay API-driven; this card shows the current reported shape.",
		endpoint: "/api/go/api/director-config",
		note: "3 routes: read, test, update",
		summarize: countOf,
	},
	{
		id: "open-webui",
		label: "Open WebUI",
		tooltip: "Open WebUI integration status and embed URL via /api/open-webui/*. The GUI app itself is installed separately.",
		endpoint: "/api/go/api/open-webui/status",
		note: "2 routes: status, embed-url",
		summarize: countOf,
	},
	{
		id: "secrets",
		label: "Secrets",
		tooltip: "Secrets router via /api/secrets (list/set/delete). Values are never fetched or rendered in the browser; manage them through the API so they stay out of page state.",
		endpoint: null,
		note: "3 routes: list, set, delete — intentionally not fetched here",
		summarize: () => "not fetched (by design)",
	},
	{
		id: "server-health",
		label: "Per-Server Health",
		tooltip: "Per-MCP-server health check/reset via /api/server-health/* requires a server UUID; use the MCP registry card to pick a server first.",
		endpoint: null,
		note: "2 routes: check, reset — needs a server UUID",
		summarize: () => "pick a server in MCP registry",
	},
];

interface FamilyState {
	status: "loading" | "ok" | "error" | "skipped";
	summary: string;
}

export default function OperatorApisPage() {
	const [states, setStates] = useState<Record<string, FamilyState>>(() =>
		Object.fromEntries(
			FAMILIES.map((f) => [
				f.id,
				{ status: f.endpoint ? "loading" : "skipped", summary: f.endpoint ? "loading…" : f.summarize(null) } as FamilyState,
			]),
		),
	);

	useEffect(() => {
		let cancelled = false;
		for (const family of FAMILIES) {
			if (!family.endpoint) continue;
			fetch(family.endpoint)
				.then(async (r) => {
					if (!r.ok) throw new Error(`HTTP ${r.status}`);
					return r.json().catch(() => null);
				})
				.then((data) => {
					if (cancelled) return;
					setStates((prev) => ({
						...prev,
						[family.id]: { status: "ok", summary: family.summarize(data) },
					}));
				})
				.catch((e) => {
					if (cancelled) return;
					setStates((prev) => ({
						...prev,
						[family.id]: { status: "error", summary: String(e?.message || e) },
					}));
				});
		}
		return () => {
			cancelled = true;
		};
	}, []);

	return (
		<div className="p-6 space-y-6">
			<div>
				<h1 className="text-xl font-bold text-white" title="Kernel API families that had no dashboard page before the Milestone 7 coverage audit">
					Operator APIs
				</h1>
				<p className="text-sm text-zinc-400" title="Live read-only probes through /api/go/. Red means the backend family is unreachable or erroring — it is never rendered as empty success.">
					Backend families with no dedicated page, probed live and read-only. Mutations stay API-driven on purpose.
				</p>
			</div>
			<div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
				{FAMILIES.map((family) => {
					const state = states[family.id];
					return (
						<div
							key={family.id}
							className="rounded-xl border border-zinc-800 bg-zinc-900/40 p-4 space-y-2"
							title={family.tooltip}
							data-testid={`operator-api-${family.id}`}
						>
							<div className="flex items-center justify-between">
								<h2 className="font-semibold text-white">{family.label}</h2>
								<span
									className={
										state.status === "ok"
											? "text-xs text-emerald-400"
											: state.status === "error"
												? "text-xs text-red-400"
												: "text-xs text-zinc-500"
									}
								>
									{state.status}
								</span>
							</div>
							<p className="text-xs text-zinc-400">{family.note}</p>
							<p className="text-sm text-zinc-200">{state.summary}</p>
						</div>
					);
				})}
			</div>
		</div>
	);
}
