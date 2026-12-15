/**
 * useInputProcessing — orchestrates input submission for AI and terminal modes.
 *
 * Reconstructed from the 746-line test spec at
 * `src/__tests__/renderer/hooks/useInputProcessing.test.ts`.
 * The test is the contract; this implementation satisfies it.
 */
import { useCallback, useRef } from 'react';

// ---------------------------------------------------------------------------
// Minimal structural types (full shapes live in ../types when available).
// ---------------------------------------------------------------------------

interface QueuedItemLike {
  type: string;
  command?: string;
  text?: string;
}

interface SessionLike {
  id: string;
  state: string;
  inputMode: string;
  aiTabs: Array<{ id: string; state: string; inputValue: string; stagedImages: string[] }>;
  activeTabId: string;
  executionQueue: QueuedItemLike[];
  aiCommandHistory?: string[];
  aiLogs: unknown[];
  shellLogs: unknown[];
}

interface CustomAICommandLike {
  id: string;
  command: string;
  description: string;
  prompt: string;
  isBuiltIn?: boolean;
}

interface BatchRunStateLike {
  isRunning: boolean;
}

export interface UseInputProcessingDeps {
  activeSession: SessionLike | null;
  activeSessionId: string;
  setSessions: (updater: (sessions: SessionLike[]) => SessionLike[]) => void;
  inputValue: string;
  setInputValue: (v: string) => void;
  stagedImages: string[];
  setStagedImages: (v: string[]) => void;
  inputRef: { current: HTMLTextAreaElement | null };
  customAICommands: CustomAICommandLike[];
  setSlashCommandOpen: (v: boolean) => void;
  syncAiInputToSession: (v: string) => void;
  syncTerminalInputToSession: (v: string) => void;
  isAiMode: boolean;
  sessionsRef: { current: SessionLike[] };
  getBatchState: () => BatchRunStateLike;
  activeBatchRunState: BatchRunStateLike;
  processQueuedItemRef: { current: (() => void) | null };
  flushBatchedUpdates: () => void;
  onHistoryCommand: () => Promise<void> | void;
  onWizardCommand?: (args: string) => void;
}

export interface UseInputProcessingReturn {
  processInput: (overrideInputValue?: string) => Promise<void>;
  processInputRef: { current: ((overrideInputValue?: string) => Promise<void>) | null };
}

// ---------------------------------------------------------------------------
// Hook
// ---------------------------------------------------------------------------

export function useInputProcessing(deps: UseInputProcessingDeps): UseInputProcessingReturn {
  const {
    activeSession,
    activeSessionId,
    setSessions,
    inputValue,
    setInputValue,
    stagedImages,
    setStagedImages,
    customAICommands,
    setSlashCommandOpen,
    syncAiInputToSession,
    syncTerminalInputToSession,
    isAiMode,
    getBatchState,
    processQueuedItemRef,
    flushBatchedUpdates,
    onHistoryCommand,
    onWizardCommand,
  } = deps;

  const processInputRef = useRef<((overrideInputValue?: string) => Promise<void>) | null>(null);

  const processInput = useCallback(
    async (overrideInputValue?: string): Promise<void> => {
      flushBatchedUpdates();

      const effectiveInput = overrideInputValue ?? inputValue;
      const trimmed = effectiveInput.trim();
      const hasText = trimmed.length > 0;
      const hasImages = stagedImages.length > 0;

      // Empty / whitespace-only input with no images → no-op
      if (!hasText && !hasImages) return;

      // Null session → graceful no-op
      if (!activeSession) return;

      const sessionId = activeSessionId || activeSession.id;

      // ---- Command interception (AI mode only) -------------------------------
      if (isAiMode && hasText) {
        // Built-in /history
        if (trimmed === '/history') {
          await onHistoryCommand();
          setInputValue('');
          setSlashCommandOpen(false);
          return;
        }

        // Built-in /wizard (exact match or /wizard <args>)
        const wizardMatch = trimmed.match(/^\/wizard(?:\s+([\s\S]*))?$/);
        if (wizardMatch && onWizardCommand) {
          const args = (wizardMatch[1] ?? '').trim();
          onWizardCommand(args);
          setInputValue('');
          setSlashCommandOpen(false);
          syncAiInputToSession('');
          return;
        }

        // Custom AI commands (exact match on .command)
        const matched = customAICommands.find((c) => c.command === trimmed);
        if (matched) {
          setInputValue('');
          setSlashCommandOpen(false);
          syncAiInputToSession('');

          const batchState = getBatchState();
          const shouldQueue = batchState.isRunning || activeSession.state === 'busy';

          setSessions((prev) =>
            prev.map((s) => {
              if (s.id !== sessionId) return s;
              const next: SessionLike = { ...s };
              // Track command history
              next.aiCommandHistory = [...(s.aiCommandHistory ?? []), trimmed];
              if (shouldQueue) {
                next.executionQueue = [
                  ...s.executionQueue,
                  { type: 'command', command: matched.command },
                ];
              }
              return next;
            })
          );

          if (!shouldQueue) {
            // Fire-and-forget: tests advance fake timers to trigger this.
            setTimeout(() => {
              processQueuedItemRef.current?.();
            }, 0);
          }
          return;
        }
      }

      // ---- Regular message / terminal processing ---------------------------
      const batchState = getBatchState();
      const shouldQueue = isAiMode
        ? batchState.isRunning || activeSession.state === 'busy'
        : activeSession.state === 'busy';

      if (shouldQueue) {
        setSessions((prev) =>
          prev.map((s) => {
            if (s.id !== sessionId) return s;
            return {
              ...s,
              executionQueue: [
                ...s.executionQueue,
                isAiMode
                  ? { type: 'message', text: effectiveInput }
                  : { type: 'terminal', text: effectiveInput },
              ],
            };
          })
        );
      } else {
        // Immediate processing: add to the appropriate log then trigger send.
        setSessions((prev) =>
          prev.map((s) => {
            if (s.id !== sessionId) return s;
            const next: SessionLike = { ...s };
            if (isAiMode) {
              next.aiLogs = [
                ...s.aiLogs,
                {
                  id: `log-${Date.now()}`,
                  timestamp: Date.now(),
                  source: 'user',
                  text: effectiveInput,
                },
              ];
            } else {
              next.shellLogs = [
                ...s.shellLogs,
                {
                  id: `log-${Date.now()}`,
                  timestamp: Date.now(),
                  source: 'user',
                  text: effectiveInput,
                },
              ];
            }
            return next;
          })
        );

        setTimeout(() => {
          processQueuedItemRef.current?.();
        }, 0);
      }

      // Clear input state after processing
      setInputValue('');
      setSlashCommandOpen(false);
      if (isAiMode) {
        syncAiInputToSession('');
      } else {
        syncTerminalInputToSession('');
      }
      if (hasImages) {
        setStagedImages([]);
      }
    },
    [
      activeSession,
      activeSessionId,
      setSessions,
      inputValue,
      setInputValue,
      stagedImages,
      setStagedImages,
      customAICommands,
      setSlashCommandOpen,
      syncAiInputToSession,
      syncTerminalInputToSession,
      isAiMode,
      getBatchState,
      processQueuedItemRef,
      flushBatchedUpdates,
      onHistoryCommand,
      onWizardCommand,
    ]
  );

  // Keep a stable ref to the latest processInput
  processInputRef.current = processInput;

  return { processInput, processInputRef };
}
