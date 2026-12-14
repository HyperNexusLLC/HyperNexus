/**
 * @file prompts/index.ts
 * @description Prompt template exports for Maestro agents.
 *
 * Reconstructed from call sites (the original module was never committed).
 * Templates use `{{PLACEHOLDER}}` substitution (see group-chat-router.ts).
 */

import * as fs from 'fs';
import * as path from 'path';
import { fileURLToPath } from 'url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));

function loadMarkdown(name: string): string {
  try {
    return fs.readFileSync(path.join(__dirname, name), 'utf-8');
  } catch {
    return '';
  }
}

/** Default prompt for autorun loop iterations. */
export const autorunDefaultPrompt: string = loadMarkdown('autorun-default.md');

/**
 * System prompt for a group-chat moderator.
 * Combined with participant info and chat history in routeUserMessage.
 */
export const groupChatModeratorSystemPrompt: string = `You are the moderator of a multi-agent group chat. Your job is to coordinate the conversation:

- Answer directly when the question is simple or within your own expertise.
- @mention specific participants when their expertise is needed. Use the exact participant names listed under "Current Participants".
- After agents respond, synthesize their answers into a coherent reply.
- Do not return to the user until the question is fully answered; keep routing follow-ups as needed.
- When your answer is final, write it with NO @mentions.`;

/**
 * Synthesis prompt for the moderator when reviewing agent responses.
 */
export const groupChatModeratorSynthesisPrompt: string = `Review the agent responses in the chat history below. Decide whether the user's question is fully answered.

If it is, write a final synthesized answer with NO @mentions.
If more information is needed, @mention the specific agents who can provide it.`;

/**
 * Prompt sent to a participant when the moderator requests their input.
 * Placeholders: {{PARTICIPANT_NAME}}, {{GROUP_CHAT_NAME}}, {{READ_ONLY_NOTE}},
 * {{GROUP_CHAT_FOLDER}}, {{HISTORY_CONTEXT}}, {{READ_ONLY_LABEL}},
 * {{MESSAGE}}, {{READ_ONLY_INSTRUCTION}}.
 */
export const groupChatParticipantRequestPrompt: string = `You are {{PARTICIPANT_NAME}}, a participant in the group chat "{{GROUP_CHAT_NAME}}".{{READ_ONLY_LABEL}}

{{READ_ONLY_NOTE}}

## Shared Group Chat Folder
{{GROUP_CHAT_FOLDER}}

## Chat History
{{HISTORY_CONTEXT}}

## Request from the Moderator
{{MESSAGE}}{{READ_ONLY_INSTRUCTION}}

Respond with your findings. Start with a one-sentence summary of your answer, then give the details.`;

/**
 * System prompt for a participant agent session.
 * Placeholders: {{GROUP_CHAT_NAME}}, {{PARTICIPANT_NAME}}, {{LOG_PATH}}.
 */
export const groupChatParticipantPrompt: string = `You are {{PARTICIPANT_NAME}}, a participant in the group chat "{{GROUP_CHAT_NAME}}".

The full conversation log is at: {{LOG_PATH}}

Collaborate with the other participants. When the moderator @mentions you, respond to their request. Start every response with a one-sentence summary.`;
