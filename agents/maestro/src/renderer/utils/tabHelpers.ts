/**
 * renderer/utils/tabHelpers — AI multi-tab management utilities.
 * Reconstructed from the test suite.
 */
import { generateId } from './ids';

// ---------------------------------------------------------------------------
// Minimal types (full types land in renderer/types.ts when pinned by more specs)
// ---------------------------------------------------------------------------

interface UsageStatsLike {
  inputTokens?: number;
  outputTokens?: number;
  cacheReadInputTokens?: number;
  cacheCreationInputTokens?: number;
  cacheReadTokens?: number;
  cacheCreationTokens?: number;
  totalCostUsd?: number;
  costUsd?: number;
  contextWindow?: number;
}

interface AITabLike {
  id: string;
  agentSessionId: string | null;
  name: string | null;
  starred: boolean;
  logs: unknown[];
  inputValue: string;
  stagedImages: string[];
  createdAt: number;
  state: string;
  saveToHistory?: boolean;
  usageStats?: UsageStatsLike;
  hasUnread?: boolean;
  wizardState?: {
    isActive: boolean;
    mode: string | null;
    confidence: number;
    conversationHistory: unknown[];
    previousUIState: {
      readOnlyMode: boolean;
      saveToHistory: boolean;
      showThinking: boolean;
    };
  };
}

interface ClosedTabLike {
  tab: AITabLike;
  index: number;
  closedAt: number;
}

interface SessionLike {
  id: string;
  name: string;
  toolType: string;
  state: string;
  cwd: string;
  fullPath: string;
  projectRoot: string;
  aiLogs: unknown[];
  shellLogs: unknown[];
  workLog: unknown[];
  contextUsage: number;
  inputMode: string;
  aiPid: number;
  terminalPid: number;
  port: number;
  isLive: boolean;
  changedFiles: unknown[];
  isGitRepo: boolean;
  fileTree: unknown[];
  fileExplorerExpanded: unknown[];
  fileExplorerScrollPos: number;
  executionQueue: unknown[];
  activeTimeMs: number;
  aiTabs: AITabLike[];
  activeTabId: string;
  closedTabHistory: ClosedTabLike[];
  groupId?: string;
  shellCwd?: string;
  fileTreeAutoRefreshInterval?: number;
}

// ---------------------------------------------------------------------------
// getActiveTab
// ---------------------------------------------------------------------------

export function getActiveTab(session: SessionLike): AITabLike | undefined {
  const tabs = session.aiTabs;
  if (!tabs || tabs.length === 0) return undefined;
  return tabs.find((t) => t.id === session.activeTabId) ?? tabs[0];
}

// ---------------------------------------------------------------------------
// createTab
// ---------------------------------------------------------------------------

interface CreateTabOptions {
  agentSessionId?: string;
  name?: string;
  starred?: boolean;
  logs?: unknown[];
  usageStats?: UsageStatsLike;
  saveToHistory?: boolean;
}

export function createTab(
  session: SessionLike,
  options: CreateTabOptions = {}
): { tab: AITabLike; session: SessionLike } {
  const tab: AITabLike = {
    id: generateId(),
    agentSessionId: options.agentSessionId ?? null,
    name: options.name ?? null,
    starred: options.starred ?? false,
    logs: options.logs ? [...options.logs] : [],
    inputValue: '',
    stagedImages: [],
    createdAt: Date.now(),
    state: 'idle',
    saveToHistory: options.saveToHistory ?? true,
    ...(options.usageStats ? { usageStats: options.usageStats } : {}),
  };

  const newSession = { ...session, aiTabs: [...session.aiTabs, tab], activeTabId: tab.id };
  return { tab, session: newSession };
}

// ---------------------------------------------------------------------------
// closeTab
// ---------------------------------------------------------------------------

interface CloseTabOptions {
  skipHistory?: boolean;
}

export function closeTab(
  session: SessionLike,
  tabId: string,
  _legacySkipHistory?: boolean,
  options: CloseTabOptions = {}
): { session: SessionLike; closedTab: ClosedTabLike } | null {
  const tabs = session.aiTabs;
  if (!tabs || tabs.length === 0) return null;

  const index = tabs.findIndex((t) => t.id === tabId);
  if (index === -1) return null;

  const tab = tabs[index];
  const skipHistory = options.skipHistory ?? false;

  // Remove the tab
  const newTabs = [...tabs.slice(0, index), ...tabs.slice(index + 1)];

  // Determine new active tab
  let newActiveTabId = session.activeTabId;
  if (session.activeTabId === tabId) {
    if (newTabs.length > 0) {
      // Select next tab, or previous if closing the last one
      newActiveTabId = newTabs[Math.min(index, newTabs.length - 1)].id;
    } else {
      // Create a fresh tab when closing the only tab
      const freshTab = createTab({ ...session, aiTabs: [] });
      newTabs.push(freshTab.tab);
      newActiveTabId = freshTab.tab.id;
    }
  }

  // Build closed tab history
  const closedTab: ClosedTabLike = { tab, index, closedAt: Date.now() };
  let newHistory = session.closedTabHistory ?? [];
  if (!skipHistory) {
    newHistory = [closedTab, ...newHistory].slice(0, 25);
  }

  const newSession: SessionLike = {
    ...session,
    aiTabs: newTabs,
    activeTabId: newActiveTabId,
    closedTabHistory: newHistory,
  };

  return { session: newSession, closedTab };
}

// ---------------------------------------------------------------------------
// reopenClosedTab
// ---------------------------------------------------------------------------

export function reopenClosedTab(
  session: SessionLike
): { session: SessionLike; tab: AITabLike; wasDuplicate: boolean } | null {
  const history = session.closedTabHistory;
  if (!history || history.length === 0) return null;

  const closed = history[0];
  const restoredTab = closed.tab;

  // Check for duplicate by agentSessionId (non-null)
  if (restoredTab.agentSessionId) {
    const existing = session.aiTabs.find(
      (t) => t.agentSessionId === restoredTab.agentSessionId
    );
    if (existing) {
      // Switch to existing tab instead of duplicating
      const newSession: SessionLike = {
        ...session,
        activeTabId: existing.id,
        closedTabHistory: history.slice(1),
      };
      return { session: newSession, tab: existing, wasDuplicate: true };
    }
  }

  // Restore with new ID
  const newTab: AITabLike = { ...restoredTab, id: generateId() };

  // Insert at original index or append at end
  const insertIndex = Math.min(closed.index, session.aiTabs.length);
  const newTabs = [
    ...session.aiTabs.slice(0, insertIndex),
    newTab,
    ...session.aiTabs.slice(insertIndex),
  ];

  const newSession: SessionLike = {
    ...session,
    aiTabs: newTabs,
    activeTabId: newTab.id,
    closedTabHistory: history.slice(1),
  };

  return { session: newSession, tab: newTab, wasDuplicate: false };
}

// ---------------------------------------------------------------------------
// setActiveTab
// ---------------------------------------------------------------------------

export function setActiveTab(
  session: SessionLike,
  tabId: string
): { session: SessionLike; tab: AITabLike } | null {
  const tabs = session.aiTabs;
  if (!tabs || tabs.length === 0) return null;

  const tab = tabs.find((t) => t.id === tabId);
  if (!tab) return null;

  if (session.activeTabId === tabId) {
    return { session, tab };
  }

  return { session: { ...session, activeTabId: tabId }, tab };
}

// ---------------------------------------------------------------------------
// getWriteModeTab / getBusyTabs
// ---------------------------------------------------------------------------

export function getWriteModeTab(session: SessionLike): AITabLike | undefined {
  const tabs = session.aiTabs;
  if (!tabs) return undefined;
  return tabs.find((t) => t.state === 'busy');
}

export function getBusyTabs(session: SessionLike): AITabLike[] {
  const tabs = session.aiTabs;
  if (!tabs) return [];
  return tabs.filter((t) => t.state === 'busy');
}

// ---------------------------------------------------------------------------
// getNavigableTabs
// ---------------------------------------------------------------------------

function isTabNavigable(tab: AITabLike): boolean {
  return (
    tab.hasUnread === true ||
    (tab.inputValue != null && tab.inputValue.trim() !== '') ||
    (tab.stagedImages != null && tab.stagedImages.length > 0)
  );
}

export function getNavigableTabs(
  session: SessionLike,
  showUnreadOnly: boolean = false
): AITabLike[] {
  const tabs = session.aiTabs;
  if (!tabs) return [];
  if (!showUnreadOnly) return tabs;
  return tabs.filter(isTabNavigable);
}

// ---------------------------------------------------------------------------
// Navigation
// ---------------------------------------------------------------------------

function navigateRelative(
  session: SessionLike,
  direction: 1 | -1,
  showUnreadOnly: boolean
): { session: SessionLike; tab: AITabLike } | null {
  const allTabs = session.aiTabs;
  if (!allTabs || allTabs.length < 2) return null;

  const navigable = getNavigableTabs(session, showUnreadOnly);
  if (navigable.length === 0) return null;

  const currentIndex = navigable.findIndex((t) => t.id === session.activeTabId);

  let nextIndex: number;
  if (currentIndex === -1) {
    // Current tab not in navigable list — go to first (or last for prev)
    nextIndex = direction === 1 ? 0 : navigable.length - 1;
  } else if (navigable.length === 1) {
    // Only one navigable tab and we're on it — nowhere to go
    return null;
  } else {
    nextIndex = (currentIndex + direction + navigable.length) % navigable.length;
  }

  const tab = navigable[nextIndex];
  return { session: { ...session, activeTabId: tab.id }, tab };
}

export function navigateToNextTab(
  session: SessionLike,
  showUnreadOnly: boolean = false
): { session: SessionLike; tab: AITabLike } | null {
  return navigateRelative(session, 1, showUnreadOnly);
}

export function navigateToPrevTab(
  session: SessionLike,
  showUnreadOnly: boolean = false
): { session: SessionLike; tab: AITabLike } | null {
  return navigateRelative(session, -1, showUnreadOnly);
}

export function navigateToTabByIndex(
  session: SessionLike,
  index: number,
  showUnreadOnly: boolean = false
): { session: SessionLike; tab: AITabLike } | null {
  const tabs = session.aiTabs;
  if (!tabs || tabs.length === 0) return null;
  if (index < 0) return null;

  const navigable = getNavigableTabs(session, showUnreadOnly);
  if (index >= navigable.length) return null;

  const tab = navigable[index];
  if (session.activeTabId === tab.id) {
    return { session, tab };
  }
  return { session: { ...session, activeTabId: tab.id }, tab };
}

export function navigateToLastTab(
  session: SessionLike,
  showUnreadOnly: boolean = false
): { session: SessionLike; tab: AITabLike } | null {
  const tabs = session.aiTabs;
  if (!tabs || tabs.length === 0) return null;

  const navigable = getNavigableTabs(session, showUnreadOnly);
  if (navigable.length === 0) return null;

  const tab = navigable[navigable.length - 1];
  return { session: { ...session, activeTabId: tab.id }, tab };
}

// ---------------------------------------------------------------------------
// createMergedSession
// ---------------------------------------------------------------------------

interface CreateMergedSessionOptions {
  name: string;
  projectRoot: string;
  toolType: string;
  mergedLogs: unknown[];
  usageStats?: UsageStatsLike;
  groupId?: string;
  saveToHistory?: boolean;
}

export function createMergedSession(
  options: CreateMergedSessionOptions
): { session: SessionLike; tabId: string } {
  const tabId = generateId();
  const isTerminal = options.toolType === 'terminal';

  const tab: AITabLike = {
    id: tabId,
    agentSessionId: null,
    name: null,
    starred: false,
    logs: [...options.mergedLogs],
    inputValue: '',
    stagedImages: [],
    createdAt: Date.now(),
    state: 'idle',
    saveToHistory: options.saveToHistory ?? true,
    ...(options.usageStats ? { usageStats: options.usageStats } : {}),
  };

  const session: SessionLike = {
    id: generateId(),
    name: options.name,
    toolType: options.toolType,
    state: 'idle',
    cwd: options.projectRoot,
    fullPath: options.projectRoot,
    projectRoot: options.projectRoot,
    aiLogs: [],
    shellLogs: [
      {
        id: generateId(),
        timestamp: Date.now(),
        source: 'system',
        text: 'Merged Context Session Ready.',
      },
    ],
    workLog: [],
    contextUsage: 0,
    inputMode: isTerminal ? 'terminal' : 'ai',
    aiPid: 0,
    terminalPid: 0,
    port: 0,
    isLive: false,
    changedFiles: [],
    isGitRepo: false,
    fileTree: [],
    fileExplorerExpanded: [],
    fileExplorerScrollPos: 0,
    executionQueue: [],
    activeTimeMs: 0,
    aiTabs: [tab],
    activeTabId: tabId,
    closedTabHistory: [],
    shellCwd: options.projectRoot,
    fileTreeAutoRefreshInterval: 180,
    ...(options.groupId ? { groupId: options.groupId } : {}),
  };

  return { session, tabId };
}

// ---------------------------------------------------------------------------
// hasActiveWizard
// ---------------------------------------------------------------------------

export function hasActiveWizard(tab: AITabLike): boolean {
  return tab.wizardState?.isActive === true;
}
