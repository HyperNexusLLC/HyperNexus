/**
 * @file performance-metrics.ts
 * @description Lightweight performance metrics collector for Maestro main/renderer.
 * Reconstructed from call sites in `main/stats-db.ts` and
 * `renderer/components/DocumentGraph/graphDataBuilder.ts`.
 */

/** A single recorded metric entry. */
export interface PerformanceMetricEntry {
  label: string;
  duration: number;
  timestamp: number;
  context?: Record<string, unknown>;
}

/**
 * Thresholds (in milliseconds) above which a warning is emitted.
 */
export const PERFORMANCE_THRESHOLDS = {
  /** Dashboard / aggregated-stats load budget. */
  DASHBOARD_LOAD: 500,
  /** Graph build budget for small graphs (<100 documents). */
  GRAPH_BUILD_SMALL: 200,
  /** Graph build budget for large graphs (≥100 documents). */
  GRAPH_BUILD_LARGE: 1000,
} as const;

/**
 * Performance metrics logger.
 *
 * Disabled by default — enable via `setEnabled(true)`.
 * When enabled, records the last 100 `end()` calls for later analysis.
 */
export class PerformanceMetrics {
  private readonly name: string;
  private readonly logFn: (message: string, context?: string) => void;
  private enabled: boolean;
  private metrics: PerformanceMetricEntry[] = [];
  private nextId = 1;
  private readonly startTimes = new Map<number, number>();

  constructor(
    name: string,
    logFn: (message: string, context?: string) => void,
    enabled = false
  ) {
    this.name = name;
    this.logFn = logFn;
    this.enabled = enabled;
  }

  /**
   * Start a timing measurement. Returns a token to pass to `end()`.
   */
  start(): number {
    const token = this.nextId++;
    this.startTimes.set(token, performance.now());
    return token;
  }

  /**
   * End a timing measurement. Returns the elapsed duration in ms.
   */
  end(token: number, label: string, context?: Record<string, unknown>): number {
    const startTime = this.startTimes.get(token);
    this.startTimes.delete(token);
    const duration = startTime !== undefined ? performance.now() - startTime : 0;

    if (this.enabled) {
      const entry: PerformanceMetricEntry = {
        label: `${this.name}:${label}`,
        duration,
        timestamp: Date.now(),
        context,
      };
      this.metrics.push(entry);
      if (this.metrics.length > 100) {
        this.metrics.shift();
      }
      this.logFn(
        `${this.name}:${label} took ${duration.toFixed(1)}ms`,
        context ? JSON.stringify(context) : undefined
      );
    }

    return duration;
  }

  /** Enable or disable metrics collection + logging. */
  setEnabled(enabled: boolean): void {
    this.enabled = enabled;
  }

  /** Whether metrics collection is currently enabled. */
  isEnabled(): boolean {
    return this.enabled;
  }

  /** Get the last 100 recorded metric entries. */
  getMetrics(): PerformanceMetricEntry[] {
    return [...this.metrics];
  }

  /** Clear all recorded metrics. */
  clearMetrics(): void {
    this.metrics = [];
  }
}
