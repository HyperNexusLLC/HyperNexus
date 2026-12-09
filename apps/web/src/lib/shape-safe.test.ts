import { describe, expect, it } from 'vitest';
import { toArray } from './shape-safe';
import { toMemoryRecordList } from '../app/dashboard/memory/memory-dashboard-frontend-utils';

/**
 * Regression lock for the 2026-02-08 "x ?? [] is not iterable" / "es.map is
 * not a function" crash class: kernel payloads are shape-tolerant across
 * eras, so every envelope variant must normalize to a bare array instead of
 * crashing render (which blanked the whole dashboard through the error
 * boundary). If a new envelope shape appears in a kernel response, add its
 * key here first.
 */

type ToolRow = { name: string };
const isToolRow = (value: unknown): value is ToolRow =>
  Boolean(value) && typeof (value as ToolRow).name === 'string';

describe('toArray', () => {
  it('passes a bare array through unchanged', () => {
    const rows = [{ name: 'a' }, { name: 'b' }];
    expect(toArray(rows)).toBe(rows);
  });

  it('returns [] for undefined / null / non-iterable truthy values', () => {
    expect(toArray(undefined)).toEqual([]);
    expect(toArray(null)).toEqual([]);
    expect(toArray(42)).toEqual([]);
    expect(toArray('a string is iterable but not a row collection')).toEqual([]);
    expect(toArray({ noArrayHere: true })).toEqual([]);
  });

  it('unwraps the { data: [...] } envelope', () => {
    expect(toArray({ data: [1, 2] })).toEqual([1, 2]);
  });

  it('unwraps every named envelope key the kernel eras use', () => {
    expect(toArray({ tools: ['t'] })).toEqual(['t']);
    expect(toArray({ servers: ['s'] })).toEqual(['s']);
    expect(toArray({ keys: ['k'] })).toEqual(['k']);
    expect(toArray({ events: ['e'] })).toEqual(['e']);
    expect(toArray({ items: ['i'] })).toEqual(['i']);
    expect(toArray({ results: ['r'] })).toEqual(['r']);
    expect(toArray({ records: ['rec'] })).toEqual(['rec']);
    expect(toArray({ list: ['l'] })).toEqual(['l']);
  });

  it('unwraps double-wrapped envelopes', () => {
    expect(toArray({ data: { data: [7] } })).toEqual([7]);
    expect(toArray({ data: { tools: ['t'] } })).toEqual(['t']);
    expect(toArray({ data: { inner: { events: ['deep'] } } })).toEqual([]); // unknown inner key: no crash, empty
  });

  it('does not crash on an envelope whose array slot holds a non-array', () => {
    expect(toArray({ data: 'oops' })).toEqual([]);
    expect(toArray({ data: 12, tools: { nope: true } })).toEqual([]);
  });

  describe('guard overload (narrow before state - the 7b9e9b2309 lesson)', () => {
    it('keeps only rows passing the guard and types the result', () => {
      const rows = toArray<ToolRow>({ data: [{ name: 'ok' }, { bad: true }, null] }, isToolRow);
      expect(rows).toEqual([{ name: 'ok' }]);
      // The typed return means setTools(rows) type-checks without a cast.
      const typedCheck: ToolRow[] = rows;
      expect(typedCheck).toHaveLength(1);
    });

    it('returns [] (not a crash) when the payload is malformed', () => {
      expect(toArray<ToolRow>('garbage', isToolRow)).toEqual([]);
      expect(toArray<ToolRow>(undefined, isToolRow)).toEqual([]);
    });
  });
});

describe('toMemoryRecordList', () => {
  const record = (id: string) => ({ id, text: 't', timestamp: 0, kind: 'observation' });

  it('passes a bare record array through', () => {
    const rows = [record('a')];
    expect(toMemoryRecordList(rows)).toBe(rows);
  });

  it('unwraps { data: [...] } and double-wrapped record envelopes', () => {
    expect(toMemoryRecordList({ data: [record('a')] })).toHaveLength(1);
    expect(toMemoryRecordList({ data: { data: [record('a')] } })).toHaveLength(1);
  });

  it('returns [] for undefined and non-array truthy payloads (the crash case)', () => {
    expect(toMemoryRecordList(undefined)).toEqual([]);
    // This exact shape crashed brain/view's useMemo:
    // "(s ?? []) is not iterable".
    expect(toMemoryRecordList({ envelope: 'without array' })).toEqual([]);
  });
});
