import { describe, expect, it } from 'vitest';

import { normalizeKernelObservability, normalizeMetricsData } from './metrics-page-normalizers';

describe('metrics page normalizers', () => {
  it('normalizes malformed metrics payload into safe defaults', () => {
    const normalized = normalizeMetricsData({
      totalEvents: 'bad',
      averages: {
        memory_heap: 1024,
        memory_rss: null,
        system_load: 'n/a',
      },
      counts: {
        requests: 8,
        errors: 'oops',
        '': 99,
      },
      series: [
        { time: 1710000000000, count: 5, value_avg: 1.2 },
        { time: 'bad', count: -4, value_avg: undefined },
        null,
      ],
    } as any);

    expect(normalized.totalEvents).toBe(0);
    expect(normalized.averages).toEqual({
      memoryHeap: 1024,
      memoryRss: null,
      systemLoad: null,
    });
    expect(normalized.countRows).toEqual([
      { type: 'requests', count: 8 },
      { type: 'errors', count: 0 },
    ]);
    expect(normalized.series).toEqual([
      { time: 1710000000000, count: 5, valueAvg: 1.2 },
      { time: 0, count: 0, valueAvg: 0 },
      { time: 0, count: 0, valueAvg: 0 },
    ]);
    expect(normalized.maxSeriesCount).toBe(5);
    expect(normalized.firstSeriesTime).toBe(1710000000000);
    expect(normalized.lastSeriesTime).toBe(0);
  });

  it('returns safe empty structures for non-object payload', () => {
    const normalized = normalizeMetricsData(undefined);

    expect(normalized).toEqual({
      totalEvents: 0,
      averages: {
        memoryHeap: null,
        memoryRss: null,
        systemLoad: null,
      },
      countRows: [],
      series: [],
      maxSeriesCount: 1,
      firstSeriesTime: null,
      lastSeriesTime: null,
    });
  });

  it('normalizes kernel observability summary and latency histogram payloads', () => {
    const obs = normalizeKernelObservability(
      {
        ok: true,
        version: '1.0.77',
        uptimeSec: 320,
        memory: { l2Vault: 920, ftsIndexed: 920, scratchpadKeys: 48 },
        repograph: { built: true, fileCount: 810, symbolCount: 4120, edgeCount: 1930 },
        caches: {
          memoriesJson: { hits: 18, misses: 2, entries: 14500 },
          embedCache: { hits: 45, misses: 5, entries: 50 },
          vecCache: { hits: 9, loads: 1, rows: 920 },
        },
      },
      {
        ok: true,
        data: {
          totalRequests: 140,
          totalErrors: 1,
          routes: [
            { route: 'GET /api/memory/fts-search', count: 42, errors: 0, p50Ms: 1.4, p95Ms: 4.8, p99Ms: 6.1, maxMs: 8.2, avgMs: 2.0 },
            { route: '', count: 99 },
          ],
        },
      },
    );

    expect(obs.available).toBe(true);
    expect(obs.version).toBe('1.0.77');
    expect(obs.memory).toEqual({ l2Vault: 920, ftsIndexed: 920, scratchpadKeys: 48 });
    expect(obs.repograph).toEqual({ built: true, fileCount: 810, symbolCount: 4120, edgeCount: 1930 });
    expect(obs.caches.memoriesJson.hitRatePct).toBe(90);
    expect(obs.caches.embedCache.hitRatePct).toBe(90);
    expect(obs.caches.vecCache).toEqual({ hits: 9, misses: 1, entries: 920, hitRatePct: 90 });
    expect(obs.totalTrackedRequests).toBe(140);
    expect(obs.routes).toHaveLength(1);
    expect(obs.routes[0].route).toBe('GET /api/memory/fts-search');
  });

  it('marks kernel observability unavailable when payloads are null/offline', () => {
    const obs = normalizeKernelObservability(null, null);
    expect(obs.available).toBe(false);
    expect(obs.caches.memoriesJson.hitRatePct).toBeNull();
    expect(obs.routes).toEqual([]);
    // 2026-12-07 honesty fields: missing embedder state is false/'' and
    // missing store counts are null - unknown, never a fake zero.
    expect(obs.caches.embedModelLoaded).toBe(false);
    expect(obs.caches.embedError).toBe('');
    expect(obs.caches.vecStoreRows).toBeNull();
    expect(obs.caches.vecVaultRows).toBeNull();
  });

  it('normalizes nested Go RepoGraph stats (ready + stats.totalFiles/totalFunctions/totalTypes/totalEdges)', () => {
    const obs = normalizeKernelObservability({
      ok: true,
      success: true,
      data: {
        ok: true,
        version: '1.0.80',
        uptimeSec: 120,
        memory: { l2Vault: 939, ftsIndexed: 939, scratchpadKeys: 411 },
        repograph: {
          ready: true,
          stats: { totalFiles: 1616, totalFunctions: 5745, totalTypes: 918, totalEdges: 6079 },
        },
        caches: {
          memoriesJson: { hits: 40, misses: 1, entries: 6140 },
        },
      },
    });

    expect(obs.available).toBe(true);
    expect(obs.version).toBe('1.0.80');
    expect(obs.repograph).toEqual({
      built: true,
      fileCount: 1616,
      symbolCount: 6663,
      edgeCount: 6079,
    });
  });
});
