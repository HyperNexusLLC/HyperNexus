/**
 * UI mode switch: "parity by default, superpowers on a switch."
 *
 * Implements the owner's 2026-02-08 directive (docs/product/PARITY_STRATEGY.md):
 * customer-facing surfaces present competitive PARITY by default — every
 * element a competitor has, in the expected place — while capabilities that
 * exceed or have no competitor equivalent are kept fully built but HIDDEN
 * until the mode flips to 'full'. Nothing is deleted; the flip is the demo ace.
 *
 * Contract:
 *   - Components never read the mode directly. They call isFeatureVisible(id)
 *     so future modes (per-variation layout flags, per-tenant whitelabel
 *     overrides) can slot in without touching a single surface.
 *   - Resolution order: explicit persisted toggle -> NEXT_PUBLIC_HN_EDITION-
 *     style build env (NEXT_PUBLIC_HN_UI_MODE) -> 'parity' default. The
 *     default is ALWAYS parity: a build with no configuration shows the
 *     competitor-comparable face.
 */

export type UIMode = 'parity' | 'full';

export type FeatureClass = 'parity' | 'superpower';

/**
 * Every hideable feature in the customer-facing surfaces. 'parity' = has a
 * competitor equivalent and is always shown; 'superpower' = unique to us or
 * beyond competitor functionality — hidden unless mode is 'full'.
 *
 * Classification follows docs/product/PARITY_STRATEGY.md §4. Names match the
 * dashboard route slugs so the mapping stays auditable.
 */
export const FEATURE_CLASS = {
  // Competitor-equivalent surfaces (Claude.ai / ChatGPT / Cursor chrome).
  'overview': 'parity',
  'sessions': 'parity',
  'agents': 'parity',
  'settings': 'parity',
  'security': 'parity',
  'billing': 'parity',
  'api-keys': 'parity',
  'library': 'parity',
  'mcp': 'parity',
  'terminal': 'parity',
  'code': 'parity',
  'audit': 'parity',
  // Unique-to-us / beyond-parity surfaces (hidden in parity mode).
  'session-observatory': 'superpower',
  'brain': 'superpower',
  'chronicle': 'superpower',
  'council': 'superpower',
  'workshop': 'superpower',
  'autopilot': 'superpower',
  'conductor': 'superpower',
  'swarm': 'superpower',
  'hardware': 'superpower',
  'cold-archive': 'superpower',
} as const satisfies Record<string, FeatureClass>;

export type FeatureId = keyof typeof FEATURE_CLASS;

const STORAGE_KEY = 'hn-ui-mode';

/**
 * Session-only toggle state. localStorage is the persistence layer, but it
 * can be absent (test env, privacy modes) — the toggle must still work for
 * the current session, so the in-memory value always applies when set.
 */
let sessionOverride: UIMode | null = null;

/**
 * The persisted per-user override (set by the demo toggle). Read lazily so
 * this module stays importable on the server where window does not exist.
 */
function readPersistedMode(): UIMode | null {
  try {
    const w = (globalThis as { window?: unknown }).window as
      | { localStorage?: { getItem(k: string): string | null } }
      | undefined;
    const raw = w?.localStorage?.getItem(STORAGE_KEY);
    return raw === 'full' || raw === 'parity' ? raw : null;
  } catch {
    // Storage can be blocked (privacy modes); fall through to env/default.
    return null;
  }
}

/**
 * Resolve the current mode: persisted toggle, then build env, then parity.
 * The env is read at call time (not module load) so tests can stub it.
 */
export function resolveUiMode(): UIMode {
  if (sessionOverride) return sessionOverride;
  const persisted = readPersistedMode();
  if (persisted) return persisted;
  const env = (globalThis as { process?: { env?: Record<string, string | undefined> } })
    .process?.env?.NEXT_PUBLIC_HN_UI_MODE;
  return env === 'full' ? 'full' : 'parity';
}

/**
 * The ONLY visibility API surfaces may consult. Unknown ids are hidden —
 * a typo must not accidentally leak a superpower into the parity face.
 */
export function isFeatureVisible(id: string): boolean {
  const cls = (FEATURE_CLASS as Record<string, FeatureClass | undefined>)[id];
  if (!cls) return false;
  return cls === 'parity' || resolveUiMode() === 'full';
}

/**
 * Persist the mode override (wired to the demo toggle). Invalid values clear
 * the override back to the env/default chain.
 */
export function setUiMode(mode: UIMode | null): void {
  sessionOverride = mode;
  try {
    const w = (globalThis as { window?: unknown }).window as
      | { localStorage?: { removeItem(k: string): void; setItem(k: string, v: string): void } }
      | undefined;
    if (!w?.localStorage) return;
    if (mode === null) {
      w.localStorage.removeItem(STORAGE_KEY);
    } else {
      w.localStorage.setItem(STORAGE_KEY, mode);
    }
  } catch {
    // Best-effort persistence — the mode still applies for this session via
    // resolveUiMode()'s env chain on the next build.
  }
}
