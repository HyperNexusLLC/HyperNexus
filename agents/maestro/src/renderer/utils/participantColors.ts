/**
 * renderer/utils/participantColors — stable participant color assignment.
 *
 * Reconstructed from GroupChatMessages / GroupChatRightPanel / GroupChatInput
 * call sites. Colors are CSS color strings. Preference keys are session paths
 * when available (stable across renames); Moderator has no persistent
 * preference.
 */

interface ThemeLike {
  colors: Record<string, string>;
  [key: string]: unknown;
}

export interface ParticipantColorInfo {
  name: string;
  sessionPath?: string;
}

export interface ParticipantColorMapResult {
  colors: Record<string, string>;
  /** Newly assigned color indices keyed by sessionPath (persist these). */
  newPreferences: Record<string, number>;
}

/** Distinct, dark-UI-friendly palette ordered for maximum separation. */
const PALETTE = [
  '#61AFEF', // blue
  '#98C379', // green
  '#E5C07B', // yellow
  '#E06C75', // red
  '#C678DD', // purple
  '#56B6C2', // cyan
  '#D19A66', // orange
  '#7EC8E3', // sky
  '#BE5046', // brick
  '#A9A1E1', // lavender
  '#79C0FF', // bright blue
  '#7EE787', // bright green
];

const STORAGE_KEY = 'maestro.participantColorPreferences';

/**
 * Deterministic CSS color for a palette index.
 * `theme` is accepted for API parity with call sites (palette is theme-neutral).
 */
export function generateParticipantColor(index: number, theme?: ThemeLike): string {
  void theme;
  const i = ((Math.trunc(index) % PALETTE.length) + PALETTE.length) % PALETTE.length;
  return PALETTE[i];
}

/**
 * Assign a color to every name, in order. Moderator (index 0 when included
 * first by callers) lands on the first palette entry for visual consistency
 * between the participant panel and the message list.
 */
export function buildParticipantColorMap(
  names: string[],
  theme?: ThemeLike
): Record<string, string> {
  const colors: Record<string, string> = {};
  names.forEach((name, index) => {
    if (name != null && name !== '' && colors[name] === undefined) {
      colors[name] = generateParticipantColor(index, theme);
    }
  });
  return colors;
}

/**
 * Name used in @mentions: spaces become hyphens (call-site comment:
 * "Uses normalized names (spaces -> hyphens) for @mention compatibility").
 */
export function normalizeMentionName(name: string): string {
  return String(name ?? '').trim().replace(/\s+/g, '-');
}

function preferenceKey(info: ParticipantColorInfo): string | null {
  return info.sessionPath ? info.sessionPath : null;
}

function hashString(input: string): number {
  let h = 0;
  for (let i = 0; i < input.length; i++) {
    h = (h * 31 + input.charCodeAt(i)) | 0;
  }
  return Math.abs(h);
}

/**
 * Build colors for participants, honoring persisted index preferences.
 * Returns `newPreferences` for participants that were assigned a fresh index
 * and have a stable sessionPath key (Moderator / path-less entries are omitted).
 */
export function buildParticipantColorMapWithPreferences(
  participants: ParticipantColorInfo[],
  theme: ThemeLike | undefined,
  preferences: Record<string, number> | undefined
): ParticipantColorMapResult {
  const prefs = preferences ?? {};
  const colors: Record<string, string> = {};
  const newPreferences: Record<string, number> = {};
  const used = new Set<number>();

  // First pass: honor existing preferences so colors stay stable.
  for (const info of participants) {
    const key = preferenceKey(info);
    if (key != null && typeof prefs[key] === 'number') {
      const idx = prefs[key];
      colors[info.name] = generateParticipantColor(idx, theme);
      used.add(((idx % PALETTE.length) + PALETTE.length) % PALETTE.length);
    }
  }

  // Second pass: assign remaining participants deterministically.
  let next = 0;
  for (const info of participants) {
    if (colors[info.name] !== undefined) continue;
    // Prefer a stable hash of the session path so re-orders don't shuffle colors.
    const key = preferenceKey(info);
    let idx: number;
    if (key != null) {
      idx = hashString(key) % PALETTE.length;
      let probes = 0;
      while (used.has(idx) && probes < PALETTE.length) {
        idx = (idx + 1) % PALETTE.length;
        probes++;
      }
      newPreferences[key] = idx;
    } else {
      while (used.has(next) && next < PALETTE.length) next++;
      idx = next % PALETTE.length;
      next++;
    }
    used.add(idx);
    colors[info.name] = generateParticipantColor(idx, theme);
  }

  return { colors, newPreferences };
}

/** Load persisted color-index preferences (sessionPath -> index). */
export async function loadColorPreferences(): Promise<Record<string, number>> {
  try {
    if (typeof localStorage === 'undefined') return {};
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return {};
    const parsed = JSON.parse(raw) as unknown;
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return {};
    const out: Record<string, number> = {};
    for (const [k, v] of Object.entries(parsed as Record<string, unknown>)) {
      if (typeof v === 'number' && Number.isFinite(v)) out[k] = v;
    }
    return out;
  } catch {
    return {};
  }
}

/** Persist color-index preferences (merges with existing). */
export function saveColorPreferences(prefs: Record<string, number>): void {
  try {
    if (typeof localStorage === 'undefined') return;
    localStorage.setItem(STORAGE_KEY, JSON.stringify(prefs ?? {}));
  } catch {
    // quota / private-mode — color assignment still works in-memory
  }
}
