/**
 * renderer/utils/sessionHelpers — session creation utilities for cross-agent
 * context transfer. Reconstructed from the test suite.
 */
import { generateId } from './ids';

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

export interface SessionSshInfo {
  sshRemoteId?: string;
  sessionSshRemoteConfig?: {
    enabled: boolean;
    remoteId: string | null;
  };
}

interface AgentConfigLike {
  id: string;
  name: string;
  command: string;
  args?: string[];
  available: boolean;
  path?: string;
  capabilities?: Record<string, boolean>;
}

interface SpawnConfigInput {
  sessionId: string;
  toolType: string;
  cwd: string;
  prompt?: string;
  agentSessionId?: string;
  readOnlyMode?: boolean;
  modelId?: string;
  yoloMode?: boolean;
  sessionCustomPath?: string;
  sessionCustomArgs?: string;
  sessionCustomEnvVars?: Record<string, string>;
  sessionCustomModel?: string;
  sessionCustomContextWindow?: number;
}

export interface SpawnConfig {
  command: string;
  sessionId: string;
  toolType: string;
  cwd: string;
  prompt?: string;
  args: string[];
  agentSessionId?: string;
  readOnlyMode?: boolean;
  modelId?: string;
  yoloMode?: boolean;
  sessionCustomPath?: string;
  sessionCustomArgs?: string;
  sessionCustomEnvVars?: Record<string, string>;
  sessionCustomModel?: string;
  sessionCustomContextWindow?: number;
}

interface CreateSessionInput {
  agentType: string;
  projectRoot: string;
  name: string;
  initialContext: string;
  groupId?: string;
  saveToHistory?: boolean;
}

export interface CreatedSession {
  session: {
    name: string;
    toolType: string;
    projectRoot: string;
    cwd: string;
    state: string;
    groupId?: string;
    aiTabs: Array<{
      id: string;
      logs: unknown[];
      saveToHistory?: boolean;
    }>;
  };
  tabId: string;
  spawnConfig: SpawnConfig;
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

function getAgentsApi() {
  return (globalThis as any).window?.maestro?.agents;
}

// ---------------------------------------------------------------------------
// buildSpawnConfigForAgent
// ---------------------------------------------------------------------------

export async function buildSpawnConfigForAgent(
  input: SpawnConfigInput
): Promise<SpawnConfig | null> {
  const api = getAgentsApi();
  if (!api) return null;

  const agent: AgentConfigLike | null = await api.get(input.toolType);
  if (!agent || !agent.available) return null;

  const config: SpawnConfig = {
    command: agent.path || agent.command,
    sessionId: input.sessionId,
    toolType: input.toolType,
    cwd: input.cwd,
    args: agent.args ?? [],
  };

  if (input.prompt !== undefined) config.prompt = input.prompt;
  if (input.agentSessionId !== undefined) config.agentSessionId = input.agentSessionId;
  if (input.readOnlyMode !== undefined) config.readOnlyMode = input.readOnlyMode;
  if (input.modelId !== undefined) config.modelId = input.modelId;
  if (input.yoloMode !== undefined) config.yoloMode = input.yoloMode;
  if (input.sessionCustomPath !== undefined) config.sessionCustomPath = input.sessionCustomPath;
  if (input.sessionCustomArgs !== undefined) config.sessionCustomArgs = input.sessionCustomArgs;
  if (input.sessionCustomEnvVars !== undefined) config.sessionCustomEnvVars = input.sessionCustomEnvVars;
  if (input.sessionCustomModel !== undefined) config.sessionCustomModel = input.sessionCustomModel;
  if (input.sessionCustomContextWindow !== undefined) config.sessionCustomContextWindow = input.sessionCustomContextWindow;

  return config;
}

// ---------------------------------------------------------------------------
// createSessionForAgent
// ---------------------------------------------------------------------------

export async function createSessionForAgent(
  input: CreateSessionInput
): Promise<CreatedSession | null> {
  const api = getAgentsApi();
  if (!api) return null;

  const agent: AgentConfigLike | null = await api.get(input.agentType);
  if (!agent || !agent.available) return null;

  const tabId = generateId();

  const spawnConfig = await buildSpawnConfigForAgent({
    sessionId: tabId,
    toolType: input.agentType,
    cwd: input.projectRoot,
    prompt: input.initialContext,
    readOnlyMode: false,
  });

  if (!spawnConfig) return null;

  const session: CreatedSession['session'] = {
    name: input.name,
    toolType: input.agentType,
    projectRoot: input.projectRoot,
    cwd: input.projectRoot,
    state: 'idle',
    aiTabs: [
      {
        id: tabId,
        logs: [],
        ...(input.saveToHistory !== undefined ? { saveToHistory: input.saveToHistory } : {}),
      },
    ],
  };

  if (input.groupId !== undefined) session.groupId = input.groupId;

  return { session, tabId, spawnConfig };
}

// ---------------------------------------------------------------------------
// agentSupportsContextTransfer
// ---------------------------------------------------------------------------

export async function agentSupportsContextTransfer(
  agentType: string
): Promise<boolean> {
  const api = getAgentsApi();
  if (!api?.getCapabilities) return false;

  const caps = await api.getCapabilities(agentType);
  return caps?.supportsContextMerge === true;
}

// ---------------------------------------------------------------------------
// getAgentInfo
// ---------------------------------------------------------------------------

export async function getAgentInfo(
  agentType: string
): Promise<AgentConfigLike | null> {
  const api = getAgentsApi();
  if (!api) return null;

  const agent: AgentConfigLike | null = await api.get(agentType);
  return agent ?? null;
}

// ---------------------------------------------------------------------------
// SSH remote helpers
// ---------------------------------------------------------------------------

export function getSessionSshRemoteId(
  session: SessionSshInfo | null | undefined
): string | undefined {
  if (!session) return undefined;
  if (session.sshRemoteId) return session.sshRemoteId;
  const configId = session.sessionSshRemoteConfig?.remoteId;
  return configId || undefined;
}

export function isSessionRemote(
  session: SessionSshInfo | null | undefined
): boolean {
  if (!session) return false;
  if (session.sshRemoteId) return true;
  return session.sessionSshRemoteConfig?.enabled === true;
}
