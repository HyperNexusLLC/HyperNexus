import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  FEATURE_CLASS,
  isFeatureVisible,
  resolveUiMode,
  setUiMode,
} from './ui-mode';

afterEach(() => {
  vi.unstubAllEnvs();
  setUiMode(null);
});

describe('ui-mode parity switch', () => {
  it('defaults to parity mode with no configuration', () => {
    vi.stubEnv('NEXT_PUBLIC_HN_UI_MODE', '');
    expect(resolveUiMode()).toBe('parity');
  });

  it('shows competitor-equivalent features in parity mode', () => {
    setUiMode('parity');
    for (const id of ['overview', 'sessions', 'agents', 'settings', 'billing'] as const) {
      expect(FEATURE_CLASS[id]).toBe('parity');
      expect(isFeatureVisible(id)).toBe(true);
    }
  });

  it('hides superpowers in parity mode — the core directive', () => {
    setUiMode('parity');
    for (const id of ['session-observatory', 'brain', 'autopilot', 'council'] as const) {
      expect(FEATURE_CLASS[id]).toBe('superpower');
      expect(isFeatureVisible(id)).toBe(false);
    }
  });

  it('reveals superpowers when the switch flips to full', () => {
    setUiMode('full');
    expect(isFeatureVisible('session-observatory')).toBe(true);
    expect(isFeatureVisible('brain')).toBe(true);
  });

  it('hides unknown ids — a typo must not leak a superpower', () => {
    setUiMode('full');
    expect(isFeatureVisible('session-obzervatory')).toBe(false);
    expect(isFeatureVisible('')).toBe(false);
  });

  it('env override flips the default when no toggle is persisted', () => {
    setUiMode(null);
    vi.stubEnv('NEXT_PUBLIC_HN_UI_MODE', 'full');
    expect(resolveUiMode()).toBe('full');
    expect(isFeatureVisible('brain')).toBe(true);
  });

  it('persisted toggle wins over env', () => {
    vi.stubEnv('NEXT_PUBLIC_HN_UI_MODE', 'full');
    setUiMode('parity');
    expect(resolveUiMode()).toBe('parity');
  });

  it('clearing the toggle returns to the env/default chain', () => {
    vi.stubEnv('NEXT_PUBLIC_HN_UI_MODE', 'full');
    setUiMode('parity');
    setUiMode(null);
    expect(resolveUiMode()).toBe('full');
  });
});
