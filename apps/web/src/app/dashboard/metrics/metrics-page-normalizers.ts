export interface NormalizedMetricBucket {
    time: number;
    count: number;
    valueAvg: number;
}

export interface NormalizedMetricsData {
    totalEvents: number;
    averages: {
        memoryHeap: number | null;
        memoryRss: number | null;
        systemLoad: number | null;
    };
    countRows: Array<{ type: string; count: number }>;
    series: NormalizedMetricBucket[];
    maxSeriesCount: number;
    firstSeriesTime: number | null;
    lastSeriesTime: number | null;
}

export interface NormalizedCacheCounter {
    hits: number;
    misses: number;
    entries: number;
    hitRatePct: number | null;
}

export interface NormalizedRouteLatencyRow {
    route: string;
    count: number;
    errors: number;
    p50Ms: number;
    p95Ms: number;
    p99Ms: number;
    maxMs: number;
    avgMs: number;
}

export interface NormalizedKernelObservability {
    available: boolean;
    version: string | null;
    uptimeSec: number | null;
    memory: {
        l2Vault: number;
        ftsIndexed: number;
        scratchpadKeys: number;
    };
    repograph: {
        built: boolean;
        fileCount: number;
        symbolCount: number;
        edgeCount: number;
    };
    caches: {
        memoriesJson: NormalizedCacheCounter;
        embedCache: NormalizedCacheCounter;
        vecCache: NormalizedCacheCounter;
        /** MiniLM embedder load state (2026-12-07: modelLoaded:false went unnoticed for weeks). */
        embedModelLoaded: boolean;
        /** Verbatim loader failure; empty when healthy — the WHY behind modelLoaded:false. */
        embedError: string;
        /** Embedded rows on disk (vec_l2_vault); null = unknown, never a fake 0. */
        vecStoreRows: number | null;
        /** Total L2 records (l2_vault); null = unknown. */
        vecVaultRows: number | null;
    };
    totalTrackedRequests: number;
    totalTrackedErrors: number;
    routes: NormalizedRouteLatencyRow[];
}

const asFiniteNumber = (value: unknown): number | null => {
    return typeof value === 'number' && Number.isFinite(value) ? value : null;
};

const asNonNegativeNumber = (value: unknown, fallback = 0): number => {
    const parsed = asFiniteNumber(value);
    if (parsed === null) return fallback;
    return parsed >= 0 ? parsed : fallback;
};

const asRecord = (value: unknown): Record<string, unknown> => {
    return value && typeof value === 'object' ? (value as Record<string, unknown>) : {};
};

const normalizeCacheCounter = (raw: unknown): NormalizedCacheCounter => {
    const rec = asRecord(raw);
    const hits = asNonNegativeNumber(rec.hits, 0);
    const misses = asNonNegativeNumber(rec.misses ?? rec.loads, 0);
    const entries = asNonNegativeNumber(rec.entries ?? rec.records ?? rec.rows, 0);
    const total = hits + misses;
    return {
        hits,
        misses,
        entries,
        hitRatePct: total > 0 ? Math.round((hits / total) * 1000) / 10 : null,
    };
};

export const normalizeKernelObservability = (
    summaryPayload: unknown,
    latencyPayload?: unknown,
): NormalizedKernelObservability => {
    const rawSummary = asRecord(summaryPayload);
    const summary = rawSummary.data && typeof rawSummary.data === 'object'
        ? asRecord(rawSummary.data)
        : rawSummary;
    const rawLatency = asRecord(latencyPayload);
    const latencyRoot = rawLatency.data && typeof rawLatency.data === 'object'
        ? asRecord(rawLatency.data)
        : Object.keys(rawLatency).length > 0
            ? rawLatency
            : asRecord(summary.latency);

    const mem = asRecord(summary.memory);
    const rg = asRecord(summary.repograph);
    const caches = asRecord(summary.caches);

    const rawRoutes = Array.isArray(latencyRoot.routes)
        ? latencyRoot.routes
        : Array.isArray(latencyRoot.topRoutes)
            ? latencyRoot.topRoutes
            : [];

    const routes: NormalizedRouteLatencyRow[] = rawRoutes
        .map((r) => {
            const item = asRecord(r);
            const route = typeof item.route === 'string' ? item.route.trim() : '';
            return {
                route,
                count: asNonNegativeNumber(item.count, 0),
                errors: asNonNegativeNumber(item.errors, 0),
                p50Ms: asNonNegativeNumber(item.p50Ms, 0),
                p95Ms: asNonNegativeNumber(item.p95Ms, 0),
                p99Ms: asNonNegativeNumber(item.p99Ms, 0),
                maxMs: asNonNegativeNumber(item.maxMs, 0),
                avgMs: asNonNegativeNumber(item.avgMs, 0),
            };
        })
        .filter((r) => r.route.length > 0);

    const available = Boolean(summary.ok === true || typeof summary.version === 'string' || routes.length > 0);

    const embRec = asRecord(caches.embedCache);
    const vecRec = asRecord(caches.vecCache);

    return {
        available,
        version: typeof summary.version === 'string' && summary.version.trim() ? summary.version.trim() : null,
        uptimeSec: asFiniteNumber(summary.uptimeSec),
        memory: {
            l2Vault: asNonNegativeNumber(mem.l2Vault ?? mem.count, 0),
            ftsIndexed: asNonNegativeNumber(mem.ftsIndexed, 0),
            scratchpadKeys: asNonNegativeNumber(mem.scratchpadKeys, 0),
        },
        repograph: (() => {
            const rgStats = asRecord(rg.stats ?? rg.Stats);
            const fallbackSymbols =
                asNonNegativeNumber(rgStats.totalFunctions ?? rgStats.TotalFunctions, 0) +
                asNonNegativeNumber(rgStats.totalTypes ?? rgStats.TotalTypes, 0);
            return {
                built: Boolean(rg.built ?? rg.Built ?? rg.ready ?? rg.Ready),
                fileCount: asNonNegativeNumber(
                    rg.fileCount ?? rg.FileCount ?? rgStats.totalFiles ?? rgStats.TotalFiles,
                    0,
                ),
                symbolCount: asNonNegativeNumber(
                    rg.symbolCount ?? rg.SymbolCount ?? (fallbackSymbols > 0 ? fallbackSymbols : undefined),
                    0,
                ),
                edgeCount: asNonNegativeNumber(
                    rg.edgeCount ?? rg.EdgeCount ?? rgStats.totalEdges ?? rgStats.TotalEdges,
                    0,
                ),
            };
        })(),
        caches: {
            memoriesJson: normalizeCacheCounter(caches.memoriesJson),
            embedCache: normalizeCacheCounter(caches.embedCache),
            vecCache: normalizeCacheCounter(caches.vecCache),
            // 2026-12-07 honesty fields: embedder state + on-disk store rows
            // must flow through. null = unknown, never a fake zero (the
            // "39,855 stored vs 0 cached" misread that masked the dead pipeline).
            embedModelLoaded: Boolean(embRec.modelLoaded),
            embedError: typeof embRec.embedError === 'string' ? embRec.embedError : '',
            vecStoreRows: asFiniteNumber(vecRec.storeRows),
            vecVaultRows: asFiniteNumber(vecRec.vaultRows),
        },
        totalTrackedRequests: asNonNegativeNumber(latencyRoot.totalRequests, 0),
        totalTrackedErrors: asNonNegativeNumber(latencyRoot.totalErrors, 0),
        routes,
    };
};

export const normalizeMetricsData = (payload: unknown): NormalizedMetricsData => {
    const source = asRecord(payload);
    const averages = asRecord(source.averages);
    const counts = asRecord(source.counts);

    const series = Array.isArray(source.series)
        ? source.series.map((rawBucket) => {
            const bucket = asRecord(rawBucket);
            return {
                time: asNonNegativeNumber(bucket.time, 0),
                count: asNonNegativeNumber(bucket.count, 0),
                valueAvg: asNonNegativeNumber(bucket.value_avg, 0),
            };
        })
        : [];

    const countRows = Object.entries(counts)
        .map(([type, rawCount]) => ({
            type,
            count: asNonNegativeNumber(rawCount, 0),
        }))
        .filter((row) => row.type.trim().length > 0);

    const maxSeriesCount = Math.max(1, ...series.map((bucket) => bucket.count));

    return {
        totalEvents: asNonNegativeNumber(source.totalEvents, 0),
        averages: {
            memoryHeap: asFiniteNumber(averages.memory_heap),
            memoryRss: asFiniteNumber(averages.memory_rss),
            systemLoad: asFiniteNumber(averages.system_load),
        },
        countRows,
        series,
        maxSeriesCount,
        firstSeriesTime: series.length > 0 ? series[0].time : null,
        lastSeriesTime: series.length > 0 ? series[series.length - 1].time : null,
    };
};
