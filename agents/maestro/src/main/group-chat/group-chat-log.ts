/**
 * @file group-chat-log.ts
 * @description JSONL append/read log for Group Chat conversations.
 *
 * The log file is created empty by `createGroupChat` and each message is
 * appended as one JSON object per line (`GroupChatMessage`).
 */

import * as fs from 'fs/promises';
import type { GroupChatMessage } from '../../shared/group-chat-types';

/**
 * Appends a message to the group chat log.
 *
 * @param logPath - Absolute path to the chat's log file
 * @param from - Sender label ('user', 'moderator', 'moderator->Name', or participant name)
 * @param content - Message text
 * @param readOnly - Optional read-only flag (recorded on user messages)
 */
export async function appendToLog(
  logPath: string,
  from: string,
  content: string,
  readOnly?: boolean
): Promise<void> {
  const entry: GroupChatMessage = {
    timestamp: new Date().toISOString(),
    from,
    content,
  };
  if (readOnly !== undefined) {
    entry.readOnly = readOnly;
  }
  const line = JSON.stringify(entry) + '\n';
  await fs.appendFile(logPath, line, 'utf-8');
}

/**
 * Reads all messages from the group chat log.
 * Returns an empty array when the file is missing or empty.
 * Malformed lines are skipped.
 */
export async function readLog(logPath: string): Promise<GroupChatMessage[]> {
  let raw: string;
  try {
    raw = await fs.readFile(logPath, 'utf-8');
  } catch {
    return [];
  }
  if (!raw.trim()) {
    return [];
  }
  const messages: GroupChatMessage[] = [];
  for (const line of raw.split('\n')) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    try {
      messages.push(JSON.parse(trimmed) as GroupChatMessage);
    } catch {
      // Skip malformed lines
    }
  }
  return messages;
}
