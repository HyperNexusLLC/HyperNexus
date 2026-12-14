/**
 * @file stats-types.ts
 * @description Shared type definitions for the Maestro statistics subsystem.
 * Shapes reconstructed from call sites in `main/stats-db.ts`,
 * `main/ipc/handlers/stats.ts`, and the type-pinning tests in
 * `src/__tests__/main/stats-db.test.ts`.
 */

/** Agent identifier used across stats records. */
export type StatsAgentType = string;

/** Query origin: interactive user input or automated run. */
export type QuerySource = 'user' | 'auto';

/**
 * A single query event recorded by the stats database.
 */
export interface QueryEvent {
  id: string;
  sessionId: string;
  agentType: StatsAgentType;
  source: QuerySource;
  startTime: number;
  duration: number;
  projectPath?: string;
  tabId?: string;
}

/**
 * A batch auto-run session (one document, many tasks).
 */
export interface AutoRunSession {
  id: string;
  sessionId: string;
  agentType: StatsAgentType;
  documentPath: string;
  startTime: number;
  duration: number;
  tasksTotal: number;
  tasksCompleted: number;
  projectPath?: string;
}

/**
 * A single task inside an auto-run session.
 */
export interface AutoRunTask {
  id: string;
  autoRunSessionId: string;
  sessionId: string;
  agentType: StatsAgentType;
  taskIndex: number;
  taskContent?: string;
  startTime: number;
  duration: number;
  success: boolean;
}

/**
 * Lifecycle record for a session (created → closed).
 */
export interface SessionLifecycleEvent {
  id: string;
  sessionId: string;
  agentType: StatsAgentType;
  projectPath?: string;
  createdAt: number;
  closedAt?: number;
  duration?: number;
  isRemote?: boolean;
}

/** Predefined time windows for stats aggregation. */
export type StatsTimeRange = 'day' | 'week' | 'month' | 'year' | 'all';

/**
 * Partial filters for querying stats.
 */
export interface StatsFilters {
  agentType?: StatsAgentType;
  source?: QuerySource;
  projectPath?: string;
}

/**
 * Aggregated statistics over a time range.
 */
export interface StatsAggregation {
  totalQueries: number;
  totalDuration: number;
  avgDuration: number;
  byAgent: Record<string, { count: number; duration: number }>;
  bySource: Record<string, number>;
  byLocation: Record<string, number>;
  byDay: Array<{ date: string; count: number; duration: number }>;
  byHour: Array<{ hour: number; count: number; duration: number }>;
  // Session lifecycle fields
  totalSessions: number;
  sessionsByAgent: Record<string, number>;
  sessionsByDay: Array<{ date: string; count: number }>;
  avgSessionDuration: number;
}
