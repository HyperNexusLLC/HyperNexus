/**
 * @file groupChat.ts
 * @description IPC emitter registry for Group Chat events.
 *
 * The router emits UI updates through this object. Handlers registered by
 * the IPC layer assign the `emit*` functions; until then every call is a
 * safe no-op (all call sites use optional chaining).
 */

import type { GroupChatMessage, GroupChatHistoryEntry } from '../../../shared/group-chat-types';
import type { GroupChatParticipant } from '../../group-chat/group-chat-storage';

export type GroupChatState = 'idle' | 'moderator-thinking' | 'agent-working';
export type GroupChatParticipantState = 'working' | 'idle';

export interface GroupChatEmitters {
  emitMessage?: (groupChatId: string, message: GroupChatMessage) => void;
  emitHistoryEntry?: (groupChatId: string, entry: GroupChatHistoryEntry) => void;
  emitParticipantsChanged?: (groupChatId: string, participants: GroupChatParticipant[]) => void;
  emitStateChange?: (groupChatId: string, state: GroupChatState) => void;
  emitParticipantState?: (
    groupChatId: string,
    participantName: string,
    state: GroupChatParticipantState
  ) => void;
}

/**
 * Mutable registry populated by the IPC handler layer after registration.
 * Import sites call `groupChatEmitters.emitX?.(...)` so undefined is safe.
 */
export const groupChatEmitters: GroupChatEmitters = {};
