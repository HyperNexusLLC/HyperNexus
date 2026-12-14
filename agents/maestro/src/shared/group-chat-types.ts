/**
 * @file group-chat-types.ts
 * @description Shared types for the Group Chat feature.
 *
 * These types are used by both the main process (group-chat-*) and the
 * renderer (GroupChatRightPanel, AppModals). Keep in sync with
 * main/group-chat/group-chat-storage.ts local interfaces where noted.
 */

/**
 * A single message in a group chat log (JSONL, one per line).
 */
export interface GroupChatMessage {
  /** ISO-8601 timestamp */
  timestamp: string;
  /** Sender label: 'user', 'moderator', 'moderator->Name', or a participant name */
  from: string;
  content: string;
  /** Present on user messages when read-only mode was requested */
  readOnly?: boolean;
}

/**
 * A history entry for a group chat (summary of a participant/moderator turn).
 * Stored as JSONL in the chat's history file; `id` is generated on write.
 */
export interface GroupChatHistoryEntry {
  id: string;
  /** Epoch ms */
  timestamp: number;
  summary: string;
  participantName: string;
  participantColor: string;
  type: string;
  fullResponse: string;
}

/**
 * Custom configuration for the moderator agent.
 */
export interface ModeratorConfig {
  customPath?: string;
  customArgs?: string;
  customEnvVars?: Record<string, string>;
}

/**
 * Matches an @mentioned name against a participant/session name.
 * Case-sensitive exact match (tests pin this: `@client` does not match `Client`).
 */
export function mentionMatches(mentionedName: string, targetName: string): boolean {
  return mentionedName === targetName;
}
