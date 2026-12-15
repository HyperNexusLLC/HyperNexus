/**
 * renderer/types/contextMerge — types for cross-agent context merging.
 * Reconstructed from test suite imports.
 */
import type { LogEntry } from '../types';

export interface ContextUsageStats {
  inputTokens: number;
  outputTokens: number;
  cacheReadTokens: number;
  cacheCreationTokens: number;
  costUsd: number;
}

export interface ContextSource {
  type: 'tab' | 'session';
  sessionId: string;
  tabId?: string;
  agentSessionId?: string | null;
  projectRoot: string;
  name: string;
  logs: LogEntry[];
  agentType: string;
  usageStats?: ContextUsageStats;
}
