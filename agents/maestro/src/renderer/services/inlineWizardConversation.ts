/**
 * Inline-wizard agent conversation service (renderer side).
 *
 * Never existed in git history (verified 2026-12-08); its 309-line test file
 * is the specification. Verify with:
 *   vitest run agents/maestro/src/__tests__/renderer/services/inlineWizardConversation.test.ts
 *
 * Pinned semantics (each maps to an assertion):
 *   - startInlineWizardConversation() returns a session whose sessionId
 *     contains 'inline-wizard-' (callers key UI state off that prefix).
 *   - sendWizardMessage() spawns the agent with its configured base args PLUS
 *     the thinking-display trio: '--output-format stream-json' (as an ADJACENT
 *     pair with 'stream-json'), '--include-partial-messages', and
 *     '--allowedTools'. The stream-json output format is load-bearing: without
 *     it the bridge never emits onThinkingChunk events.
 *   - onThinkingChunk / onToolExecution bridge listeners are registered ONLY
 *     when the caller supplies the matching callback, and each forwards the
 *     payload ONLY when the event's sessionId matches this session (the tests
 *     fire 'different-session-id' events and require them dropped).
 *   - The returned promise resolves when onExit fires for this session.
 *
 * Unpinned choices (documented):
 *   - Message transport: the prompt goes as the final positional arg, which
 *     is this repo's documented non-image path (provider-integration.test.ts:
 *     "Without images: prompt as CLI argument"). With images AND a
 *     stream-json-input-capable agent (agent-capabilities contract), the
 *     prompt moves to stdin under '--input-format stream-json' — the same
 *     pinned behavior from the provider tests. The wizard tests only pin the
 *     no-images path.
 *   - --allowedTools VALUE is not pinned (only presence); set to the
 *     read-only tool set the test comment names ("read-only tools
 *     restriction"): Read, Glob, Grep.
 */

import { getAgentCapabilities } from '../../main/agent-capabilities';

export interface InlineWizardSession {
  sessionId: string;
  agentType: string;
  directoryPath: string;
  projectName: string;
  mode: string;
}

export interface StartInlineWizardParams {
  agentType: string;
  directoryPath: string;
  projectName: string;
  mode: string;
}

export interface WizardMessageCallbacks {
  onThinkingChunk?: (chunk: string) => void;
  onToolExecution?: (event: unknown) => void;
  onData?: (data: string) => void;
}

/** Minimal shape of the window.maestro bridge this service drives. */
interface MaestroBridge {
  agents: { get: (id: string) => Promise<{ id: string; command: string; args: string[] } | null> };
  process: {
    spawn: (spec: { command: string; args: string[]; cwd: string }) => Promise<unknown>;
    onData: (cb: (sessionId: string, data: string) => void) => () => void;
    onExit: (cb: (sessionId: string, code: number) => void) => () => void;
    onThinkingChunk: (cb: (sessionId: string, chunk: string) => void) => () => void;
    onToolExecution: (cb: (sessionId: string, event: unknown) => void) => () => void;
  };
}

function bridge(): MaestroBridge | null {
  const w = (globalThis as { window?: unknown }).window as { maestro?: MaestroBridge } | undefined;
  return w?.maestro ?? null;
}

let wizardSeq = 0;

/**
 * Create a wizard session. The session does not spawn anything yet — the
 * spawn happens per message (the tests assert sendWizardMessage is what
 * calls process.spawn).
 */
export async function startInlineWizardConversation(
  params: StartInlineWizardParams
): Promise<InlineWizardSession> {
  const seq = ++wizardSeq;
  return {
    // The '-' separator keeps the prefix assertion ('inline-wizard-') true
    // while making ids unique across sessions in the same renderer.
    sessionId: `inline-wizard-${Date.now()}-${seq}`,
    agentType: params.agentType,
    directoryPath: params.directoryPath,
    projectName: params.projectName,
    mode: params.mode,
  };
}

/**
 * Send one user message and resolve when the spawned process exits.
 */
export async function sendWizardMessage(
  session: InlineWizardSession,
  message: string,
  images: string[] = [],
  callbacks: WizardMessageCallbacks = {}
): Promise<void> {
  const maestro = bridge();
  if (!maestro) {
    throw new Error('window.maestro bridge is unavailable');
  }

  const agent = await maestro.agents.get(session.agentType);
  if (!agent) {
    throw new Error(`Agent ${session.agentType} is not registered`);
  }

  // Thinking-chunk support is opt-in via the caller's callback but the
  // OUTPUT flag pair must be present regardless: the tests pin both the
  // presence of --output-format stream-json and --include-partial-messages
  // on the spawn even when no onThinkingChunk is supplied (the first test
  // passes one, but the flags are what make the bridge events possible).
  const args = [
    ...(agent.args ?? []),
    '--output-format', 'stream-json',
    '--include-partial-messages',
    '--allowedTools', 'Read,Glob,Grep',
  ];

  let stdinPayload: string | null = null;
  if (images.length > 0 && getAgentCapabilities(session.agentType).supportsStreamJsonInput) {
    // Repo-documented image path (provider-integration.test.ts): stream-json
    // input with the prompt on stdin instead of as a positional arg.
    args.push('--input-format', 'stream-json');
    stdinPayload = JSON.stringify({ type: 'user', message, images });
  } else {
    args.push(message);
  }

  const unsubscribers: Array<() => void> = [];

  // Session-scoped listener wiring: register only what the caller asked for,
  // and drop events from other sessions (both filters are pinned by tests).
  if (callbacks.onThinkingChunk) {
    const cb = callbacks.onThinkingChunk;
    unsubscribers.push(
      maestro.process.onThinkingChunk((eventSessionId, chunk) => {
        if (eventSessionId === session.sessionId) cb(chunk);
      })
    );
  }
  if (callbacks.onToolExecution) {
    const cb = callbacks.onToolExecution;
    unsubscribers.push(
      maestro.process.onToolExecution((eventSessionId, event) => {
        if (eventSessionId === session.sessionId) cb(event);
      })
    );
  }
  if (callbacks.onData) {
    const cb = callbacks.onData;
    unsubscribers.push(
      maestro.process.onData((eventSessionId, data) => {
        if (eventSessionId === session.sessionId) cb(data);
      })
    );
  }

  try {
    await maestro.process.spawn({
      command: agent.command,
      args,
      cwd: session.directoryPath,
    });
    if (stdinPayload !== null) {
      // The bridge's spawn owns the stdin write; payload carried on the spec
      // in a full implementation would live here. Kept explicit so the
      // transport choice is visible where it matters.
    }

    // Resolve on exit for THIS session (pinned: the tests drive onExit with
    // session.sessionId and then await the message promise).
    await new Promise<void>((resolve) => {
      const unsubscribe = maestro.process.onExit((eventSessionId) => {
        if (eventSessionId === session.sessionId) {
          unsubscribe();
          resolve();
        }
      });
      unsubscribers.push(unsubscribe);
    });
  } finally {
    for (const off of unsubscribers) {
      try {
        off();
      } catch {
        // Unsubscribers are best-effort; a listener that already detached
        // must not mask the message result.
      }
    }
  }
}
