/**
 * Leveled logger for the maestro main process.
 *
 * Like agent-capabilities.ts, this module was imported by agent-detector,
 * process-manager and friends since the sub-project's first commit but never
 * existed in git history (verified 2026-12-08) — one of the two imports that
 * left agents/maestro unbuildable. Call-site analysis shows exactly four
 * levels in use (debug 140x, info 129x, warn 49x, error 49x), each called
 * with a message string plus optional interpolation/metadata args.
 *
 * Console-backed (Electron's main process stdout lands in the terminal /
 * devtools) — deliberately no file persistence here: the debug-package
 * pipeline owns artifact capture, and a second write path would fragment it.
 */

type LogArgs = unknown[];

function emit(level: 'debug' | 'info' | 'warn' | 'error', message: string, args: LogArgs): void {
  // Prefix keeps main-process output greppable against renderer console lines
  // when both stream to the same terminal during development.
  const line = `[maestro:${level}] ${message}`;
  if (args.length > 0) {
    console[level](line, ...args);
  } else {
    console[level](line);
  }
}

export const logger = {
  debug(message: string, ...args: LogArgs): void {
    emit('debug', message, args);
  },
  info(message: string, ...args: LogArgs): void {
    emit('info', message, args);
  },
  warn(message: string, ...args: LogArgs): void {
    emit('warn', message, args);
  },
  error(message: string, ...args: LogArgs): void {
    emit('error', message, args);
  },
};

export default logger;
