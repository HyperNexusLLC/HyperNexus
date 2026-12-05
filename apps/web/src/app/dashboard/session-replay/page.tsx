"use client";

import { useCallback, useEffect, useState } from "react";

// Session Replay — the flight-recorder proof surface.
// Composes activity the kernel already persists (tool-call observations,
// user prompts, session summaries) into one chronological timeline: who ran
// what, with which tools, what it touched, when, and whether it succeeded.
// This page is the demo, the audit trail, and the onboarding metric
// (time-to-first-observation) in one read-only view.
//
// Honesty rules: empty is a first-class state with concrete guidance; errors
// render as errors, never as empty success; capped scans say "capped".

interface ReplayEvent {
	kind: "tool_call" | "user_prompt" | "session_summary" | string;
	ts: number;
	id?: string;
	title?: string;
	detail?: string;
	tool?: string;
	success?: boolean | null;
	filesModified?: string[];
	filesRead?: string[];
	session?: string | null;
	occurrences?: number;
}

interface Activation {
	captured: boolean;
	observationCount: number;
	userPromptCount: number;
	sessionSummaryCount: number;
	distinctTools: number;
	firstObservationAt: number;
	firstPromptAt: number;
	lastActivityAt: number;
	timeToFirstObservationMs: number | null;
	capped: boolean;
}

interface TraceChain {
	session: string;
	count: number;
	first: number;
	last: number;
}

const KINDS = [
	{ id: "", label: "All events" },
	{ id: "tool_call", label: "🔧 Tool calls" },
	{ id: "user_prompt", label: "👤 User prompts" },
	{ id: "session_summary", label: "📝 Session summaries" },
] as const;

function relTime(ts: number): string {
	if (!ts) return "unknown time";
	const diff = Date.now() - ts;
	if (diff < 0) return "just now";
	const m = Math.floor(diff / 60000);
	if (m < 1) return "just now";
	if (m < 60) return `${m}m ago`;
	const h = Math.floor(m / 60);
	if (h < 24) return `${h}h ago`;
	return `${Math.floor(h / 24)}d ago`;
}

function fmtDate(ts: number): string {
	return ts ? new Date(ts).toLocaleString() : "unknown";
}

function dayKey(ts: number): string {
	return ts ? new Date(ts).toLocaleDateString() : "Unknown date";
}

export default function SessionReplayPage() {
	const [activation, setActivation] = useState<Activation | null>(null);
	const [events, setEvents] = useState<ReplayEvent[]>([]);
	const [total, setTotal] = useState(0);
	const [capped, setCapped] = useState(false);
	const [kind, setKind] = useState<string>("");
	const [limit, setLimit] = useState(100);
	const [loading, setLoading] = useState(true);
	const [error, setError] = useState<string | null>(null);
	const [tracesLive, setTracesLive] = useState<boolean | null>(null);
	const [traceChains, setTraceChains] = useState<TraceChain[]>([]);

	useEffect(() => {
		// Soft demo enhancement: is the trace arm (:7781) up? Non-blocking, never
		// fatal — the demo works without it, so this is advisory only.
		fetch("http://127.0.0.1:7781/api/traces", {
			signal: AbortSignal.timeout(3000),
		})
			.then((r) => r.json())
			.then((j) => {
				setTracesLive(true);
				setTraceChains(j?.data?.chains ?? []);
			})
			.catch(() => setTracesLive(false));
	}, []);

	const load = useCallback(async () => {
		setLoading(true);
		setError(null);
		try {
			const qs = new URLSearchParams({ limit: String(limit) });
			if (kind) qs.set("kind", kind);
			const [actRes, tlRes] = await Promise.all([
				fetch("/api/go/api/replay/activation", {
					headers: { accept: "application/json" },
					signal: AbortSignal.timeout(8000),
				}),
				fetch(`/api/go/api/replay/timeline?${qs.toString()}`, {
					headers: { accept: "application/json" },
					signal: AbortSignal.timeout(8000),
				}),
			]);
			if (!actRes.ok || !tlRes.ok) {
				throw new Error(
					`kernel returned HTTP ${!actRes.ok ? actRes.status : tlRes.status}`,
				);
			}
			const actJson = await actRes.json();
			const tlJson = await tlRes.json();
			if (actJson?.success === false || tlJson?.success === false) {
				throw new Error("kernel reported the replay surface is unavailable");
			}
			setActivation(actJson?.data ?? null);
			setEvents(tlJson?.data?.events ?? []);
			setTotal(tlJson?.data?.total ?? 0);
			setCapped(Boolean(tlJson?.data?.capped));
		} catch (e) {
			setError(String((e as Error)?.message || e));
		} finally {
			setLoading(false);
		}
	}, [kind, limit]);

	useEffect(() => {
		void load();
	}, [load]);

	// Group events by day, preserving descending order.
	const groups: Array<{ day: string; items: ReplayEvent[] }> = [];
	for (const ev of events) {
		const day = dayKey(ev.ts);
		const last = groups[groups.length - 1];
		if (last && last.day === day) last.items.push(ev);
		else groups.push({ day, items: [ev] });
	}

	return (
		<div className="p-6 space-y-6">
			<div>
				<h1
					className="text-xl font-bold text-white"
					title="Flight recorder over the activity the kernel already persists: tool-call observations, user prompts and session summaries."
				>
					Session Replay
				</h1>
				<p
					className="text-sm text-zinc-400"
					title="Read-only proof surface. Every row traces to a persisted record — nothing here is simulated."
				>
					The flight recorder: what agents actually ran, touched, and changed —
					replayed from persisted activity. Nothing here is simulated.
				</p>
			</div>

			{/* Activation / onboarding metric */}
			<div
				className="rounded-xl border border-zinc-800 bg-zinc-900/40 p-4 space-y-2"
				title="Time-to-first-observation is the activation metric: how long from a session's first prompt to the first captured tool observation."
				data-testid="replay-activation"
			>
				{loading && !activation ? (
					<p className="text-sm text-zinc-500">Loading capture state…</p>
				) : error && !activation ? (
					<p className="text-sm text-red-400">
						Replay surface unavailable: {error}. The kernel may be restarting —
						refresh shortly.
					</p>
				) : activation && !activation.captured ? (
					<div className="space-y-1">
						<p className="font-semibold text-amber-300">
							No activity captured yet.
						</p>
						<p className="text-sm text-zinc-300">
							Nothing has been recorded — this is a truthful zero, not a broken
							page. To start the recorder: install a harness addon (
							{"addons/<harness>/install.mjs"}), run one session, and its tool
							calls will appear here within seconds.
						</p>
					</div>
				) : activation ? (
					<div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
						<div title="Tool-call observations persisted by the kernel">
							<div className="text-2xl font-bold text-cyan-300">
								{activation.observationCount.toLocaleString()}
							</div>
							<div className="text-xs text-zinc-400">tool observations</div>
						</div>
						<div title="Distinct tools seen in captured observations">
							<div className="text-2xl font-bold text-cyan-300">
								{activation.distinctTools}
							</div>
							<div className="text-xs text-zinc-400">distinct tools</div>
						</div>
						<div title="User prompts + session summaries on record">
							<div className="text-2xl font-bold text-cyan-300">
								{(
									activation.userPromptCount + activation.sessionSummaryCount
								).toLocaleString()}
							</div>
							<div className="text-xs text-zinc-400">prompts & summaries</div>
						</div>
						<div title="Time from the first user prompt to the first captured observation">
							<div className="text-2xl font-bold text-emerald-300">
								{activation.timeToFirstObservationMs != null
									? `${Math.round(activation.timeToFirstObservationMs / 1000)}s`
									: "n/a"}
							</div>
							<div className="text-xs text-zinc-400">
								time to first observation
							</div>
						</div>
					</div>
				) : null}
				{capped ? (
					<p className="text-xs text-amber-400">
						Scan cap reached — counts cover the most recent events only.
					</p>
				) : null}
			</div>

			{/* Guided demo — the 3-minute founder walkthrough (demo kit parity) */}
			<div
				className="rounded-xl border border-emerald-800/50 bg-emerald-900/10 p-4 space-y-2"
				title="The demo is the proof: a prospect watches their own captured session get replayed. Run 'npm run demo' for the CLI preflight; this card mirrors its guided narrative."
				data-testid="replay-guided-demo"
			>
				<h2 className="text-sm font-semibold text-emerald-200">
					🎯 Guided demo — 3-minute founder walkthrough
				</h2>
				<ol className="space-y-1.5 text-xs text-zinc-300 list-decimal list-inside">
					<li title="Everything on this page is replayed from persisted activity — the pitch is that nothing is simulated.">
						Open this page and point at the live proof:{" "}
						{(activation?.observationCount ?? 0).toLocaleString()} tool
						observations across {activation?.distinctTools ?? 0} distinct tools.
					</li>
					<li title="Our onboarding metric: from a user's first prompt to their first captured action.">
						Point at time-to-first-observation — "this is our onboarding
						metric."
					</li>
					<li title="The flight-recorder moment: prompt → tools → files → success, in one click.">
						Filter to 👤 User prompts, open one, then show its 🔧 Tool calls and
						the files they touched.
					</li>
					<li title="Honesty is the product: truthful empty states, errors as errors, capped scans labeled.">
						Close with the honest state: "the empty state tells you what to do,
						errors say error — nothing here is reassuring fiction."
					</li>
				</ol>
				<p className="text-[11px] text-zinc-400">
					CLI preflight: <code className="text-emerald-300">npm run demo</code>{" "}
					— verifies readiness and prints this script. Trace arm (decision
					traces):{" "}
					{tracesLive === null ? (
						<span className="text-zinc-500">checking…</span>
					) : tracesLive ? (
						<span className="text-emerald-300">live on :7781</span>
					) : (
						<span
							className="text-zinc-500"
							title="Optional enhancement — start with: node scripts/trace-arm.cjs"
						>
							offline (optional)
						</span>
					)}
				</p>
			</div>

			{/* Filters */}
			<div
				className="flex flex-wrap items-center gap-2"
				data-testid="replay-filters"
			>
				{KINDS.map((k) => (
					<button
						key={k.id}
						type="button"
						title={`Filter the timeline: ${k.label}`}
						onClick={() => {
							setKind(k.id);
							setLimit(100);
						}}
						className={`px-3 py-1.5 rounded-lg text-xs font-medium transition-colors ${
							kind === k.id
								? "bg-cyan-600/30 text-cyan-200 border border-cyan-500/40"
								: "bg-zinc-800/60 text-zinc-400 border border-zinc-700 hover:text-zinc-200"
						}`}
					>
						{k.label}
					</button>
				))}
				<span className="text-xs text-zinc-500 ml-auto">
					showing {events.length} of {total.toLocaleString()}
				</span>
			</div>

			{/* Decision traces — the "why" layer: intent → actions → effects per session */}
			<div
				className="rounded-xl border border-zinc-800 bg-zinc-900/40 p-4 space-y-2"
				title="Causal chains from the trace arm: a session's prompts (intent), tool observations (actions) and effects, linked chronologically. Optional enhancement — the demo works without it."
				data-testid="replay-traces"
			>
				<h2 className="text-sm font-semibold text-zinc-200">
					🔗 Decision traces
				</h2>
				{tracesLive === false ? (
					<p className="text-xs text-zinc-500">
						Trace arm offline (optional) — start it with{" "}
						<code className="text-cyan-300">node scripts/trace-arm.cjs</code> to
						see per-session causal chains here.
					</p>
				) : traceChains.length === 0 ? (
					<p className="text-xs text-zinc-500">
						Trace arm online but no chains yet — chains appear as sessions
						record prompts and observations.
					</p>
				) : (
					<div className="space-y-1">
						{traceChains.slice(0, 6).map((c) => (
							<div
								key={c.session}
								title={`Chain ${c.session}: ${c.count} events from ${relTime(c.first)} to ${relTime(c.last)}. Full chain: GET http://127.0.0.1:7781/api/traces/${c.session}`}
								className="flex items-center gap-2 text-xs text-zinc-300 border border-zinc-800 rounded px-2 py-1"
							>
								<span className="truncate max-w-[16rem]">{c.session}</span>
								<span className="text-zinc-500">{c.count} events</span>
								<span className="text-zinc-500 ml-auto">
									last {relTime(c.last)}
								</span>
							</div>
						))}
					</div>
				)}
			</div>

			{/* Timeline */}
			{loading && events.length === 0 ? (
				<p className="text-sm text-zinc-500">Loading timeline…</p>
			) : error && events.length === 0 ? (
				<p className="text-sm text-red-400">Timeline unavailable: {error}</p>
			) : events.length === 0 ? (
				<p className="text-sm text-zinc-500">
					No events match this filter yet. Run an agent session and it will show
					up here.
				</p>
			) : (
				<div className="space-y-6" data-testid="replay-timeline">
					{groups.map((group) => (
						<div key={group.day}>
							<h2 className="text-xs font-semibold text-zinc-500 uppercase tracking-wide mb-2">
								{group.day}
							</h2>
							<div className="space-y-1.5">
								{group.items.map((ev, i) => (
									<div
										key={`${ev.id ?? i}-${ev.ts}`}
										title={ev.detail || ev.title || ""}
										data-testid={`replay-event-${ev.kind}`}
										className="rounded-lg border border-zinc-800 bg-zinc-900/30 px-3 py-2 flex flex-wrap items-center gap-2"
									>
										<span className="text-xs text-zinc-500 w-24 shrink-0">
											{relTime(ev.ts)}
										</span>
										<span className="text-xs w-6 shrink-0">
											{ev.kind === "tool_call"
												? "🔧"
												: ev.kind === "user_prompt"
													? "👤"
													: "📝"}
										</span>
										<span className="text-sm text-zinc-200 font-medium truncate max-w-[28rem]">
											{ev.title || "(untitled)"}
										</span>
										{ev.tool ? (
											<span
												className="text-[10px] px-1.5 py-0.5 rounded bg-indigo-500/15 text-indigo-300 border border-indigo-500/30"
												title="Tool invoked"
											>
												{ev.tool}
											</span>
										) : null}
										{ev.success === true ? (
											<span className="text-[10px] px-1.5 py-0.5 rounded bg-emerald-500/15 text-emerald-300 border border-emerald-500/30">
												succeeded
											</span>
										) : ev.success === false ? (
											<span className="text-[10px] px-1.5 py-0.5 rounded bg-red-500/15 text-red-300 border border-red-500/30">
												failed
											</span>
										) : null}
										{ev.occurrences && ev.occurrences > 1 ? (
											<span
												className="text-[10px] px-1.5 py-0.5 rounded bg-zinc-700/40 text-zinc-400"
												title="Identical observations coalesce — this event was recorded N times"
											>
												×{ev.occurrences}
											</span>
										) : null}
										{(ev.filesModified ?? []).slice(0, 3).map((f) => (
											<span
												key={`m-${f}`}
												className="text-[10px] px-1.5 py-0.5 rounded bg-amber-500/10 text-amber-300 border border-amber-500/20 truncate max-w-[12rem]"
												title={`Modified: ${f}`}
											>
												~ {f.split(/[\\/]/).pop()}
											</span>
										))}
										{(ev.filesRead ?? []).slice(0, 2).map((f) => (
											<span
												key={`r-${f}`}
												className="text-[10px] px-1.5 py-0.5 rounded bg-zinc-800 text-zinc-400 border border-zinc-700 truncate max-w-[10rem]"
												title={`Read: ${f}`}
											>
												👁 {f.split(/[\\/]/).pop()}
											</span>
										))}
										{ev.session ? (
											<span
												className="text-[10px] text-zinc-500 ml-auto truncate max-w-[12rem]"
												title={`Session: ${ev.session} @ ${fmtDate(ev.ts)}`}
											>
												{ev.session}
											</span>
										) : null}
									</div>
								))}
							</div>
						</div>
					))}
					{events.length < total ? (
						<button
							type="button"
							title="Load 100 more events"
							onClick={() => setLimit((n) => n + 100)}
							className="w-full py-2 rounded-lg border border-zinc-700 text-xs text-zinc-400 hover:text-zinc-200"
						>
							Load 100 more ({(total - events.length).toLocaleString()}{" "}
							remaining)
						</button>
					) : null}
				</div>
			)}
		</div>
	);
}
