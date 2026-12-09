/**
 * Path helpers shared between main-process managers and the ssh utils.
 *
 * Never existed in git history (verified 2026-12-08) despite being imported
 * by agent-detector, ssh-remote-manager and utils/ssh-command-builder.
 * Call-site contract: expandTilde(path) returns a path string usable in
 * exec/spawn calls (ssh-command-builder pushes it into sshArgs); the ssh
 * call sites (ssh-remote-manager:1762/1766) push it into sshArgs — the ssh
 * client on Windows does NOT expand `~` itself, so expansion must happen here.
 * detectNodeVersionManagerBinPaths() returns candidate bin directories that
 * callers prepend to PATH so agent binaries installed via version managers
 * resolve.
 */

import { homedir } from 'os';
import { join } from 'path';

/**
 * Expand a leading `~/` (or bare `~`) to the real home directory. Everything
 * else passes through untouched — no normalization, so callers keep control
 * of separators for remote vs local contexts.
 */
export function expandTilde(p: string): string {
  if (p === '~') return homedir();
  if (p.startsWith('~/') || p.startsWith('~\\')) {
    return join(homedir(), p.slice(2));
  }
  return p;
}

/**
 * Candidate bin directories for the Node version managers this project
 * supports (nvm, nvm-windows, fnm, volta). Presence is NOT checked here —
 * callers filter against the filesystem — because a path that appears later
 * (after an install) must still be found on the next resolution pass.
 */
export function detectNodeVersionManagerBinPaths(): string[] {
  const home = homedir();
  return [
    // nvm (POSIX): current alias is a symlink dir under nvm/versions/node.
    join(home, '.nvm', 'current', 'bin'),
    // nvm-windows: its active version dir lives under %NVM_SYMLINK%, but the
    // home fallback covers default installs where the symlink is elsewhere.
    join(home, 'AppData', 'Roaming', 'nvm', 'current'),
    // fnm: multishell path varies per shell session; the default dir is the
    // stable fallback.
    join(home, '.local', 'share', 'fnm', 'default', 'bin'),
    // volta: shims live in a fixed home-relative location.
    join(home, 'AppData', 'Local', 'Volta', 'bin'),
  ];
}
