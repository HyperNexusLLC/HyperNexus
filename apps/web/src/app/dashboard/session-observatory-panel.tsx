"use client";

// Session Observatory — observe, peek, and steer every session across all
// connected machines and platforms from one surface. Mirrors the kernel's
// /api/sessions/observatory contract: local supervised sessions, session-bus
// workers, and federation/mesh peers, with honest unreachable states.

import { useCallback, useEffect, useMemo, useState } from "react";

export interface ObservatorySession {
	id: string;
	source: string; // local-supervisor | session-bus | peer
	name?: string;
	harness?: string;
	model?: string;
	role?: string;
	cliType?: string;
	status?: string;
	pid?: number;
	machine: string;
	platform: string;
	thread?: string;
	startedAt?: number;
	lastSeenAt?: number;
	logsCount?: number;
	peer?: string;
}

export interface ObservatoryPeer {
	name: string;
	baseUrl?: string;
	reachable: boolean;
	error?: string;
	sessions?: ObservatorySession[];
	checkedAt: number;
}

export interface ObservatorySnapshot {
	machine: string;
	platform: string;
	local: ObservatorySession[];
	peers: ObservatoryPeer[];
	sources?: Record<string, string>;
}

export function parseObservatorySnapshot(
	payload: unknown,
): ObservatorySnapshot | null {
	const data = (payload as { data?: Record<string, unknown> })?.data;
	if (!data || typeof data !== "object") return null;
	const local = Array.isArray(data.local)
		? (data.local as ObservatorySession[])
		: [];
	const peers = Array.isArray(data.peers)
		? (data.peers as ObservatoryPeer[])
		: [];
	return {
		machine: typeof data.machine === "string" ? data.machine : "unknown-host",
		platform: typeof data.platform === "string" ? data.platform : "unknown",
		local,
		peers,
		sources:
			data.sources && typeof data.sources === "object"
				? (data.sources as Record<string, string>)
				: undefined,
	};
}

export interface ObservatoryMetrics {
	localSessions: number;
	busWorkers: number;
	peersReachable: number;
	peersTotal: number;
}

export function observatoryMetrics(
	snapshot: ObservatorySnapshot | null,
): ObservatoryMetrics {
	if (!snapshot) {
		return { localSessions: 0, busWorkers: 0, peersReachable: 0, peersTotal: 0 };
	}
	return {
		localSessions: snapshot.local.filter(
			(session) => session.source === "local-supervisor",
		).length,
		busWorkers: snapshot.local.filter(
			(session) => session.source === "session-bus",
		).length,
		peersReachable: snapshot.peers.filter((peer) => peer.reachable).length,
		peersTotal: snapshot.peers.length,
	};
}

// stopStatusLabel keeps the stop verb honest: the kernel distinguishes a
// verified "stopped" (local supervised) from a relayed "requested" (bus
// worker executes it in its own harness). The UI must never blur these.
export function stopStatusLabel(data: unknown): string {
	const status = (data as { status?: string })?.status;
	if (status === "stopped") return "Stopped";
	if (status === "requested") return "Stop requested — owning harness executes";
	return "Unknown outcome";
}

export function peekAddress(
	session: ObservatorySession,
	peerName?: string,
): string {
	const base = session.id;
	if (session.source === "peer" || peerName) {
		const peer = peerName ?? session.peer ?? "";
		if (peer) return `${base}@${peer}`;
	}
	return base;
}

type LoadState =
	| { status: "loading" }
	| { status: "error"; message: string }
	| { status: "ready"; snapshot: ObservatorySnapshot; fetchedAt: number };

type PeekState =
	| { status: "idle" }
	| { status: "peeking" }
	| { status: "peeked"; address: string; state: string; history: string }
	| { status: "peek-error"; message: string };

const kernelGet = async (path: string, signal?: AbortSignal) => {
	const response = await fetch(`/api/go/api${path}`, {
		signal,
		headers: { accept: "application/json" },
	});
	if (!response.ok) throw new Error(`Kernel returned HTTP ${response.status}`);
	return response.json();
};

const kernelPost = async (path: string, body: unknown) => {
	const response = await fetch(`/api/go/api${path}`, {
		method: "POST",
		headers: {
			accept: "application/json",
			"content-type": "application/json",
		},
		body: JSON.stringify(body),
	});
	const payload = await response.json().catch(() => ({}));
	if (!response.ok) {
		throw new Error(
			(payload as { error?: string })?.error ??
				`Kernel returned HTTP ${response.status}`,
		);
	}
	return payload;
};

export function SessionObservatoryPanel() {
	const [state, setState] = useState<LoadState>({ status: "loading" });
	const [peek, setPeek] = useState<PeekState>({ status: "idle" });
	const [messageDraft, setMessageDraft] = useState<Record<string, string>>({});
	const [stopResult, setStopResult] = useState<Record<string, string>>({});

	const load = useCallback(async (signal?: AbortSignal) => {
		try {
			const payload = await kernelGet("/sessions/observatory", signal);
			const snapshot = parseObservatorySnapshot(payload);
			if (!snapshot) throw new Error("Kernel sent an unparseable snapshot");
			setState({ status: "ready", snapshot, fetchedAt: Date.now() });
		} catch (error) {
			if ((error as Error).name === "AbortError") return;
			setState({
				status: "error",
				message:
					error instanceof Error
						? error.message
						: "Session observatory unavailable",
			});
		}
	}, []);

	useEffect(() => {
		const controller = new AbortController();
		void load(controller.signal);
		const interval = window.setInterval(() => void load(), 10_000);
		return () => {
			controller.abort();
			window.clearInterval(interval);
		};
	}, [load]);

	const snapshot = state.status === "ready" ? state.snapshot : null;
	const metrics = useMemo(() => observatoryMetrics(snapshot), [snapshot]);

	const doPeek = useCallback(
		async (session: ObservatorySession, peerName?: string) => {
			const address = peekAddress(session, peerName);
			setPeek({ status: "peeking" });
			try {
				const [statePayload, historyPayload] = await Promise.all([
					kernelGet(`/sessions/observatory/state?id=${encodeURIComponent(address)}`),
					kernelGet(
						`/sessions/observatory/history?id=${encodeURIComponent(address)}&limit=25`,
					),
				]);
				setPeek({
					status: "peeked",
					address,
					state: JSON.stringify(
						(statePayload as { data?: unknown }).data ?? statePayload,
						null,
						2,
					),
					history: JSON.stringify(
						(historyPayload as { data?: unknown }).data ?? historyPayload,
						null,
						2,
					),
				});
			} catch (error) {
				setPeek({
					status: "peek-error",
					message:
						error instanceof Error ? error.message : "Peek failed — peer may be offline",
				});
			}
		},
		[],
	);

	const doMessage = useCallback(
		async (session: ObservatorySession, peerName?: string) => {
			const address = peekAddress(session, peerName);
			const text = (messageDraft[address] ?? "").trim();
			if (!text) return;
			try {
				await kernelPost("/sessions/observatory/message", {
					from: "dashboard-observatory",
					to: address,
					text,
				});
				setMessageDraft((draft) => ({ ...draft, [address]: "" }));
				setStopResult((results) => ({
					...results,
					[address]: "Message sent",
				}));
			} catch (error) {
				setStopResult((results) => ({
					...results,
					[address]: `Message failed: ${error instanceof Error ? error.message : "unknown error"}`,
				}));
			}
		},
		[messageDraft],
	);

	const doStop = useCallback(
		async (session: ObservatorySession, peerName?: string) => {
			const address = peekAddress(session, peerName);
			if (!window.confirm(`Stop ${address}?`)) return;
			try {
				const payload = await kernelPost("/sessions/observatory/stop", {
					id: address,
				});
				setStopResult((results) => ({
					...results,
					[address]: stopStatusLabel((payload as { data?: unknown }).data),
				}));
				void load();
			} catch (error) {
				setStopResult((results) => ({
					...results,
					[address]: `Stop failed: ${error instanceof Error ? error.message : "unknown error"}`,
				}));
			}
		},
		[load],
	);

	const renderSessionRow = (
		session: ObservatorySession,
		peerName?: string,
	) => {
		const address = peekAddress(session, peerName);
		return (
			<li
				key={`${session.source}:${address}`}
				className="rounded-xl border border-slate-800 bg-slate-900/30 p-3 space-y-2"
				data-testid="observatory-session-row"
			>
				<div className="flex flex-wrap items-center gap-2 text-sm">
					<span className="font-mono text-slate-200">{address}</span>
					<span className="rounded-full border border-slate-700 px-2 py-0.5 text-xs text-slate-300">
						{session.source}
					</span>
					{session.status ? (
						<span className="text-xs text-slate-400">{session.status}</span>
					) : null}
					{session.harness ? (
						<span className="text-xs text-slate-400">{session.harness}</span>
					) : null}
					<span className="text-xs text-slate-500">
						{session.machine} · {session.platform}
					</span>
				</div>
				<div className="flex flex-wrap items-center gap-2">
					<button
						type="button"
						onClick={() => void doPeek(session, peerName)}
						className="rounded-lg border border-slate-700 px-2 py-1 text-xs text-slate-200 hover:bg-slate-800"
						title="Fetch this session's current state and recent history"
					>
						Peek
					</button>
					<input
						type="text"
						value={messageDraft[address] ?? ""}
						onChange={(event) =>
							setMessageDraft((draft) => ({
								...draft,
								[address]: event.target.value,
							}))
						}
						placeholder="Message this session…"
						aria-label={`Message ${address}`}
						className="min-w-0 flex-1 rounded-lg border border-slate-700 bg-slate-900/50 px-2 py-1 text-xs text-slate-200"
					/>
					<button
						type="button"
						onClick={() => void doMessage(session, peerName)}
						className="rounded-lg border border-slate-700 px-2 py-1 text-xs text-slate-200 hover:bg-slate-800"
						title="Send a message to this session over the session bus"
					>
						Send
					</button>
					<button
						type="button"
						onClick={() => void doStop(session, peerName)}
						className="rounded-lg border border-rose-900 px-2 py-1 text-xs text-rose-300 hover:bg-rose-950/50"
						title="Stop this session (local sessions stop directly; remote sessions get a stop request their harness executes)"
					>
						Stop
					</button>
				</div>
				{stopResult[address] ? (
					<p className="text-xs text-slate-400" data-testid="observatory-action-result">
						{stopResult[address]}
					</p>
				) : null}
			</li>
		);
	};

	return (
		<section
			id="session-observatory"
			className="scroll-mt-6 rounded-2xl border border-slate-800 bg-slate-900/40 p-6 space-y-5"
			aria-label="Session observatory"
			data-testid="session-observatory-panel"
		>
			<div>
				<h2 className="text-lg font-semibold text-slate-100">
					Session Observatory
				</h2>
				<p className="text-sm text-slate-400">
					Every session on every connected machine — observe, peek at history
					and state, message, and stop.
				</p>
			</div>

			<div
				className="grid grid-cols-2 gap-3 sm:grid-cols-4"
				data-testid="observatory-metrics"
			>
				{[
					{
						label: "Local sessions",
						value: state.status === "loading" ? "-" : metrics.localSessions,
						title: "Supervised sessions on this machine",
					},
					{
						label: "Bus workers",
						value: state.status === "loading" ? "-" : metrics.busWorkers,
						title: "Sessions registered on the cross-harness session bus",
					},
					{
						label: "Peers reachable",
						value: state.status === "loading" ? "-" : metrics.peersReachable,
						title: "Peer machines answering the observatory right now",
					},
					{
						label: "Peers known",
						value: state.status === "loading" ? "-" : metrics.peersTotal,
						title: "Federation and mesh peers registered (unreachable peers stay listed honestly)",
					},
				].map((metric) => (
					<div
						key={metric.label}
						className="rounded-xl border border-slate-800 bg-slate-900/30 p-3"
						title={metric.title}
					>
						<p className="text-xs text-slate-400">{metric.label}</p>
						<p className="text-xl font-semibold text-slate-100">{metric.value}</p>
					</div>
				))}
			</div>

			{state.status === "loading" ? (
				<p className="text-sm text-slate-400" data-testid="observatory-loading">
					Loading sessions…
				</p>
			) : null}
			{state.status === "error" ? (
				<p className="text-sm text-rose-300" data-testid="observatory-error">
					Kernel unreachable: {state.message}
				</p>
			) : null}
			{snapshot && snapshot.local.length === 0 && snapshot.peers.length === 0 ? (
				<p className="text-sm text-slate-400" data-testid="observatory-empty">
					No sessions yet — start a supervised session or register a worker on
					the bus and it will appear here.
				</p>
			) : null}

			{snapshot && snapshot.local.length > 0 ? (
				<div className="space-y-2">
					<h3 className="text-sm font-medium text-slate-300">
						This machine ({snapshot.machine} · {snapshot.platform})
					</h3>
					<ul
						className="space-y-2"
						data-testid="observatory-local-list"
					>
						{snapshot.local.map((session) => renderSessionRow(session))}
					</ul>
				</div>
			) : null}

			{snapshot && snapshot.peers.length > 0 ? (
				<div className="space-y-3">
					<h3 className="text-sm font-medium text-slate-300">
						Connected machines
					</h3>
					{snapshot.peers.map((peer) => (
						<div
							key={peer.name}
							className="rounded-xl border border-slate-800 bg-slate-900/30 p-3 space-y-2"
							data-testid="observatory-peer-card"
						>
							<div className="flex flex-wrap items-center gap-2 text-sm">
								<span className="font-medium text-slate-200">{peer.name}</span>
								<span
									className={`rounded-full border px-2 py-0.5 text-xs ${
										peer.reachable
											? "border-emerald-800 text-emerald-300"
											: "border-rose-900 text-rose-300"
									}`}
								>
									{peer.reachable ? "reachable" : "unreachable"}
								</span>
								{peer.baseUrl ? (
									<span className="text-xs text-slate-500">{peer.baseUrl}</span>
								) : null}
							</div>
							{!peer.reachable ? (
								<p className="text-xs text-rose-300">
									{peer.error ?? "Peer not answering"}
								</p>
							) : peer.sessions && peer.sessions.length > 0 ? (
								<ul className="space-y-2">
									{peer.sessions.map((session) =>
										renderSessionRow(session, peer.name),
									)}
								</ul>
							) : (
								<p className="text-xs text-slate-400">
									No sessions reported by this machine.
								</p>
							)}
						</div>
					))}
				</div>
			) : null}

			{peek.status === "peeked" ? (
				<div
					className="rounded-xl border border-slate-800 bg-slate-900/50 p-3 space-y-2"
					data-testid="observatory-peek"
				>
					<div className="flex items-center justify-between">
						<h3 className="text-sm font-medium text-slate-300">
							Peek: {peek.address}
						</h3>
						<button
							type="button"
							onClick={() => setPeek({ status: "idle" })}
							className="rounded-lg border border-slate-700 px-2 py-1 text-xs text-slate-300 hover:bg-slate-800"
						>
							Close
						</button>
					</div>
					<div className="grid gap-3 lg:grid-cols-2">
						<div>
							<p className="text-xs text-slate-400">Current state</p>
							<pre className="max-h-64 overflow-auto rounded-lg bg-slate-950/70 p-2 text-xs text-slate-300">
								{peek.state}
							</pre>
						</div>
						<div>
							<p className="text-xs text-slate-400">History (latest 25)</p>
							<pre className="max-h-64 overflow-auto rounded-lg bg-slate-950/70 p-2 text-xs text-slate-300">
								{peek.history}
							</pre>
						</div>
					</div>
				</div>
			) : null}
			{peek.status === "peek-error" ? (
				<p className="text-sm text-rose-300" data-testid="observatory-peek-error">
					Peek failed: {peek.message}
				</p>
			) : null}
		</section>
	);
}
