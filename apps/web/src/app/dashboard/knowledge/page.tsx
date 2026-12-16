"use client";

import { useState, useEffect, useCallback } from "react";
import { PageHeader } from "@/components/PageHeader";
import {
	BookOpen,
	Database,
	Link2,
	Loader2,
	Network,
	RefreshCw,
	Search,
} from "lucide-react";

// Standalone Knowledge screen. Until now /dashboard/knowledge was a
// deep-link alias into the dashboard home's Memory & Knowledge section;
// this page renders the kernel's knowledge surface — persisted knowledge
// graph, ingested resource index, and knowledge stats — as its own screen,
// read live from /api/knowledge/* through the /api/go proxy. Response
// envelopes are { success, data } bridge envelopes; data is unwrapped
// defensively and every panel has a real loading / error / empty state.

interface KGNodeRow {
	id: string;
	label: string;
	type: string;
	observations: string[];
}

interface KGEdgeRow {
	from: string;
	to: string;
	type: string;
}

interface KnowledgeStatsRow {
	count: number | null;
	entities: number | null;
	relations: number | null;
	observations: number | null;
}

interface ResourceItem {
	title?: string;
	url: string;
}

interface ResourceCategory {
	name: string;
	items: ResourceItem[];
}

interface KnowledgeResources {
	lastUpdated?: string;
	categories: ResourceCategory[];
}

function unwrap(body: unknown): Record<string, unknown> | null {
	if (typeof body !== "object" || body === null) return null;
	const record = body as Record<string, unknown>;
	const data = record.data;
	if (typeof data === "object" && data !== null) {
		return data as Record<string, unknown>;
	}
	return record;
}

function asNumber(value: unknown): number | null {
	return typeof value === "number" && Number.isFinite(value) ? value : null;
}

function normalizeStats(body: unknown): KnowledgeStatsRow {
	const data = unwrap(body);
	return {
		count: asNumber(data?.count),
		entities: asNumber(data?.entities),
		relations: asNumber(data?.relations),
		observations: asNumber(data?.observations),
	};
}

function normalizeGraph(body: unknown): { nodes: KGNodeRow[]; edges: KGEdgeRow[] } {
	const data = unwrap(body);
	const rawNodes = Array.isArray(data?.nodes) ? data.nodes : [];
	const rawEdges = Array.isArray(data?.edges) ? data.edges : [];
	const nodes: KGNodeRow[] = rawNodes
		.filter((n): n is Record<string, unknown> => typeof n === "object" && n !== null)
		.map((n, i) => ({
			id: typeof n.id === "string" ? n.id : `node-${i}`,
			label:
				typeof n.label === "string"
					? n.label
					: typeof n.name === "string"
						? n.name
						: `node-${i}`,
			type: typeof n.type === "string" ? n.type : "",
			observations: Array.isArray(n.observations)
				? n.observations.filter((o): o is string => typeof o === "string")
				: [],
		}));
	const edges: KGEdgeRow[] = rawEdges
		.filter((e): e is Record<string, unknown> => typeof e === "object" && e !== null)
		.map((e) => ({
			from: typeof e.from === "string" ? e.from : "",
			to: typeof e.to === "string" ? e.to : "",
			type: typeof e.type === "string" ? e.type : "",
		}));
	return { nodes, edges };
}

function normalizeResources(body: unknown): KnowledgeResources {
	const data = unwrap(body);
	const rawCategories = Array.isArray(data?.categories) ? data.categories : [];
	const categories: ResourceCategory[] = rawCategories
		.filter((c): c is Record<string, unknown> => typeof c === "object" && c !== null)
		.map((c) => ({
			name: typeof c.name === "string" ? c.name : "Resources",
			items: (Array.isArray(c.items) ? c.items : [])
				.filter(
					(it): it is Record<string, unknown> =>
						typeof it === "object" && it !== null,
				)
				.map((it) => ({
					title: typeof it.title === "string" ? it.title : undefined,
					url: typeof it.url === "string" ? it.url : "",
				}))
				.filter((it) => it.url.length > 0),
		}));
	return {
		lastUpdated:
			typeof data?.lastUpdated === "string" ? data.lastUpdated : undefined,
		categories,
	};
}

export default function KnowledgePage() {
	const [stats, setStats] = useState<KnowledgeStatsRow | null>(null);
	const [nodes, setNodes] = useState<KGNodeRow[]>([]);
	const [edges, setEdges] = useState<KGEdgeRow[]>([]);
	const [resources, setResources] = useState<KnowledgeResources | null>(null);
	const [loading, setLoading] = useState(true);
	const [error, setError] = useState("");
	const [graphQuery, setGraphQuery] = useState("");
	const [ingestUrl, setIngestUrl] = useState("");
	const [ingesting, setIngesting] = useState(false);
	const [ingestFeedback, setIngestFeedback] = useState<{
		ok: boolean;
		text: string;
	} | null>(null);

	const loadGraph = useCallback(async (query: string) => {
		const qs = query.trim()
			? `?query=${encodeURIComponent(query.trim())}`
			: "";
		const res = await fetch(`/api/go/api/knowledge/graph${qs}`);
		if (!res.ok) throw new Error(`knowledge graph: ${res.status}`);
		const graph = normalizeGraph(await res.json());
		setNodes(graph.nodes);
		setEdges(graph.edges);
	}, []);

	const loadAll = useCallback(async () => {
		setLoading(true);
		setError("");
		try {
			const [statsRes, resourcesRes] = await Promise.all([
				fetch("/api/go/api/knowledge/stats"),
				fetch("/api/go/api/knowledge/resources"),
			]);
			if (!statsRes.ok) throw new Error(`knowledge stats: ${statsRes.status}`);
			if (!resourcesRes.ok)
				throw new Error(`knowledge resources: ${resourcesRes.status}`);
			setStats(normalizeStats(await statsRes.json()));
			setResources(normalizeResources(await resourcesRes.json()));
			await loadGraph("");
		} catch (e) {
			setError(
				`Knowledge service unavailable: ${e instanceof Error ? e.message : String(e)}`,
			);
		}
		setLoading(false);
	}, [loadGraph]);

	useEffect(() => {
		loadAll();
	}, [loadAll]);

	const handleIngest = async () => {
		const url = ingestUrl.trim();
		if (!url) return;
		setIngesting(true);
		setIngestFeedback(null);
		try {
			const res = await fetch("/api/go/api/knowledge/ingest", {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({ url }),
			});
			if (!res.ok) throw new Error(`kernel returned ${res.status}`);
			const body = await res.json().catch(() => null);
			const record =
				typeof body === "object" && body !== null
					? (body as Record<string, unknown>)
					: null;
			if (record?.success === false) {
				throw new Error(
					typeof record.error === "string"
						? record.error
						: "ingest was rejected by the kernel",
				);
			}
			setIngestFeedback({ ok: true, text: `Ingested ${url}` });
			setIngestUrl("");
			loadAll();
		} catch (e) {
			setIngestFeedback({
				ok: false,
				text: `Ingest failed: ${e instanceof Error ? e.message : String(e)}`,
			});
		}
		setIngesting(false);
	};

	const labelFor = useCallback(
		(idOrName: string) => {
			const node = nodes.find((n) => n.id === idOrName || n.label === idOrName);
			return node ? node.label : idOrName;
		},
		[nodes],
	);

	const statChips: Array<{ label: string; value: number | null }> = [
		{ label: "Memory contexts", value: stats?.count ?? null },
		{ label: "Entities", value: stats?.entities ?? null },
		{ label: "Relations", value: stats?.relations ?? null },
		{ label: "Observations", value: stats?.observations ?? null },
	];

	return (
		<div className="flex flex-col min-h-full bg-slate-950 text-slate-100 p-6 space-y-6">
			<PageHeader
				title="Memory & Knowledge"
				description="The kernel's persisted knowledge graph, ingested resource index, and knowledge counts — read live from the knowledge router."
				actions={
					<button
						onClick={loadAll}
						disabled={loading}
						className="flex items-center gap-1.5 text-xs text-zinc-500 hover:text-zinc-300 disabled:opacity-50"
						title="Reload knowledge stats, graph, and resources from the kernel"
					>
						<RefreshCw
							className={`w-3.5 h-3.5 ${loading ? "animate-spin" : ""}`}
						/>
						Refresh
					</button>
				}
			/>

			{error && (
				<div
					className="text-sm text-red-400 border border-red-900/50 bg-red-950/30 rounded-lg p-3"
					role="alert"
				>
					{error}
				</div>
			)}

			{/* Stats bar */}
			<div className="flex flex-wrap gap-4 text-sm">
				{statChips.map((chip) => (
					<div
						key={chip.label}
						className="px-3 py-1.5 bg-zinc-900 rounded-lg border border-zinc-800"
					>
						<span className="text-zinc-500">{chip.label}: </span>
						<span className="text-blue-400">{chip.value ?? "?"}</span>
					</div>
				))}
			</div>

			{/* Ingest */}
			<div className="border border-zinc-800 rounded-lg p-4 bg-zinc-900/50 space-y-3">
				<h2 className="text-sm font-semibold text-zinc-200 flex items-center gap-2">
					<Link2 className="w-4 h-4" />
					Ingest a resource
				</h2>
				<div className="flex gap-2">
					<input
						type="url"
						placeholder="https://example.com/article — fetched and committed to the knowledge store"
						value={ingestUrl}
						onChange={(e) => setIngestUrl(e.target.value)}
						onKeyDown={(e) => e.key === "Enter" && handleIngest()}
						className="flex-1 px-3 py-2 bg-zinc-950 border border-zinc-700 rounded-lg text-sm focus:outline-none focus:border-zinc-500"
						aria-label="URL to ingest into the knowledge store"
						title="The kernel fetches this URL and stores it as knowledge (memoryKind: knowledge)."
					/>
					<button
						onClick={handleIngest}
						disabled={ingesting || !ingestUrl.trim()}
						className="px-4 py-2 bg-zinc-800 rounded-lg hover:bg-zinc-700 text-sm disabled:opacity-50"
						title="Ingest this URL into the knowledge store"
					>
						{ingesting ? (
							<Loader2 className="w-4 h-4 animate-spin" />
						) : (
							"Ingest"
						)}
					</button>
				</div>
				{ingestFeedback && (
					<p
						className={`text-xs ${ingestFeedback.ok ? "text-green-400" : "text-red-400"}`}
						role="status"
					>
						{ingestFeedback.text}
					</p>
				)}
			</div>

			{/* Knowledge graph */}
			<div className="border border-zinc-800 rounded-lg p-4 bg-zinc-900/50 space-y-4">
				<div className="flex items-center justify-between gap-4">
					<h2 className="text-sm font-semibold text-zinc-200 flex items-center gap-2">
						<Network className="w-4 h-4" />
						Knowledge graph
					</h2>
					<div className="relative w-64">
						<Search className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-zinc-500" />
						<input
							type="text"
							placeholder="Filter entities..."
							value={graphQuery}
							onChange={(e) => setGraphQuery(e.target.value)}
							onKeyDown={(e) => e.key === "Enter" && loadGraph(graphQuery)}
							className="w-full pl-9 pr-3 py-1.5 bg-zinc-950 border border-zinc-700 rounded-lg text-sm focus:outline-none focus:border-zinc-500"
							aria-label="Filter knowledge graph entities"
							title="Filter the knowledge graph by entity name (server-side query)"
						/>
					</div>
				</div>

				{loading ? (
					<div className="flex justify-center p-8">
						<Loader2 className="h-6 w-6 animate-spin text-zinc-500" />
					</div>
				) : nodes.length === 0 && edges.length === 0 ? (
					<div className="text-center py-12 text-zinc-500">
						<Network className="w-8 h-8 mx-auto mb-3 opacity-30" />
						<p className="font-medium">The knowledge graph is empty</p>
						<p className="text-xs text-zinc-600 mt-1">
							Ingest a resource above, or commit entities through the
							knowledge append API, to start building the graph.
						</p>
					</div>
				) : (
					<div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
						<div className="space-y-2">
							<h3 className="text-xs font-semibold text-zinc-500 uppercase tracking-wider">
								Entities ({nodes.length})
							</h3>
							{nodes.length === 0 ? (
								<p className="text-sm text-zinc-600 italic">
									No entities match this view.
								</p>
							) : (
								<ul className="space-y-2">
									{nodes.map((node) => (
										<li
											key={node.id}
											className="border border-zinc-800 rounded-lg px-3 py-2 bg-zinc-950/60"
										>
											<div className="flex items-center justify-between gap-2">
												<span className="text-sm text-zinc-200 truncate">
													{node.label}
												</span>
												{node.type && (
													<span className="text-[10px] uppercase tracking-wider text-indigo-400 bg-indigo-500/10 px-2 py-0.5 rounded">
														{node.type}
													</span>
												)}
											</div>
											{node.observations.length > 0 && (
												<p className="text-xs text-zinc-500 mt-1">
													{node.observations.length} observation
													{node.observations.length === 1 ? "" : "s"}
												</p>
											)}
										</li>
									))}
								</ul>
							)}
						</div>
						<div className="space-y-2">
							<h3 className="text-xs font-semibold text-zinc-500 uppercase tracking-wider">
								Relations ({edges.length})
							</h3>
							{edges.length === 0 ? (
								<p className="text-sm text-zinc-600 italic">
									No relations recorded between entities yet.
								</p>
							) : (
								<ul className="space-y-2">
									{edges.map((edge, i) => (
										<li
											key={`${edge.from}-${edge.to}-${edge.type}-${i}`}
											className="border border-zinc-800 rounded-lg px-3 py-2 bg-zinc-950/60 text-sm text-zinc-300"
										>
											<span>{labelFor(edge.from)}</span>
											<span className="text-indigo-400 mx-2">
												—{edge.type || "related"}→
											</span>
											<span>{labelFor(edge.to)}</span>
										</li>
									))}
								</ul>
							)}
						</div>
					</div>
				)}
			</div>

			{/* Ingested resource index */}
			<div className="border border-zinc-800 rounded-lg p-4 bg-zinc-900/50 space-y-4">
				<div className="flex items-center justify-between">
					<h2 className="text-sm font-semibold text-zinc-200 flex items-center gap-2">
						<BookOpen className="w-4 h-4" />
						Ingested Resource Index
					</h2>
					<span className="text-xs text-zinc-500">
						Last Sync:{" "}
						{resources?.lastUpdated
							? resources.lastUpdated === "Never"
								? "Never"
								: new Date(resources.lastUpdated).toLocaleTimeString()
							: "?"}
					</span>
				</div>
				{loading ? (
					<div className="flex justify-center p-8">
						<Loader2 className="h-6 w-6 animate-spin text-zinc-500" />
					</div>
				) : !resources || resources.categories.length === 0 ? (
					<p className="text-zinc-500 italic text-center p-8">
						No external doc sources ingested yet.
					</p>
				) : (
					<div className="space-y-4">
						{resources.categories.map((cat) => (
							<div
								key={cat.name}
								className="border-l-2 border-zinc-800 pl-4 py-1"
							>
								<h4 className="font-semibold text-zinc-200 text-sm">
									{cat.name}
								</h4>
								<ul className="mt-1 space-y-1 text-xs text-zinc-400">
									{cat.items.map((item) => (
										<li key={item.url} className="truncate">
											<a
												href={item.url}
												target="_blank"
												rel="noopener noreferrer"
												className="hover:text-blue-400 hover:underline"
											>
												{item.title || item.url}
											</a>
										</li>
									))}
								</ul>
							</div>
						))}
					</div>
				)}
			</div>

			<p className="text-xs text-zinc-600 flex items-center gap-1.5">
				<Database className="w-3.5 h-3.5" />
				Looking for full-text memory search instead? It lives on the Memory
				Explorer page (/dashboard/memory-search).
			</p>
		</div>
	);
}
