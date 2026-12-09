/**
 * Shared renderer-side types.
 *
 * Never existed in git history (verified 2026-12-08) — its consumers
 * (contextSummarizer, contextExtractor and friends) were committed as tests
 * only. LogEntry's shape is pinned exactly by the test fixtures (createMockLog
 * returns id/timestamp/source/text; observed source values are 'user', 'ai',
 * 'stdout'). The field is a plain string rather than a closed union because
 * live agent streams emit additional sources the fixtures do not enumerate.
 *
 * AITab / Session land alongside the specs that pin them (contextExtractor,
 * inlineWizardDocumentGeneration) — do not invent them here.
 */

export interface LogEntry {
  id: string;
  timestamp: number;
  source: string;
  text: string;
}
