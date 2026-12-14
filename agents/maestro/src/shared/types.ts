/**
 * @file types.ts
 * @description Shared type definitions for Maestro (main + renderer).
 *
 * Reconstructed from call sites (the original module was never committed).
 * Keep field names in sync with the consuming modules.
 */

/** Identifiers for the agent CLIs Maestro drives. */
export type ToolType =
  | 'terminal'
  | 'claude-code'
  | 'codex'
  | 'gemini-cli'
  | 'qwen3-coder'
  | 'opencode'
  | 'aider';

/** Classified agent failure surfaced on the `agent-error` channel. */
export type AgentErrorType = string;

export interface AgentError {
  type: AgentErrorType;
  message: string;
  recoverable: boolean;
  agentId: string;
  sessionId: string;
  timestamp: number;
  raw?: Record<string, unknown>;
}

/** A configured SSH remote target. */
export interface SshRemoteConfig {
  id: string;
  name: string;
  host: string;
  port: number;
  username: string;
  privateKeyPath: string;
  /** When true, rely on ~/.ssh/config instead of explicit user/key. */
  useSshConfig: boolean;
  /** Optional environment variables applied on the remote. */
  remoteEnv?: Record<string, string>;
  /** Optional working directory on the remote. */
  remoteWorkingDir?: string;
}

/** Per-session / per-agent SSH override. */
export interface AgentSshRemoteConfig {
  enabled: boolean;
  /** Id of an `SshRemoteConfig` entry in the store. */
  remoteId?: string;
}

/** Result of an SSH connection test. */
export interface SshRemoteTestResult {
  success: boolean;
  message?: string;
  latencyMs?: number;
}

/** Token/context usage for an agent stream. */
export interface UsageStats {
  contextWindow?: number;
  inputTokens?: number;
  outputTokens?: number;
  cacheReadInputTokens?: number;
}

/** Aggregated per-agent statistics. */
export interface GlobalAgentStats {
  [agentId: string]: ProviderStats;
}

/** Per-provider statistics block. */
export interface ProviderStats {
  totalSessions?: number;
  totalMessages?: number;
  totalTokens?: number;
  totalCost?: number;
  [key: string]: unknown;
}
