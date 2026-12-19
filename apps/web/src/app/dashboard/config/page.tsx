"use client";

import { useState, useEffect, useCallback } from "react";
import { PageHeader } from "@/components/PageHeader";
import { Loader2, RefreshCw, Save, Settings2, Trash2 } from "lucide-react";

// Standalone Config screen. Until now /dashboard/config did not exist at
// all (404 on the running dashboard) even though the kernel exposes a
// real configuration surface. This page reads and writes that surface
// live: GET /api/config/list and GET /api/config/status for reads,
// POST /api/config/upsert and POST /api/config/delete for writes, all
// through the /api/go proxy. Response envelopes are { success, data }
// bridge envelopes; data is unwrapped defensively and every panel has a
// real loading / error / empty state. There are no fixture values: an
// empty config store renders as an empty store.

interface ConfigEntry {
	key: string;
	value: string;
}

function unwrap(body: unknown): unknown {
	if (typeof body !== "object" || body === null) return null;
	const record = body as Record<string, unknown>;
	if ("data" in record) return record.data;
	return record;
}

function normalizeEntries(body: unknown): ConfigEntry[] {
	const data = unwrap(body);
	const raw: unknown[] = Array.isArray(data)
		? data
		: Array.isArray((data as Record<string, unknown> | null)?.items)
			? ((data as Record<string, unknown>).items as unknown[])
			: Array.isArray((data as Record<string, unknown> | null)?.config)
				? ((data as Record<string, unknown>).config as unknown[])
				: [];
	return raw
		.filter((e): e is Record<string, unknown> => typeof e === "object" && e !== null)
		.map((e) => ({
			key: typeof e.key === "string" ? e.key : typeof e.id === "string" ? e.id : "",
			value:
				typeof e.value === "string"
					? e.value
					: e.value === null || e.value === undefined
						? ""
						: JSON.stringify(e.value),
		}))
		.filter((e) => e.key.length > 0);
}

function normalizeStatus(body: unknown): Array<[string, string]> {
	const data = unwrap(body);
	if (typeof data !== "object" || data === null || Array.isArray(data)) return [];
	return Object.entries(data as Record<string, unknown>).map(([k, v]) => [
		k,
		typeof v === "string" ? v : v === null || v === undefined ? "" : JSON.stringify(v),
	]);
}

async function configRequest(path: string, body?: unknown): Promise<unknown> {
	const res = await fetch(`/api/go${path}`, {
		method: body === undefined ? "GET" : "POST",
		headers: body === undefined ? undefined : { "Content-Type": "application/json" },
		body: body === undefined ? undefined : JSON.stringify(body),
	});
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

export default function ConfigPage() {
	const [entries, setEntries] = useState<ConfigEntry[]>([]);
	const [status, setStatus] = useState<Array<[string, string]>>([]);
	const [loading, setLoading] = useState(true);
	const [error, setError] = useState<string | null>(null);
	const [statusError, setStatusError] = useState<string | null>(null);
	const [newKey, setNewKey] = useState("");
	const [newValue, setNewValue] = useState("");
	const [saving, setSaving] = useState(false);
	const [saveError, setSaveError] = useState<string | null>(null);

	const load = useCallback(async () => {
		setLoading(true);
		setError(null);
		setStatusError(null);
		try {
			setEntries(normalizeEntries(await configRequest("/api/config/list")));
		} catch (err) {
			setError(err instanceof Error ? err.message : String(err));
			setEntries([]);
		} finally {
			setLoading(false);
		}
		try {
			setStatus(normalizeStatus(await configRequest("/api/config/status")));
		} catch (err) {
			setStatusError(err instanceof Error ? err.message : String(err));
			setStatus([]);
		}
	}, []);

	useEffect(() => {
		void load();
	}, [load]);

	const handleSave = async () => {
		const key = newKey.trim();
		if (!key) {
			setSaveError("A key is required.");
			return;
		}
		setSaving(true);
		setSaveError(null);
		try {
			await configRequest("/api/config/upsert", { key, value: newValue });
			setNewKey("");
			setNewValue("");
			await load();
		} catch (err) {
			setSaveError(err instanceof Error ? err.message : String(err));
		} finally {
			setSaving(false);
		}
	};

	const handleDelete = async (key: string) => {
		setSaveError(null);
		try {
			await configRequest("/api/config/delete", { key });
			await load();
		} catch (err) {
			setSaveError(err instanceof Error ? err.message : String(err));
		}
	};

	return (
		<div className="flex flex-col min-h-full bg-slate-950 text-slate-100">
			<div className="p-6 space-y-6">
				<PageHeader
					title="Configuration"
					description="Live kernel configuration from /api/config/* — the same key/value store the kernel's typed settings endpoints (MCP timeouts, session lifetime, signup and auth switches) are backed by."
				/>

				{statusError ? (
					<div className="rounded-lg border border-amber-800 bg-amber-950/40 px-4 py-3 text-sm text-amber-200">
						Config status unavailable: {statusError}
					</div>
				) : status.length > 0 ? (
					<div className="flex flex-wrap gap-2">
						{status.map(([k, v]) => (
							<span
								key={k}
								className="inline-flex items-center gap-1.5 rounded-full border border-slate-700 bg-slate-900 px-3 py-1 text-xs text-slate-300"
							>
								<Settings2 className="h-3 w-3 text-slate-500" />
								<span className="font-mono">{k}</span>
								<span className="text-slate-500">=</span>
								<span className="font-mono">{v}</span>
							</span>
						))}
					</div>
				) : null}

				<div className="rounded-xl border border-slate-800 bg-slate-900/40">
					<div className="flex items-center justify-between border-b border-slate-800 px-4 py-3">
						<h2 className="text-sm font-semibold text-slate-200">Config entries</h2>
						<button
							type="button"
							onClick={() => void load()}
							className="inline-flex items-center gap-1.5 rounded-md border border-slate-700 px-2.5 py-1.5 text-xs text-slate-300 hover:bg-slate-800"
						>
							<RefreshCw className="h-3.5 w-3.5" /> Refresh
						</button>
					</div>
					{loading ? (
						<div className="flex items-center gap-2 px-4 py-8 text-sm text-slate-400">
							<Loader2 className="h-4 w-4 animate-spin" /> Loading configuration…
						</div>
					) : error ? (
						<div className="px-4 py-8 text-sm text-red-300">
							Failed to load configuration: {error}
						</div>
					) : entries.length === 0 ? (
						<div className="px-4 py-8 text-sm text-slate-400">
							No configuration entries are stored yet. Add the first one below.
						</div>
					) : (
						<table className="w-full text-left text-sm">
							<thead>
								<tr className="border-b border-slate-800 text-xs uppercase text-slate-500">
									<th className="px-4 py-2 font-medium">Key</th>
									<th className="px-4 py-2 font-medium">Value</th>
									<th className="px-4 py-2 font-medium sr-only">Actions</th>
								</tr>
							</thead>
							<tbody>
								{entries.map((entry) => (
									<tr key={entry.key} className="border-b border-slate-800/60 last:border-0">
										<td className="px-4 py-2 font-mono text-slate-200">{entry.key}</td>
										<td className="px-4 py-2 font-mono text-slate-400 break-all">{entry.value}</td>
										<td className="px-4 py-2 text-right">
											<button
												type="button"
												onClick={() => void handleDelete(entry.key)}
												className="inline-flex items-center gap-1 rounded-md border border-slate-700 px-2 py-1 text-xs text-slate-300 hover:border-red-800 hover:text-red-300"
											>
												<Trash2 className="h-3 w-3" /> Delete
											</button>
										</td>
									</tr>
								))}
							</tbody>
						</table>
					)}
				</div>

				<div className="rounded-xl border border-slate-800 bg-slate-900/40 p-4">
					<h2 className="text-sm font-semibold text-slate-200 mb-3">Set a value</h2>
					<div className="flex flex-col gap-3 sm:flex-row">
						<input
							type="text"
							value={newKey}
							onChange={(e) => setNewKey(e.target.value)}
							placeholder="KEY"
							className="flex-1 rounded-md border border-slate-700 bg-slate-900 px-3 py-2 font-mono text-sm text-slate-100 placeholder:text-slate-500"
						/>
						<input
							type="text"
							value={newValue}
							onChange={(e) => setNewValue(e.target.value)}
							placeholder="value"
							className="flex-1 rounded-md border border-slate-700 bg-slate-900 px-3 py-2 font-mono text-sm text-slate-100 placeholder:text-slate-500"
						/>
						<button
							type="button"
							onClick={() => void handleSave()}
							disabled={saving}
							className="inline-flex items-center gap-1.5 rounded-md bg-cyan-700 px-4 py-2 text-sm font-medium text-white hover:bg-cyan-600 disabled:opacity-50"
						>
							{saving ? <Loader2 className="h-4 w-4 animate-spin" /> : <Save className="h-4 w-4" />}
							Save
						</button>
					</div>
					{saveError ? <p className="mt-2 text-sm text-red-300">{saveError}</p> : null}
					<p className="mt-2 text-xs text-slate-500">
						Writes go to POST /api/config/upsert and take effect in the kernel&apos;s config
						store immediately; deletes go to POST /api/config/delete.
					</p>
				</div>
			</div>
		</div>
	);
}
