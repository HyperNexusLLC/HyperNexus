/**
 * Modal priority constants — higher values stack on top.
 *
 * Used by the LayerStack to order overlapping modals. A modal with a
 * higher priority renders above one with a lower priority. Sub-modals
 * can offset from a base (e.g. `DOCUMENT_GRAPH + 1`).
 */
export const MODAL_PRIORITIES = {
  /** Celebration overlay — always on top */
  STANDING_OVATION: 200,
  /** Destructive confirmation dialogs */
  CONFIRM: 100,
  /** File preview overlay */
  FILE_PREVIEW: 100,
  /** Document graph main modal (sub-modals use +1) */
  DOCUMENT_GRAPH: 90,
  /** Gist publish dialog */
  GIST_PUBLISH: 80,
  /** Auto-run expanded view */
  AUTORUN_EXPANDED: 75,
  /** Auto-run setup */
  AUTORUN_SETUP: 74,
  /** Auto-run lightbox */
  AUTORUN_LIGHTBOX: 73,
  /** Batch runner */
  BATCH_RUNNER: 72,
  /** Edit group chat */
  EDIT_GROUP_CHAT: 71,
  /** Delete group chat */
  DELETE_GROUP_CHAT: 70,
  /** Create group */
  CREATE_GROUP: 69,
  /** Agent sessions browser */
  AGENT_SESSIONS: 60,
  /** Execution queue browser */
  EXECUTION_QUEUE_BROWSER: 55,
  /** Rename instance */
  RENAME_INSTANCE: 52,
  /** File tree filter popover */
  FILE_TREE_FILTER: 50,
  /** About modal */
  ABOUT: 40,
} as const;

export type ModalPriorityKey = keyof typeof MODAL_PRIORITIES;
