/**
 * renderer/utils/shortcutFormatter — keyboard shortcut display formatting.
 *
 * Reconstructed from call sites (AutoRun, AutoRunnerHelpModal, FilePreview,
 * GroupChat*) and the AutoRun.test.tsx contract: on non-Mac hosts
 * `['Meta', 'Shift', 'e']` formats as `Ctrl+Shift+E`. Mac hosts use the
 * conventional symbol form (⌘⇧E).
 */

const IS_MAC =
  typeof navigator !== 'undefined' &&
  /mac|iphone|ipad|ipod/i.test(navigator.platform || navigator.userAgent || '');

const KEY_LABELS_NON_MAC: Record<string, string> = {
  meta: 'Ctrl',
  ctrl: 'Ctrl',
  control: 'Ctrl',
  alt: 'Alt',
  option: 'Alt',
  shift: 'Shift',
  enter: 'Enter',
  return: 'Enter',
  escape: 'Esc',
  esc: 'Esc',
  space: 'Space',
  tab: 'Tab',
  backspace: 'Backspace',
  delete: 'Delete',
  arrowup: 'Up',
  arrowdown: 'Down',
  arrowleft: 'Left',
  arrowright: 'Right',
  up: 'Up',
  down: 'Down',
  left: 'Left',
  right: 'Right',
};

const KEY_LABELS_MAC: Record<string, string> = {
  meta: '⌘',
  cmd: '⌘',
  command: '⌘',
  ctrl: '⌃',
  control: '⌃',
  alt: '⌥',
  option: '⌥',
  shift: '⇧',
  enter: '↩',
  return: '↩',
  escape: '⎋',
  esc: '⎋',
  space: 'Space',
  tab: '⇥',
  backspace: '⌫',
  delete: '⌦',
  arrowup: '↑',
  arrowdown: '↓',
  arrowleft: '←',
  arrowright: '→',
  up: '↑',
  down: '↓',
  left: '←',
  right: '→',
};

function formatKey(key: string): string {
  const lower = key.toLowerCase();
  const labels = IS_MAC ? KEY_LABELS_MAC : KEY_LABELS_NON_MAC;
  if (labels[lower]) return labels[lower];
  // Single-character keys display uppercase (e -> E, 1 -> 1)
  if (key.length === 1) return key.toUpperCase();
  return key;
}

/**
 * Format a shortcut key combo for display in tooltips and help text.
 * `['Meta', 'Shift', 'e']` -> `Ctrl+Shift+E` (non-Mac) or `⌘⇧E` (Mac).
 */
export function formatShortcutKeys(keys: string[] | undefined | null): string {
  if (!keys || keys.length === 0) return '';
  const parts = keys.map(formatKey);
  return IS_MAC ? parts.join('') : parts.join('+');
}
