/**
 * renderer/utils/ids — ID generation utilities.
 * Reconstructed from test mock: `generateId()` returns a unique string.
 */
let counter = 0;

export function generateId(): string {
  counter += 1;
  return `${Date.now().toString(36)}-${counter.toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
}
