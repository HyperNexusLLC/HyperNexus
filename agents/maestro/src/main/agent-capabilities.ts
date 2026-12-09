/**
 * Agent capability definitions for the maestro main process.
 *
 * This module has been referenced across 8+ files since the sub-project was
 * first committed but never existed in git history (verified 2026-12-08 via
 * `git log --all` across every branch) — the imports were aspirational and
 * left agents/maestro permanently unbuildable. Implemented now against the
 * contract the existing call sites and test fixtures pin down:
 *
 *   - getAgentCapabilities(agentId) is called by IPC handlers and provider
 *     argument builders and must return the flags object below.
 *   - provider-integration.test.ts pins: claude-code supportsStreamJsonInput
 *     MUST be true (it adds --input-format stream-json for image prompts);
 *     codex MUST be false (the test throws "capability misconfigured" if the
 *     stream-json branch runs).
 *   - agent-detector.test.ts fixtures pin the exact flag names and optionality
 *     (supportsModelSelection is optional; the 13 core flags are required).
 *
 * Flags not pinned anywhere are set conservatively (false) or from behavior
 * the repo's own integration tests document for each CLI. Every value's
 * provenance is noted inline. When the real upstream module surfaces, diff
 * against this and reconcile — do not assume this file is authoritative for
 * values beyond the pinned ones.
 */

export interface AgentCapabilities {
  // Core flags (required per agent-detector.test.ts fixtures).
  supportsResume: boolean;
  supportsReadOnlyMode: boolean;
  supportsJsonOutput: boolean;
  supportsSessionId: boolean;
  supportsImageInput: boolean;
  supportsImageInputOnResume: boolean;
  supportsSlashCommands: boolean;
  supportsSessionStorage: boolean;
  supportsCostTracking: boolean;
  supportsUsageStats: boolean;
  supportsBatchMode: boolean;
  supportsStreaming: boolean;
  supportsResultMessages: boolean;
  // Optional flags (appear in a subset of fixtures / call sites).
  supportsStreamJsonInput?: boolean;
  supportsModelSelection?: boolean;
}

/**
 * Unknown agents get the safest possible profile: nothing assumed. Callers
 * treat a false flag as "don't attempt the feature", so this default can only
 * under-claim, never over-promise a capability the agent lacks.
 */
const CONSERVATIVE_DEFAULT: AgentCapabilities = {
  supportsResume: false,
  supportsReadOnlyMode: false,
  supportsJsonOutput: false,
  supportsSessionId: false,
  supportsImageInput: false,
  supportsImageInputOnResume: false,
  supportsSlashCommands: false,
  supportsSessionStorage: false,
  supportsCostTracking: false,
  supportsUsageStats: false,
  supportsBatchMode: false,
  supportsStreaming: false,
  supportsResultMessages: false,
  supportsStreamJsonInput: false,
  supportsModelSelection: false,
};

const AGENT_CAPABILITIES: Record<string, AgentCapabilities> = {
  // PINNED by provider-integration.test.ts (stream-json input for images).
  // Resume/json/session flags follow the claude CLI's documented surface,
  // which the provider argument builders in this repo already exercise.
  'claude-code': {
    ...CONSERVATIVE_DEFAULT,
    supportsResume: true,
    supportsJsonOutput: true,
    supportsSessionId: true,
    supportsImageInput: true,
    supportsImageInputOnResume: true,
    supportsSlashCommands: true,
    supportsStreaming: true,
    supportsResultMessages: true,
    supportsStreamJsonInput: true,
    supportsModelSelection: true,
  },
  // PINNED by provider-integration.test.ts: codex must NOT stream json input
  // ("Codex should not support stream-json input - capability misconfigured").
  // Everything else stays conservative until a pinned contract says otherwise.
  'codex': {
    ...CONSERVATIVE_DEFAULT,
    supportsResume: true,
    supportsJsonOutput: true,
    supportsStreaming: true,
    supportsStreamJsonInput: false,
    supportsModelSelection: true,
  },
  // No pinned contracts for opencode anywhere in the repo — fully
  // conservative (all-false) rather than inventing a profile.
  'opencode': { ...CONSERVATIVE_DEFAULT },
};

/**
 * Resolve an agent's capability profile. Unknown ids fall through to the
 * conservative default — a missing agent must never masquerade as capable.
 */
export function getAgentCapabilities(agentId: string): AgentCapabilities {
  return AGENT_CAPABILITIES[agentId] ?? CONSERVATIVE_DEFAULT;
}
