/**
 * Context-window usage estimation for the session UI.
 *
 * Never existed in git history (verified 2026-12-08) despite a complete
 * 201-line test file being committed alongside it. That test is the
 * specification — every behavior below is pinned by an assertion there, and
 * the suite runs green against this implementation (verify with:
 * vitest run agents/maestro/src/__tests__/renderer/utils/contextUsage.test.ts).
 *
 * Pinned semantics:
 *   - Used tokens = inputTokens + outputTokens + cacheReadInputTokens
 *     (cacheCreationInputTokens is deliberately EXCLUDED — the tests compute
 *     expected values without it).
 *   - Window: a positive stats.contextWindow wins; negative/undefined is
 *     treated as missing and falls back to DEFAULT_CONTEXT_WINDOWS[agent].
 *   - Agents with a 0/missing default window ('terminal', or no agent given)
 *     resolve to null — the UI shows "n/a" rather than a misleading 0%.
 *   - Result is Math.round(pct), hard-capped at 100.
 *
 * Unpinned by tests (documented choice): a 'terminal' agent WITH an explicit
 * positive contextWindow resolves that window and returns a percentage. The
 * null-for-terminal assertions all run with a missing window, so this reading
 * keeps "explicit beats inferred" consistent with the rest of the function.
 */

import type { UsageStats } from '../../shared/types';

/**
 * Per-agent fallback context windows (tokens). terminal is 0 on purpose —
 * a plain terminal has no model context, and 0 maps to the null path.
 */
export const DEFAULT_CONTEXT_WINDOWS: Record<string, number> = {
  'claude-code': 200_000,
  'claude': 200_000,
  'codex': 200_000,
  'opencode': 128_000,
  'aider': 128_000,
  'terminal': 0,
};

/**
 * Estimate what fraction of the context window is consumed. Returns null
 * when no meaningful window exists (no agent, or an agent without a model
 * context). Never throws — defensive on undefined token fields because the
 * stats come from live agent streams that omit fields on early turns.
 */
export function estimateContextUsage(stats: UsageStats, agent?: string): number | null {
  // Explicit window only counts when it is a real positive number; the tests
  // pin that -100 and undefined both fall through to the default map.
  const providedWindow = typeof stats.contextWindow === 'number' && stats.contextWindow > 0
    ? stats.contextWindow
    : 0;
  const defaultWindow = agent ? (DEFAULT_CONTEXT_WINDOWS[agent] ?? 0) : 0;
  const window = providedWindow > 0 ? providedWindow : defaultWindow;

  // No resolvable window -> the UI must show "n/a", not a fake 0%.
  if (window <= 0) {
    return null;
  }

  const used =
    (stats.inputTokens ?? 0) +
    (stats.outputTokens ?? 0) +
    (stats.cacheReadInputTokens ?? 0);

  const pct = Math.round((used / window) * 100);
  return Math.min(pct, 100);
}
