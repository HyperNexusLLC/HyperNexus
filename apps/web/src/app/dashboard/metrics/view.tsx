'use client';

import * as React from 'react';
// REST-only page: see the MetricsPage note on unsupported tRPC metrics.
import { normalizeKernelObservability, normalizeMetricsData } from './metrics-page-normalizers';

interface RoutingRow {
    timestamp?: number;
    requestId?: string;
    provider?: string;
    model?: string;
    toolName?: string;
    strategy?: string;
    latencyMs?: number;
    success?: boolean;
    error?: string;
}

interface ProviderRow {
    provider?: string;
    requestCount?: number;
    requests?: number;
    successCount?: number;
    errorCount?: number;
    avgLatencyMs?: number;
    tokenCount?: number;
    totalCostUsd?: number;
    cost?: number;
    status?: string;
}

const asRows = (body: unknown): RoutingRow[] => {
    const data = (body as { data?: unknown })?.data;
    if (Array.isArray(data)) return data as RoutingRow[];
    if (Array.isArray((data as { events?: unknown })?.events)) {
        return (data as { events: RoutingRow[] }).events;
    }
    return [];
};

const asProviderRows = (body: unknown): ProviderRow[] => {
    const data = (body as { data?: { providers?: unknown } })?.data;
    const providers = data?.providers;
    return Array.isArray(providers) ? (providers as ProviderRow[]) : [];
};

const fetchJsonOrNull = async (url: string): Promise<unknown> => {
    try {
        const res = await fetch(url);
        if (!res || !res.ok) return null;
        return await res.json();
    } catch {
        return null;
    }
};

export default function MetricsPage() {
    // tRPC metrics.getStats is not supported natively (-32601) and its
    // error banner rendered permanently even though the REST fallback
    // below serves the same stats. Use the kernel REST metrics only.
    const [routing, setRouting] = React.useState<RoutingRow[]>([]);
    const [providers, setProviders] = React.useState<ProviderRow[]>([]);
    const [localStats, setLocalStats] = React.useState<unknown>(null);
    const [obsSummary, setObsSummary] = React.useState<unknown>(null);
    const [obsLatency, setObsLatency] = React.useState<unknown>(null);
    // Re-index control state (2026-12-07): the /api/memory/re-embed route
    // existed for months with zero UI wiring - Section 5 gap. note carries the
    // last run result so the action is never a silent click.
    const [reindexState, setReindexState] = React.useState<{ busy: boolean; note: string }>({ busy: false, note: '' });
    const reindexVectors = async () => {
        setReindexState({ busy: true, note: '' });
        try {
            const res = await fetch('/api/go/api/memory/re-embed', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ limit: 100000 }),
            });
            const body = (await res.json().catch(() => null)) as { updated?: number; skipped?: number; errors?: number } | null;
            if (!res.ok || !body) {
                setReindexState({ busy: false, note: `Re-index failed (HTTP ${res.status})` });
                return;
            }
            setReindexState({
                busy: false,
                note: `Re-index done: ${body.updated ?? 0} updated, ${body.skipped ?? 0} skipped, ${body.errors ?? 0} errors`,
            });
        } catch (e) {
            setReindexState({ busy: false, note: `Re-index failed: ${e instanceof Error ? e.message : 'network error'}` });
        }
    };

    React.useEffect(() => {
        let cancelled = false;
        const load = async () => {
            try {
                const [routingBody, providerBody, statsBody, summaryBody, latencyBody] = await Promise.all([
                    fetchJsonOrNull("/api/go/api/metrics/routing-history?limit=20"),
                    fetchJsonOrNull("/api/go/api/metrics/provider-breakdown"),
                    fetchJsonOrNull("/api/go/api/metrics/stats?windowMs=3600000"),
                    fetchJsonOrNull("/api/go/api/observability/summary"),
                    fetchJsonOrNull("/api/go/api/observability/latency?limit=12"),
                ]);
                if (cancelled) return;
                setRouting(asRows(routingBody));
                setProviders(asProviderRows(providerBody));
                setLocalStats((statsBody as { data?: unknown } | null)?.data ?? null);
                setObsSummary(summaryBody);
                setObsLatency(latencyBody);
            } catch {
                if (!cancelled) {
                    setRouting([]);
                    setProviders([]);
                    setLocalStats(null);
                    setObsSummary(null);
                    setObsLatency(null);
                }
            }
        };
        void load();
        const id = setInterval(load, 10000);
        return () => {
            cancelled = true;
            clearInterval(id);
        };
    }, []);

    const formatBytes = (b: number) => {
        if (b > 1073741824) return `${(b / 1073741824).toFixed(1)} GB`;
        if (b > 1048576) return `${(b / 1048576).toFixed(1)} MB`;
        if (b > 1024) return `${(b / 1024).toFixed(1)} KB`;
        return `${b} B`;
    };

    const formatHitRate = (pct: number | null, hits: number, misses: number) => {
        if (pct === null) return `${hits} hits / ${misses} misses`;
        return `${pct.toFixed(1)}% (${hits.toLocaleString()}h / ${misses.toLocaleString()}m)`;
    };

    const statsSource = localStats as Record<string, unknown> | null;
    const isLoading = localStats === null && obsSummary === null;
    const normalized = normalizeMetricsData(statsSource);
    const kernelObs = normalizeKernelObservability(obsSummary, obsLatency);
    const providerRows = providers.length > 0
        ? providers
        : ((statsSource as { providerBreakdown?: ProviderRow[] } | null)?.providerBreakdown ?? []);
    const showStats = Boolean(statsSource);

    return (
        <div className="p-6 space-y-6">
            <div className="flex flex-col gap-2">
                <h1 className="text-3xl font-bold tracking-tight">📊 Metrics</h1>
                <p className="text-muted-foreground">
                    System performance telemetry, cache hit-rates, and per-route HTTP latency histograms.
                </p>
            </div>

            {isLoading && (
                <div className="text-muted-foreground animate-pulse">Loading metrics...</div>
            )}

            {/* Kernel Cache, Memory & RepoGraph Telemetry (live from /api/observability/summary) */}
            {kernelObs.available && (
                <div className="grid grid-cols-1 md:grid-cols-4 gap-4" data-testid="kernel-observability-cards">
                    <div className="bg-card border rounded-lg p-4" title="SQLite L2 vault rows, FTS5 indexed documents, and core scratchpad keys">
                        <div className="text-sm text-muted-foreground">L2 Vault / FTS5</div>
                        <div className="text-2xl font-bold">
                            {kernelObs.memory.l2Vault.toLocaleString()} / {kernelObs.memory.ftsIndexed.toLocaleString()}
                        </div>
                        <div className="text-xs text-muted-foreground mt-1">
                            {kernelObs.memory.scratchpadKeys.toLocaleString()} scratchpad keys
                        </div>
                    </div>
                    <div className="bg-card border rounded-lg p-4" title="Live RepoGraph indexed files, AST symbols, and dependency edges">
                        <div className="text-sm text-muted-foreground">RepoGraph Index</div>
                        <div className="text-2xl font-bold">
                            {kernelObs.repograph.symbolCount.toLocaleString()} symbols
                        </div>
                        <div className="text-xs text-muted-foreground mt-1">
                            {kernelObs.repograph.fileCount.toLocaleString()} files · {kernelObs.repograph.edgeCount.toLocaleString()} edges
                        </div>
                    </div>
                    <div className="bg-card border rounded-lg p-4" title="In-memory mtime-keyed memories.json cache hit rate">
                        <div className="text-sm text-muted-foreground">Agent Memory Cache</div>
                        <div className="text-2xl font-bold">
                            {kernelObs.caches.memoriesJson.hitRatePct !== null
                                ? `${kernelObs.caches.memoriesJson.hitRatePct.toFixed(1)}%`
                                : 'Warm'}
                        </div>
                        <div className="text-xs text-muted-foreground mt-1">
                            {formatHitRate(
                                kernelObs.caches.memoriesJson.hitRatePct,
                                kernelObs.caches.memoriesJson.hits,
                                kernelObs.caches.memoriesJson.misses,
                            )}
                        </div>
                    </div>
                    <div className="bg-card border rounded-lg p-4" title="Vector matrix & MiniLM embedding cache hit rates">
                        <div className="text-sm text-muted-foreground">Vector &amp; Embed Caches</div>
                        <div className="text-2xl font-bold">
                            {kernelObs.caches.vecCache.hitRatePct !== null
                                ? `${kernelObs.caches.vecCache.hitRatePct.toFixed(1)}% vec`
                                : `${kernelObs.caches.embedCache.entries} emb`}
                        </div>
                        <div className="text-xs text-muted-foreground mt-1">
                            Embed: {formatHitRate(
                                kernelObs.caches.embedCache.hitRatePct,
                                kernelObs.caches.embedCache.hits,
                                kernelObs.caches.embedCache.misses,
                            )}
                        </div>
                        <div
                            className="text-xs mt-2"
                            title="MiniLM all-MiniLM-L6-v2 embedder state. When Off with an error, semantic search silently degrades to FTS-only ranking."
                        >
                            Embedder:{' '}
                            <span className={kernelObs.caches.embedModelLoaded ? 'text-green-600' : 'text-red-600'}>
                                {kernelObs.caches.embedModelLoaded ? 'Loaded' : 'Off'}
                            </span>
                            {kernelObs.caches.embedError ? (
                                <span className="text-red-600 ml-1" title={kernelObs.caches.embedError}>
                                    (hover for error)
                                </span>
                            ) : null}
                        </div>
                        <div className="text-xs text-muted-foreground mt-1">
                            Store:{' '}
                            {kernelObs.caches.vecVaultRows !== null
                                ? kernelObs.caches.vecVaultRows.toLocaleString()
                                : '?'}{' '}
                            records,{' '}
                            {kernelObs.caches.vecStoreRows !== null
                                ? kernelObs.caches.vecStoreRows.toLocaleString()
                                : '?'}{' '}
                            embedded, {kernelObs.caches.vecCache.entries.toLocaleString()} cached
                        </div>
                        <button
                            type="button"
                            onClick={reindexVectors}
                            disabled={reindexState.busy}
                            className="mt-2 rounded border px-2 py-1 text-xs hover:bg-accent disabled:opacity-50"
                            title="POST /api/memory/re-embed: rebuilds missing or stale embedding rows over the L2 vault (idempotent - rows with a valid vector are skipped). Use after an embedder fix or model change."
                        >
                            {reindexState.busy ? 'Re-indexing...' : 'Re-index vectors'}
                        </button>
                        {reindexState.note ? (
                            <div className="text-xs text-muted-foreground mt-1">{reindexState.note}</div>
                        ) : null}
                    </div>
                </div>
            )}

            {showStats && (
                <>
                    {/* Summary Cards */}
                    <div className="grid grid-cols-1 md:grid-cols-4 gap-4">
                        <div className="bg-card border rounded-lg p-4">
                            <div className="text-sm text-muted-foreground">Total Events</div>
                            <div className="text-2xl font-bold">{normalized.totalEvents.toLocaleString()}</div>
                        </div>
                        <div className="bg-card border rounded-lg p-4">
                            <div className="text-sm text-muted-foreground">Heap Usage</div>
                            <div className="text-2xl font-bold">
                                {normalized.averages.memoryHeap !== null ? formatBytes(normalized.averages.memoryHeap) : 'N/A'}
                            </div>
                        </div>
                        <div className="bg-card border rounded-lg p-4">
                            <div className="text-sm text-muted-foreground">RSS</div>
                            <div className="text-2xl font-bold">
                                {normalized.averages.memoryRss !== null ? formatBytes(normalized.averages.memoryRss) : 'N/A'}
                            </div>
                        </div>
                        <div className="bg-card border rounded-lg p-4">
                            <div className="text-sm text-muted-foreground">System Load</div>
                            <div className="text-2xl font-bold">
                                {normalized.averages.systemLoad !== null ? normalized.averages.systemLoad.toFixed(2) : 'N/A'}
                            </div>
                        </div>
                    </div>

                    {/* Event Type Breakdown */}
                    <div className="bg-card border rounded-lg p-6">
                        <h2 className="text-lg font-semibold mb-4">Event Type Breakdown</h2>
                        <div className="space-y-2">
                            {normalized.countRows.map(({ type, count }) => (
                                <div key={type} className="flex justify-between items-center">
                                    <span className="font-mono text-sm">{type}</span>
                                    <div className="flex items-center gap-4">
                                        <div className="w-32 bg-muted rounded-full h-2">
                                            <div
                                                className="bg-primary rounded-full h-2"
                                                style={{ width: `${Math.min(100, normalized.totalEvents > 0 ? (count / normalized.totalEvents) * 100 : 0)}%` }}
                                            />
                                        </div>
                                        <span className="text-sm text-muted-foreground w-16 text-right">
                                            {count}
                                        </span>
                                    </div>
                                </div>
                            ))}
                        </div>
                    </div>

                    {/* Sparkline Chart */}
                    {normalized.series.length > 0 && (
                        <div className="bg-card border rounded-lg p-6">
                            <h2 className="text-lg font-semibold mb-4">Activity Over Time</h2>
                            <div className="flex items-end h-32 gap-px">
                                {normalized.series.map((bucket, i: number) => {
                                    const height = (bucket.count / normalized.maxSeriesCount) * 100;
                                    return (
                                        <div
                                            key={i}
                                            className="flex-1 bg-primary/60 hover:bg-primary rounded-t transition-colors"
                                            style={{ height: `${Math.max(2, height)}%` }}
                                            title={`${new Date(bucket.time).toLocaleTimeString()}: ${bucket.count} events`}
                                        />
                                    );
                                })}
                            </div>
                            <div className="flex justify-between text-xs text-muted-foreground mt-1">
                                <span>{normalized.firstSeriesTime !== null ? new Date(normalized.firstSeriesTime).toLocaleTimeString() : 'N/A'}</span>
                                <span>{normalized.lastSeriesTime !== null ? new Date(normalized.lastSeriesTime).toLocaleTimeString() : 'N/A'}</span>
                            </div>
                        </div>
                    )}
                </>
            )}

            {/* Kernel HTTP Endpoint Latency Histogram (/api/observability/latency) */}
            {kernelObs.routes.length > 0 && (
                <div className="bg-card border rounded-lg p-6" data-testid="kernel-latency-histogram">
                    <div className="flex items-center justify-between mb-4">
                        <h2 className="text-lg font-semibold">Kernel HTTP Endpoint Latency (p50 / p95 / p99)</h2>
                        <span className="text-xs text-muted-foreground">
                            {kernelObs.totalTrackedRequests.toLocaleString()} requests · {kernelObs.totalTrackedErrors.toLocaleString()} errors
                        </span>
                    </div>
                    <div className="overflow-x-auto">
                        <table className="w-full text-sm">
                            <thead>
                                <tr className="text-left text-muted-foreground border-b">
                                    <th className="py-2 pr-3">Route</th>
                                    <th className="py-2 pr-3">Calls</th>
                                    <th className="py-2 pr-3">p50</th>
                                    <th className="py-2 pr-3">p95</th>
                                    <th className="py-2 pr-3">p99</th>
                                    <th className="py-2 pr-3">Max</th>
                                    <th className="py-2">Errors</th>
                                </tr>
                            </thead>
                            <tbody>
                                {kernelObs.routes.map((row) => (
                                    <tr key={row.route} className="border-b border-border/50">
                                        <td className="py-2 pr-3 font-mono text-xs">{row.route}</td>
                                        <td className="py-2 pr-3">{row.count.toLocaleString()}</td>
                                        <td className="py-2 pr-3">{row.p50Ms.toFixed(1)}ms</td>
                                        <td className="py-2 pr-3">{row.p95Ms.toFixed(1)}ms</td>
                                        <td className="py-2 pr-3">{row.p99Ms.toFixed(1)}ms</td>
                                        <td className="py-2 pr-3 text-muted-foreground">{row.maxMs.toFixed(1)}ms</td>
                                        <td className={`py-2 ${row.errors > 0 ? 'text-red-400' : 'text-green-400'}`}>
                                            {row.errors}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                </div>
            )}

            {/* Provider Breakdown */}
            <div className="bg-card border rounded-lg p-6">
                <h2 className="text-lg font-semibold mb-4">Provider Breakdown</h2>
                {providerRows.length === 0 ? (
                    <p className="text-muted-foreground italic">No provider traffic recorded yet.</p>
                ) : (
                    <div className="overflow-x-auto">
                        <table className="w-full text-sm">
                            <thead>
                                <tr className="text-left text-muted-foreground border-b">
                                    <th className="py-2 pr-3">Provider</th>
                                    <th className="py-2 pr-3">Requests</th>
                                    <th className="py-2 pr-3">OK</th>
                                    <th className="py-2 pr-3">Errors</th>
                                    <th className="py-2 pr-3">Avg Latency</th>
                                    <th className="py-2 pr-3">Tokens</th>
                                    <th className="py-2 pr-3">Cost</th>
                                    <th className="py-2">Status</th>
                                </tr>
                            </thead>
                            <tbody>
                                {providerRows.map((row, i) => {
                                    const requests = row.requestCount ?? row.requests ?? 0;
                                    const cost = row.totalCostUsd ?? row.cost ?? 0;
                                    return (
                                        <tr key={`${row.provider ?? i}`} className="border-b border-border/50">
                                            <td className="py-2 pr-3">{row.provider || '—'}</td>
                                            <td className="py-2 pr-3">{requests}</td>
                                            <td className="py-2 pr-3 text-green-400">{row.successCount ?? 0}</td>
                                            <td className="py-2 pr-3 text-red-400">{row.errorCount ?? 0}</td>
                                            <td className="py-2 pr-3">
                                                {typeof row.avgLatencyMs === 'number' && row.avgLatencyMs > 0
                                                    ? `${Math.round(row.avgLatencyMs)}ms`
                                                    : '—'}
                                            </td>
                                            <td className="py-2 pr-3">{row.tokenCount ?? 0}</td>
                                            <td className="py-2 pr-3">
                                                {cost > 0 ? `$${cost.toFixed(4)}` : '—'}
                                            </td>
                                            <td className="py-2">{row.status || '—'}</td>
                                        </tr>
                                    );
                                })}
                            </tbody>
                        </table>
                    </div>
                )}
            </div>

            {/* Routing History — always shown (local fallback store) */}
            <div className="bg-card border rounded-lg p-6">
                <h2 className="text-lg font-semibold mb-4">Routing History</h2>
                {routing.length === 0 ? (
                    <p className="text-muted-foreground italic">No routing decisions recorded yet.</p>
                ) : (
                    <div className="overflow-x-auto">
                        <table className="w-full text-sm">
                            <thead>
                                <tr className="text-left text-muted-foreground border-b">
                                    <th className="py-2 pr-3">Time</th>
                                    <th className="py-2 pr-3">Provider</th>
                                    <th className="py-2 pr-3">Model</th>
                                    <th className="py-2 pr-3">Tool</th>
                                    <th className="py-2 pr-3">Strategy</th>
                                    <th className="py-2 pr-3">Latency</th>
                                    <th className="py-2">Status</th>
                                </tr>
                            </thead>
                            <tbody>
                                {routing.map((row, i) => (
                                    <tr key={i} className="border-b border-border/50">
                                        <td className="py-2 pr-3 text-muted-foreground">
                                            {row.timestamp ? new Date(row.timestamp).toLocaleTimeString() : '—'}
                                        </td>
                                        <td className="py-2 pr-3">{row.provider || '—'}</td>
                                        <td className="py-2 pr-3 font-mono text-xs">{row.model || '—'}</td>
                                        <td className="py-2 pr-3 font-mono text-xs">{row.toolName || '—'}</td>
                                        <td className="py-2 pr-3">{row.strategy || '—'}</td>
                                        <td className="py-2 pr-3">
                                            {typeof row.latencyMs === 'number' ? `${Math.round(row.latencyMs)}ms` : '—'}
                                        </td>
                                        <td className="py-2">
                                            <span className={row.success ? 'text-green-400' : 'text-red-400'}>
                                                {row.success ? 'ok' : (row.error || 'fail')}
                                            </span>
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                )}
            </div>
        </div>
    );
}
