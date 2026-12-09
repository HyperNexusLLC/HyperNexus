/**
 * Shape-safe array normalization for backend/tRPC payloads.
 *
 * WHY: kernel endpoints evolved across eras, so the SAME logical collection
 * can arrive as a bare array, a `{ data: [...] }` envelope, a named envelope
 * (`{ tools: [...] }`, `{ servers: [...] }`, `{ keys: [...] }`,
 * `{ results: [...] }`), or a double-wrapped `{ data: { data: [...] } }` -
 * and `undefined` while loading. Code that wrote `x ?? []` only guarded
 * null/undefined: a truthy ENVELOPE sailed past `??` and then threw
 * "x.map is not a function" / "(x ?? []) is not iterable" inside render,
 * blanking the whole dashboard through the error boundary. Two live
 * incidents (2026-02-08): brain/view's memory-search merge and the AI-tools
 * tab of the MCP tool-surface group.
 *
 * RULE: never iterate, .map/.filter/.length a query payload directly. Pass it
 * through toArray() (or a typed variant like toMemoryRecordList) at the
 * destructure site.
 */

/** Keys that commonly wrap the real array inside an envelope. */
const ENVELOPE_KEYS = ["data", "items", "results", "tools", "servers", "keys", "records", "list", "events"];

function unwrap(input: unknown): unknown[] {
  if (Array.isArray(input)) return input;
  if (input && typeof input === "object") {
    // Unwrap one level at a time (handles double-wrapped envelopes too).
    for (const key of ENVELOPE_KEYS) {
      const wrapped = (input as Record<string, unknown>)[key];
      if (Array.isArray(wrapped)) return wrapped;
      if (wrapped && typeof wrapped === "object") {
        for (const innerKey of ENVELOPE_KEYS) {
          const inner = (wrapped as Record<string, unknown>)[innerKey];
          if (Array.isArray(inner)) return inner;
        }
      }
    }
  }
  return [];
}

/**
 * Normalize a payload to a bare array of rows passing `guard`.
 *
 * TYPED VARIANT - use this at state boundaries. Incident 2026-02-08
 * (`7b9e9b2309`): `setTools(toArray(...))` handed `unknown[]` to a
 * `ToolInfo[]` state setter and broke the whole workspace's `npm run build`.
 * A bare `as ToolInfo[]` compiles but pushes malformed rows into render and
 * crashes on `tool.name`. Narrowing with a guard both types the call site AND
 * drops malformed rows before they can crash render.
 */
export function toArray<T>(input: unknown, guard: (value: unknown) => value is T): T[];
/** Normalize a payload to a bare array (untyped rows - narrow before use). */
export function toArray(input: unknown): unknown[];
export function toArray<T>(
  input: unknown,
  guard?: (value: unknown) => value is T,
): T[] | unknown[] {
  const raw = unwrap(input);
  return guard ? raw.filter(guard) : raw;
}
