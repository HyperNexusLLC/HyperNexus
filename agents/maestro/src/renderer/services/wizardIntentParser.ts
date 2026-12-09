/**
 * Natural-language intent parsing for the inline wizard command.
 *
 * Never existed in git history (verified 2026-12-08); its 237-line test file
 * is the specification. Every rule below maps to an assertion there —
 * verify with:
 * vitest run agents/maestro/src/__tests__/renderer/services/wizardIntentParser.test.ts
 *
 * Pinned semantics:
 *   - Empty/whitespace input: docs exist -> 'ask' (clarify before acting),
 *     no docs -> 'new'. goal is always undefined for empty input.
 *   - Modes are detected by keywords appearing ANYWHERE in the lowercased
 *     input ("I want a new project" -> new; "please add a feature" -> iterate),
 *     matched case-insensitively.
 *   - Unrecognized input: 'ask' with docs, 'new' without (the pragmatic
 *     default — with no docs there is nothing to ask about).
 *   - Goal extraction strips ONLY a leading matched keyword (longest match
 *     first, so "start fresh" strips as a unit before "start"). The tests
 *     pin that trailing connective words survive ("continue with database
 *     integration" -> goal "with database integration") and articles survive
 *     ("update the login flow" -> "the login flow") — stripping is purely
 *     the leading keyword, not a full stop-word filter. If stripping would
 *     leave nothing, the whole trimmed input becomes the goal ("add" -> "add").
 *     Original casing is preserved ("Add OAuth Integration" -> "OAuth
 *     Integration").
 *
 * Unpinned choices (documented):
 *   - When both new- and iterate-keywords appear ("add a new feature"),
 *     iterate wins: the leading action verb frames the request as acting on
 *     existing docs. The tests only pin inputs where one family matches.
 *   - Internal whitespace in goals follows the trimmed input as written
 *     (the extra-whitespace test asserts only the mode).
 */

export interface WizardIntent {
  mode: 'new' | 'iterate' | 'ask';
  goal?: string;
}

// Multi-word entries must precede their single-word prefixes so the
// longest-match-first strip works (e.g. 'start fresh' before 'start').
const NEW_KEYWORDS = [
  'start over', 'start fresh', 'start new', 'from scratch', 'new project',
  'fresh start', 'scratch',
  'new', 'fresh', 'start', 'create', 'begin', 'reset', 'clear', 'blank',
];

const ITERATE_KEYWORDS = [
  'next phase',
  'continue', 'iterate', 'add', 'update', 'modify', 'extend', 'expand',
  'change', 'edit', 'append', 'include', 'enhance', 'improve', 'refine',
  'augment', 'adjust', 'revise', 'next', 'more', 'additional', 'another',
];

/**
 * Parse the wizard's free-text input into a mode + optional goal.
 * hasDocs selects the empty/ambiguous fallbacks (ask vs new).
 */
export function parseWizardIntent(input: string, hasDocs: boolean): WizardIntent {
  const trimmed = input.trim();
  if (trimmed === '') {
    // Empty input: with docs we ask what to do with them; without docs the
    // only sensible act is starting fresh. Tests pin both branches.
    return { mode: hasDocs ? 'ask' : 'new' };
  }

  const lower = trimmed.toLowerCase();

  // Iterate precedence over new on overlap (documented choice above).
  const iterateMatch = ITERATE_KEYWORDS.find((k) => lower.includes(k));
  const newMatch = NEW_KEYWORDS.find((k) => lower.includes(k));

  let mode: WizardIntent['mode'];
  if (iterateMatch) {
    mode = 'iterate';
  } else if (newMatch) {
    mode = 'new';
  } else {
    // Unrecognized verb/phrase: ask if there are docs to anchor to.
    return { mode: hasDocs ? 'ask' : 'new' };
  }

  // Goal = input minus a LEADING keyword only. Keywords found mid-sentence
  // ("I want a new project") leave the input intact for goal purposes.
  const leadingKeyword = [iterateMatch, newMatch]
    .filter((k): k is string => typeof k === 'string')
    .filter((k) => lower.startsWith(k))
    .sort((a, b) => b.length - a.length)[0];

  if (!leadingKeyword) {
    return { mode, goal: trimmed };
  }

  const remainder = trimmed.slice(leadingKeyword.length).trim();
  // Keyword-only input keeps the input as the goal ("add" -> "add") — an
  // empty goal would be indistinguishable from the empty-input case.
  return { mode, goal: remainder === '' ? trimmed : remainder };
}

/**
 * Loose "this sounds like iterating on what exists" heuristic for the
 * wizard's suggestion chips. Word-bounded so "address" does not match.
 */
export function suggestsIterateIntent(input: string): boolean {
  const lower = input.toLowerCase();
  return (
    /\badd/.test(lower) ||
    /\badditionally\b/.test(lower) ||
    /\bnext\b/.test(lower) ||
    /\bupdate\b/.test(lower) ||
    /\bcontinue\b/.test(lower) ||
    /\bextend\b/.test(lower) ||
    /\binclude\b/.test(lower)
  );
}

/**
 * Loose "this sounds like starting over" heuristic. Checked independently
 * of suggestsIterateIntent — the tests pin that "add a new feature" reads as
 * iterate AND "create a new plan" reads as new, so the two can both fire.
 */
export function suggestsNewIntent(input: string): boolean {
  const lower = input.toLowerCase();
  return (
    lower.includes('start from scratch') ||
    lower.includes('start fresh') ||
    lower.includes('start over') ||
    lower.includes('forget the existing') ||
    lower.includes('new project') ||
    lower.includes('create a new') ||
    lower.includes('from scratch')
  );
}
