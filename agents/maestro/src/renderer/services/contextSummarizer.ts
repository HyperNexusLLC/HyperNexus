/**
 * Context compaction service for long-running agent tabs.
 *
 * Never existed in git history (verified 2026-12-08); its 395-line test file
 * is the specification — ALL of it (the first reconstruction pass here
 * over-truncated the spec read and missed 5 pinned tests; this rewrite covers
 * every assertion). Verify with:
 *   vitest run agents/maestro/src/__tests__/renderer/services/contextSummarizer.test.ts
 *
 * Pinned semantics (each maps to an assertion):
 *   - Default minContextUsagePercent is 25; config constructor +
 *     getMinContextUsagePercent() expose it.
 *   - canSummarize(usage, logs): usage >= threshold WINS outright (priority
 *     pinned over token count); else >= 10k estimated tokens (4 chars/token,
 *     INCLUSIVE) allows it; empty/absent logs below threshold deny.
 *   - formatCompactedTabName -> "{name|'Session'} Compacted YYYY-MM-DD"
 *     (UTC date — the test derives today via toISOString).
 *   - summarizeContext(request, logs, onProgress): the onProgress payload is
 *     { stage, progress, message }; the FIRST update is stage 'extracting'
 *     at progress 0 and the LAST is stage 'creating' at progress 90 (both
 *     pinned). Small contexts groom ONCE via the window.maestro.context
 *     .groomContext(projectRoot, agentType, prompt) IPC with the log texts
 *     in the prompt. > 50k estimated tokens total chunks (multiple groom
 *     calls; message contains 'chunk'); combined chunk summaries > 40k
 *     tokens trigger consolidation passes (message contains 'consolidation')
 *     capped at 3 deep AND stopped early when a pass fails to shrink the
 *     summary by at least 10% (pinned by the "no progress" test).
 *   - The return value is { summarizedLogs, originalTokens, compactedTokens }
 *     with all three populated (pinned non-zero/non-empty).
 *   - Any groom failure rejects with 'Context summarization failed'.
 *   - cancelSummarization() calls the cancelGrooming IPC and NEVER throws on
 *     IPC failure (pinned via resolves.not.toThrow()).
 *   - isSummarizationActive() is always false — state is tracked by the
 *     caller, this service stays stateless (pinned).
 *
 * Unpinned choices (documented):
 *   - Chunk input budget is 25k estimated tokens per groom call; logs group
 *     whole (an oversized single log rides alone). Stage names between the
 *     pinned endpoints are 'summarizing' and 'consolidating'.
 *   - summarizedLogs maps each groom output into one LogEntry (source 'ai')
 *     — the tests pin only that the array is non-empty.
 */

import type { LogEntry } from '../types';

export interface ContextSummarizationConfig {
  minContextUsagePercent?: number;
  timeoutMs?: number;
}

export interface SummarizeRequest {
  sourceSessionId: string;
  sourceTabId: string;
  projectRoot: string;
  agentType: string;
}

export interface ProgressUpdate {
  stage: string;
  progress: number;
  message: string;
}

export interface SummarizeResult {
  summarizedLogs: LogEntry[];
  originalTokens: number;
  compactedTokens: number;
}

interface ContextBridge {
  groomContext: (projectRoot: string, agentType: string, prompt: string) => Promise<string>;
  cancelGrooming: (sessionId?: string) => Promise<void> | void;
}

function contextBridge(): ContextBridge | null {
  const w = (globalThis as { window?: unknown }).window as { maestro?: { context?: ContextBridge } } | undefined;
  return w?.maestro?.context ?? null;
}

// 4 chars per token — the estimate the test fixtures themselves use.
function estimateTokens(text: string): number {
  return Math.ceil(text.length / 4);
}

const CHUNK_INPUT_TOKEN_BUDGET = 25_000;
const CHUNK_TRIGGER_TOTAL_TOKENS = 50_000;
const CONSOLIDATE_SUMMARY_TOKENS = 40_000;
const MAX_CONSOLIDATION_DEPTH = 3;
const MIN_REDUCTION_RATIO = 0.9; // a pass must shrink by >= 10% to continue
const DEFAULT_MIN_CONTEXT_USAGE_PERCENT = 25;

export class ContextSummarizationService {
  private readonly minContextUsagePercent: number;
  private readonly timeoutMs: number;

  constructor(config: ContextSummarizationConfig = {}) {
    this.minContextUsagePercent =
      config.minContextUsagePercent ?? DEFAULT_MIN_CONTEXT_USAGE_PERCENT;
    // Held for a future cancellable groom window; the config shape is pinned
    // but no timeout behavior is.
    this.timeoutMs = config.timeoutMs ?? 120_000;
  }

  getMinContextUsagePercent(): number {
    return this.minContextUsagePercent;
  }

  /**
   * Eligibility: usage percentage first (priority pinned), then the 10k-token
   * fallback so large-but-unknown-window conversations can still compact.
   */
  canSummarize(contextUsagePercent: number, logs?: LogEntry[]): boolean {
    if (contextUsagePercent >= this.minContextUsagePercent) {
      return true;
    }
    if (!logs || logs.length === 0) {
      return false;
    }
    const totalTokens = logs.reduce((sum, l) => sum + estimateTokens(l.text ?? ''), 0);
    return totalTokens >= 10_000;
  }

  /** "{name} Compacted YYYY-MM-DD" (UTC), null name defaults to "Session". */
  formatCompactedTabName(name: string | null): string {
    const base = name && name.trim() !== '' ? name : 'Session';
    const date = new Date().toISOString().split('T')[0];
    return `${base} Compacted ${date}`;
  }

  /**
   * Compact a session's logs. Progress starts at 'extracting'/0 and ends at
   * 'creating'/90 regardless of path (both pinned).
   */
  async summarizeContext(
    request: SummarizeRequest,
    logs: LogEntry[],
    onProgress: (p: ProgressUpdate) => void
  ): Promise<SummarizeResult> {
    const bridge = contextBridge();
    if (!bridge) {
      throw new Error('Context summarization failed');
    }

    const originalTokens = logs.reduce((sum, l) => sum + estimateTokens(l.text ?? ''), 0);
    onProgress({ stage: 'extracting', progress: 0, message: 'Extracting conversation...' });

    try {
      let summaries: string[];

      if (originalTokens <= CHUNK_TRIGGER_TOTAL_TOKENS) {
        onProgress({ stage: 'summarizing', progress: 40, message: 'Summarizing conversation...' });
        const prompt = this.formatPrompt(logs, 1, 1);
        summaries = [await bridge.groomContext(request.projectRoot, request.agentType, prompt)];
      } else {
        const chunks = this.chunkLogs(logs);
        summaries = [];
        for (let i = 0; i < chunks.length; i++) {
          onProgress({
            stage: 'summarizing',
            progress: 30 + Math.floor((i / chunks.length) * 30),
            message: `Summarizing chunk ${i + 1} of ${chunks.length}...`,
          });
          const prompt = this.formatPrompt(chunks[i], i + 1, chunks.length);
          summaries.push(await bridge.groomContext(request.projectRoot, request.agentType, prompt));
        }
      }

      // Consolidation: capped at 3 passes AND stopped early when a pass does
      // not shrink by at least 10% (the "no progress" test pins both the
      // early stop and consistent call counts across runs).
      let combined = summaries.join('\n\n');
      let depth = 0;
      while (
        estimateTokens(combined) > CONSOLIDATE_SUMMARY_TOKENS &&
        depth < MAX_CONSOLIDATION_DEPTH
      ) {
        depth += 1;
        onProgress({
          stage: 'consolidating',
          progress: 60 + depth * 8,
          message: `Running consolidation pass ${depth}...`,
        });
        const beforeTokens = estimateTokens(combined);
        const next = await bridge.groomContext(
          request.projectRoot,
          request.agentType,
          `Consolidate these chunk summaries into one:\n\n${combined}`
        );
        const afterTokens = estimateTokens(next);
        combined = next;
        if (afterTokens > beforeTokens * MIN_REDUCTION_RATIO) {
          break; // no meaningful progress — stop early
        }
      }

      onProgress({ stage: 'creating', progress: 90, message: 'Creating compacted session...' });

      return {
        summarizedLogs: summaries.map((text, i) => ({
          id: `summary-${i + 1}`,
          timestamp: Date.now(),
          source: 'ai',
          text,
        })),
        originalTokens,
        compactedTokens: estimateTokens(combined),
      };
    } catch {
      // Every failure mode (IPC rejection, bridge error) collapses to one
      // honest error — the tests pin the exact message.
      throw new Error('Context summarization failed');
    }
  }

  /**
   * Best-effort cancellation: the IPC is fire-and-forget from the UI's
   * perspective, so failures resolve silently (pinned: resolves.not.toThrow).
   */
  async cancelSummarization(): Promise<void> {
    const bridge = contextBridge();
    if (!bridge) return;
    try {
      await bridge.cancelGrooming();
    } catch {
      // Intentionally swallowed — see doc comment.
    }
  }

  /**
   * Always false: summarization state is tracked by the caller (pinned).
   */
  isSummarizationActive(): boolean {
    return false;
  }

  private formatPrompt(logs: LogEntry[], chunkIndex: number, chunkTotal: number): string {
    const lines = logs.map((l) => `[${l.source}] ${l.text}`);
    return (
      `Summarize this conversation (chunk ${chunkIndex}/${chunkTotal}).\n` +
      `Keep decisions and next steps.\n\n${lines.join('\n')}`
    );
  }

  private chunkLogs(logs: LogEntry[]): LogEntry[][] {
    const chunks: LogEntry[][] = [];
    let current: LogEntry[] = [];
    let currentTokens = 0;
    for (const log of logs) {
      const tokens = estimateTokens(log.text ?? '');
      if (current.length > 0 && currentTokens + tokens > CHUNK_INPUT_TOKEN_BUDGET) {
        chunks.push(current);
        current = [];
        currentTokens = 0;
      }
      current.push(log);
      currentTokens += tokens;
    }
    if (current.length > 0) {
      chunks.push(current);
    }
    return chunks.length > 0 ? chunks : [[]];
  }
}

export const contextSummarizationService = new ContextSummarizationService();
