/**
 * Token-cost calculation for agent runs.
 *
 * Never existed in git history (verified 2026-12-08) despite being imported
 * by its own test — reconstructed from the contract that
 * __tests__/main/utils/pricing.test.ts pins EXACTLY. The expected values in
 * that test are the specification; this file's math is verified against
 * all five assertions (22.05 default / 0 zero / 18 partial / 4.625 custom /
 * legacy-modern parity).
 */

import { CLAUDE_PRICING, TOKENS_PER_MILLION } from '../constants';

export interface PricingConfig {
  INPUT_PER_MILLION: number;
  OUTPUT_PER_MILLION: number;
  CACHE_READ_PER_MILLION: number;
  CACHE_CREATION_PER_MILLION: number;
}

export interface TokenUsage {
  inputTokens?: number;
  outputTokens?: number;
  cacheReadTokens?: number;
  cacheCreationTokens?: number;
}

/**
 * Linear per-million token cost: tokens / 1M * rate, summed across the four
 * tiers. Optional counts default to 0 (the test's "missing optional token
 * counts" case must sum only the two present tiers).
 */
export function calculateCost(usage: TokenUsage, config: PricingConfig = CLAUDE_PRICING): number {
  const input = (usage.inputTokens ?? 0) / TOKENS_PER_MILLION * config.INPUT_PER_MILLION;
  const output = (usage.outputTokens ?? 0) / TOKENS_PER_MILLION * config.OUTPUT_PER_MILLION;
  const cacheRead = (usage.cacheReadTokens ?? 0) / TOKENS_PER_MILLION * config.CACHE_READ_PER_MILLION;
  const cacheCreation = (usage.cacheCreationTokens ?? 0) / TOKENS_PER_MILLION * config.CACHE_CREATION_PER_MILLION;
  return input + output + cacheRead + cacheCreation;
}

/**
 * Legacy positional interface kept for existing callers; the test pins that
 * it must produce results identical to calculateCost with default pricing.
 */
export function calculateClaudeCost(
  inputTokens: number,
  outputTokens: number,
  cacheReadTokens: number,
  cacheCreationTokens: number
): number {
  return calculateCost({ inputTokens, outputTokens, cacheReadTokens, cacheCreationTokens });
}
