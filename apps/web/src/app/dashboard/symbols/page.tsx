"use client";

import { useState, useCallback } from "react";
import { PageHeader } from "@/components/PageHeader";
import { Code2, Loader2, Search } from "lucide-react";

// Standalone Symbols screen. Until now /dashboard/symbols did not exist
// at all (404 on the running dashboard). The kernel's repo graph exposes
// the code-symbol surface at /api/repograph/* — search, definitions,
// references, and dependents — and this page is a thin live client over
// it through the /api/go proxy. Nothing is pre-populated: the screen
// starts at an honest empty state and every result on it came from the
// kernel for the query the operator typed.

interface SymbolHit {
	name: string;
	kind: string;
	file: string;
	line: string;
	raw: Record<string, unknown>;
}

function unwrap(body: unknown): unknown {
	if (typeof body !== "object" || body === null) return null;
	const record = body as Record<string, unknown>;
	if ("data" in record) return record.data;
	return record;
}

function asString(value: unknown): string {
	return typeof value === "string" ? value : value === null || value === undefined ? "" : String(value);
}

function normalizeHits(body: unknown): SymbolHit[] {
	const data = unwrap(body);
	const raw: unknown[] = Array.isArray(data)
		? data
		: Array.isArray((data as Record<string, unknown> | null)?.results)
			? ((data as Record<string, unknown>).results as unknown[])
			: Array.isArray((data as Record<string, unknown> | null)?.symbols)
				? ((data as Record<string, unknown>).symbols as unknown[])
				: [];
	return raw
		.filter((h): h is Record<string, unknown> => typeof h === "object" && h !== null)
		.map((h) => ({
			name: asString(h.name ?? h.symbol ?? h.id),
			kind: asString(h.kind ?? h.type),
			file: asString(h.file ?? h.path),
			line: asString(h.line ?? h.startLine),
			raw: h,
		}))
		.filter((h) => h.name.length > 0);
}

function normalizeList(body: unknown): Array<Record<string, unknown>> {
	const data = unwrap(body);
	if (Array.isArray(data)) {
		return data.filter(
			(x): x is Record<string, unknown> => typeof x === "object" && x !== null,
		);
	}
	if (typeof data === "object" && data !== null) {
		for (const key of ["results", "items", "definitions", "references", "dependents"]) {
			const v = (data as Record<string, unknown>)[key];
			if (Array.isArray(v)) {
				return v.filter(
					(x): x is Record<string, unknown> => typeof x === "object" && x !== null,
				);
			}
		}
		return [data as Record<string, unknown>];
	}
	return [];
}

async function repoRequest(path: string): Promise<unknown> {
	const res = await fetch(`/api/go${path}`);
	const payload: unknown = await res.json().catch(() => null);
	if (
		!res.ok ||
		(typeof payload === "object" &&
			payload !== null &&
			(payload as Record<string, unknown>).success === false)
	) {
		const err =
			typeof payload === "object" && payload !== null
				? (payload as Record<string, unknown>).error
				: null;
		throw new Error(typeof err === "string" ? err : `kernel returned ${res.status}`);
	}
	return payload;
}

function RowSummary({ row }: { row: Record<string, unknown> }) {
	const name = asString(row.name ?? row.symbol ?? row.id);
	const file = asString(row.file ?? row.path);
	const line = asString(row.line ?? row.startLine);
	const kind = asString(row.kind ?? row.type);
	if (name || file) {
		return (
			<span className="font-mono text-xs text-slate-300">
				{kind ? <span className="text-slate-500">{kind} </span> : null}
				{name}
				{file ? <span className="text-slate-500"> — {file}{line ? `:${line}` : ""}</span> : null}
			</span>
		);
	}
	return (
		<span className="font-mono text-xs text-slate-400 break-all">
			{JSON.stringify(row).slice(0, 300)}
		</span>
	);
}

export default function SymbolsPage() {
	const [query, setQuery] = useState("");
	const [hits, setHits] = useState<SymbolHit[] | null>(null);
	const [searching, setSearching] = useState(false);
	const [searchError, setSearchError] = useState<string | null>(null);
	const [selected, setSelected] = useState<string | null>(null);
	const [detail, setDetail] = useState<{
		definitions: Array<Record<string, unknown>>;
		references: Array<Record<string, unknown>>;
		dependents: Array<Record<string, unknown>>;
	} | null>(null);
	const [detailLoading, setDetailLoading] = useState(false);
	const [detailError, setDetailError] = useState<string | null>(null);

	const runSearch = useCallback(async () => {
		const q = query.trim();
		if (!q) return;
		setSearching(true);
		setSearchError(null);
		setSelected(null);
		setDetail(null);
		try {
			setHits(
				normalizeHits(
					await repoRequest(`/api/repograph/search?q=${encodeURIComponent(q)}&limit=50`),
				),
			);
		} catch (err) {
			setSearchError(err instanceof Error ? err.message : String(err));
			setHits([]);
		} finally {
			setSearching(false);
		}
	}, [query]);

	const selectSymbol = useCallback(async (name: string) => {
		setSelected(name);
		setDetailLoading(true);
		setDetailError(null);
		try {
			const enc = encodeURIComponent(name);
			const [defs, refs, deps] = await Promise.all([
				repoRequest(`/api/repograph/definitions?symbol=${enc}`),
				repoRequest(`/api/repograph/references?symbol=${enc}`),
				repoRequest(`/api/repograph/dependents?symbol=${enc}`),
			]);
			setDetail({
				definitions: normalizeList(defs),
				references: normalizeList(refs),
				dependents: normalizeList(deps),
			});
		} catch (err) {
			setDetailError(err instanceof Error ? err.message : String(err));
			setDetail(null);
		} finally {
			setDetailLoading(false);
		}
	}, []);

	return (
		<div className="flex flex-col min-h-full bg-slate-950 text-slate-100">
			<div className="p-6 space-y-6">
				<PageHeader
					title="Code Symbols"
					description="Search the kernel's repo graph ( /api/repograph/* ) for symbols, then inspect definitions, references, and dependents. The repo graph must have been built (POST /api/repograph/build) for results to exist."
				/>

				<div className="flex gap-3">
					<div className="relative flex-1">
						<Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-500" />
						<input
							type="text"
							value={query}
							onChange={(e) => setQuery(e.target.value)}
							onKeyDown={(e) => {
								if (e.key === "Enter") void runSearch();
							}}
							placeholder="Symbol name, e.g. KernelRouter"
							className="w-full rounded-md border border-slate-700 bg-slate-900 py-2 pl-10 pr-3 font-mono text-sm text-slate-100 placeholder:text-slate-500"
						/>
					</div>
					<button
						type="button"
						onClick={() => void runSearch()}
						disabled={searching || query.trim().length === 0}
						className="inline-flex items-center gap-1.5 rounded-md bg-cyan-700 px-4 py-2 text-sm font-medium text-white hover:bg-cyan-600 disabled:opacity-50"
					>
						{searching ? <Loader2 className="h-4 w-4 animate-spin" /> : <Code2 className="h-4 w-4" />}
						Search
					</button>
				</div>

				{searchError ? (
					<div className="rounded-lg border border-red-900 bg-red-950/40 px-4 py-3 text-sm text-red-200">
						Symbol search failed: {searchError}
					</div>
				) : hits === null ? (
					<div className="rounded-xl border border-slate-800 bg-slate-900/40 px-4 py-8 text-sm text-slate-400">
						No search yet. Enter a symbol name above to query the repo graph.
					</div>
				) : hits.length === 0 ? (
					<div className="rounded-xl border border-slate-800 bg-slate-900/40 px-4 py-8 text-sm text-slate-400">
						No symbols matched that query. If the repo graph has not been built yet, the
						kernel returns an empty result set rather than an error.
					</div>
				) : (
					<div className="grid gap-6 lg:grid-cols-2">
						<div className="rounded-xl border border-slate-800 bg-slate-900/40">
							<div className="border-b border-slate-800 px-4 py-3 text-sm font-semibold text-slate-200">
								{hits.length} result{hits.length === 1 ? "" : "s"}
							</div>
							<ul className="divide-y divide-slate-800/60">
								{hits.map((hit, i) => (
									<li key={`${hit.name}-${i}`}>
										<button
											type="button"
											onClick={() => void selectSymbol(hit.name)}
											className={`w-full px-4 py-2.5 text-left hover:bg-slate-800/60 ${
												selected === hit.name ? "bg-slate-800/80" : ""
											}`}
										>
											<RowSummary row={hit.raw} />
										</button>
									</li>
								))}
							</ul>
						</div>
						<div className="rounded-xl border border-slate-800 bg-slate-900/40">
							<div className="border-b border-slate-800 px-4 py-3 text-sm font-semibold text-slate-200">
								{selected ? <span className="font-mono">{selected}</span> : "Detail"}
							</div>
							{!selected ? (
								<div className="px-4 py-8 text-sm text-slate-400">
									Select a result to load its definitions, references, and dependents.
								</div>
							) : detailLoading ? (
								<div className="flex items-center gap-2 px-4 py-8 text-sm text-slate-400">
									<Loader2 className="h-4 w-4 animate-spin" /> Loading symbol detail…
								</div>
							) : detailError ? (
								<div className="px-4 py-8 text-sm text-red-300">
									Failed to load symbol detail: {detailError}
								</div>
							) : detail ? (
								<div className="space-y-4 px-4 py-4">
									{(
										[
											["Definitions", detail.definitions],
											["References", detail.references],
											["Dependents", detail.dependents],
										] as const
									).map(([label, rows]) => (
										<div key={label}>
											<h3 className="mb-1.5 text-xs font-semibold uppercase tracking-wide text-slate-500">
												{label} ({rows.length})
											</h3>
											{rows.length === 0 ? (
												<p className="text-sm text-slate-500">None recorded.</p>
											) : (
												<ul className="space-y-1">
													{rows.slice(0, 25).map((row, i) => (
														<li key={i}>
															<RowSummary row={row} />
														</li>
													))}
												</ul>
											)}
										</div>
									))}
								</div>
							) : null}
						</div>
					</div>
				)}
			</div>
		</div>
	);
}
