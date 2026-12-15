/**
 * shared/stringUtils — string helpers used across the renderer layer.
 * Reconstructed from import sites (stripAnsiCodes is the sole consumer import).
 */

/**
 * Remove ANSI escape sequences (colour codes, cursor movement, etc.)
 * from a string so it can be displayed as plain text.
 */
export function stripAnsiCodes(input: string): string {
  // eslint-disable-next-line no-control-regex
  return input.replace(/\x1b\[[0-9;]*[A-Za-z]/g, '');
}
