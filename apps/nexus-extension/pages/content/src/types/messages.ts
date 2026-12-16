/**
 * Message type definitions for MCP communication
 *
 * These types ensure consistency between the context bridge, MCP client, and background script
 */

import type { ServerConfig, ConnectionStatus, Tool } from './stores';
import type { ProtocolWithReturn } from 'webext-bridge';

// Base message structure for all communication
export interface BaseMessage {
  type: string;
  payload?: any;
  origin: 'content' | 'background' | 'popup' | 'options';
  timestamp: number;
  id?: string;
}

// Request message structure
export interface RequestMessage<T = any> extends BaseMessage {
  payload: T;
  expectResponse?: boolean;
}

// Response message structure
export interface ResponseMessage<T = any> extends BaseMessage {
  payload?: T;
  error?: string;
  success?: boolean;
  processingTime?: number;
}

// MCP-specific message types and payloads

// Tool execution
export interface CallToolRequest {
  toolName: string;
  args: Record<string, unknown>;
  profileId: string;
}

export interface CallToolResponse {
  result: any;
}

// Connection status
export interface GetConnectionStatusRequest {
  profileId?: string;
}

export interface GetConnectionStatusResponse {
  status: ConnectionStatus;
  isConnected: boolean;
  timestamp: number;
}

// Tools listing
export interface GetToolsRequest {
  forceRefresh?: boolean;
  profileId?: string; // Optional for backwards compatibility, but should be provided in Multi-Proxy
}

export interface GetToolsResponse {
  tools: Tool[];
}

// Force reconnect
export interface ForceReconnectRequest {
  profileId: string;
  uri?: string;
  transportType?: string;
}

export interface ForceReconnectResponse {
  isConnected: boolean;
  message?: string;
  error?: string;
}

// Server configuration
export interface GetServerConfigRequest {
  profileId?: string;
}

export interface GetServerConfigResponse {
  config: ServerConfig;
}

export interface UpdateServerConfigRequest {
  config: Partial<ServerConfig>;
  profileId?: string;
}

export interface UpdateServerConfigResponse {
  success: boolean;
}

// Heartbeat
export interface HeartbeatRequest {
  timestamp: number;
  profileId?: string;
}

export interface HeartbeatResponse {
  timestamp: number;
  isConnected: boolean;
  receivedTimestamp: number;
  profileId?: string;
  telemetry?: any;
}

// Save context (page/selection capture forwarded to Nexus Core memory)
export interface SaveContextRequest {
  content: string;
  name?: string;
  source?: string;
  sourceUrl?: string;
  sourceTitle?: string;
  profileId?: string;
  timestamp?: number;
}

export interface SaveContextResponse {
  success: boolean;
  error?: string;
}

// Browser history ingestion (background forwards history to Nexus Core)
export interface IngestHistoryRequest {
  limit?: number;
}

export interface IngestHistoryResponse {
  success?: boolean;
  error?: string;
  [key: string]: unknown;
}

// Browser action executed by the content script on behalf of Nexus Core
// (MCP-to-web). The result shape depends on the action, so it stays unknown.
export interface ExecuteBrowserActionRequest {
  method: string;
  params?: any;
  requestId: string | number;
}

// Broadcast message types (one-way messages from background to content)

export interface ConnectionStatusChangedBroadcast {
  status: ConnectionStatus;
  error?: string;
  isConnected: boolean;
  timestamp: number;
  profileId?: string;
}

export interface ToolUpdateBroadcast {
  tools: Tool[];
  profileId?: string;
}

export interface ServerConfigUpdatedBroadcast {
  config: ServerConfig;
  profileId?: string;
}

export interface HeartbeatResponseBroadcast {
  timestamp: number;
  isConnected: boolean;
  profileId?: string;
}

// Message type union for better type safety
export type McpMessageType =
  | 'mcp:call-tool'
  | 'mcp:get-connection-status'
  | 'mcp:get-tools'
  | 'mcp:force-reconnect'
  | 'mcp:get-server-config'
  | 'mcp:update-server-config'
  | 'mcp:heartbeat'
  | 'mcp:save-context'
  | 'mcp:ingest-history'
  | 'mcp:execute-browser-action'
  | 'connection:status-changed'
  | 'mcp:tool-update'
  | 'mcp:server-config-updated'
  | 'mcp:heartbeat-response';

// Utility type for request/response mapping
export interface McpMessageMap {
  'mcp:call-tool': {
    request: CallToolRequest;
    response: CallToolResponse;
  };
  'mcp:get-connection-status': {
    request: GetConnectionStatusRequest;
    response: GetConnectionStatusResponse;
  };
  'mcp:get-tools': {
    request: GetToolsRequest;
    response: GetToolsResponse;
  };
  'mcp:force-reconnect': {
    request: ForceReconnectRequest;
    response: ForceReconnectResponse;
  };
  'mcp:get-server-config': {
    request: GetServerConfigRequest;
    response: GetServerConfigResponse;
  };
  'mcp:update-server-config': {
    request: UpdateServerConfigRequest;
    response: UpdateServerConfigResponse;
  };
  'mcp:heartbeat': {
    request: HeartbeatRequest;
    response: HeartbeatResponse;
  };
  'mcp:save-context': {
    request: SaveContextRequest;
    response: SaveContextResponse;
  };
  'mcp:ingest-history': {
    request: IngestHistoryRequest;
    response: IngestHistoryResponse;
  };
  'mcp:execute-browser-action': {
    request: ExecuteBrowserActionRequest;
    response: unknown;
  };
}

// Error categories for better error handling
export enum ErrorCategory {
  CONNECTION_ERROR = 'connection_error',
  TOOL_ERROR = 'tool_error',
  VALIDATION_ERROR = 'validation_error',
  TIMEOUT_ERROR = 'timeout_error',
  UNKNOWN_ERROR = 'unknown_error',
}

// Enhanced error structure
export interface McpError {
  category: ErrorCategory;
  message: string;
  code?: string | number;
  context?: Record<string, any>;
  timestamp: number;
}

// Message validation helpers
export function isValidMessageType(type: string): type is McpMessageType {
  const validTypes: McpMessageType[] = [
    'mcp:call-tool',
    'mcp:get-connection-status',
    'mcp:get-tools',
    'mcp:force-reconnect',
    'mcp:get-server-config',
    'mcp:update-server-config',
    'mcp:heartbeat',
    'mcp:save-context',
    'mcp:ingest-history',
    'mcp:execute-browser-action',
    'connection:status-changed',
    'mcp:tool-update',
    'mcp:server-config-updated',
    'mcp:heartbeat-response',
  ];

  return validTypes.includes(type as McpMessageType);
}

export function createRequestMessage<T extends keyof McpMessageMap>(
  type: T,
  payload: McpMessageMap[T]['request'],
  id?: string,
): RequestMessage<McpMessageMap[T]['request']> {
  return {
    type,
    payload,
    origin: 'content',
    timestamp: Date.now(),
    id: id || `msg_${Date.now()}_${Math.random().toString(36).substring(2, 11)}`,
    expectResponse: true,
  };
}

export function createResponseMessage<T extends keyof McpMessageMap>(
  type: T,
  payload: McpMessageMap[T]['response'],
  originalMessage: RequestMessage,
  success: boolean = true,
  processingTime?: number,
): ResponseMessage<McpMessageMap[T]['response']> {
  return {
    type,
    payload,
    origin: 'background',
    timestamp: Date.now(),
    id: originalMessage.id,
    success,
    processingTime,
  };
}

export function createErrorResponse(
  originalMessage: RequestMessage,
  error: string | McpError,
  processingTime?: number,
): ResponseMessage {
  return {
    type: originalMessage.type,
    origin: 'background',
    timestamp: Date.now(),
    id: originalMessage.id,
    error: typeof error === 'string' ? error : error.message,
    success: false,
    processingTime,
  };
}

export function createBroadcastMessage<T>(type: McpMessageType, payload: T): BaseMessage {
  return {
    type,
    payload,
    origin: 'background',
    timestamp: Date.now(),
  };
}

// ---------------------------------------------------------------------------
// webext-bridge ProtocolMap
// ---------------------------------------------------------------------------

declare module 'webext-bridge' {
  export interface ProtocolMap {
    // Two-way requests
    'mcp:call-tool': ProtocolWithReturn<CallToolRequest, CallToolResponse>;
    'mcp:get-connection-status': ProtocolWithReturn<GetConnectionStatusRequest, GetConnectionStatusResponse>;
    'mcp:get-tools': ProtocolWithReturn<GetToolsRequest, GetToolsResponse>;
    'mcp:force-reconnect': ProtocolWithReturn<ForceReconnectRequest, ForceReconnectResponse>;
    'mcp:get-server-config': ProtocolWithReturn<GetServerConfigRequest, GetServerConfigResponse>;
    'mcp:update-server-config': ProtocolWithReturn<UpdateServerConfigRequest, UpdateServerConfigResponse>;
    'mcp:heartbeat': ProtocolWithReturn<HeartbeatRequest, HeartbeatResponse>;
    'mcp:save-context': ProtocolWithReturn<SaveContextRequest, SaveContextResponse>;
    'mcp:ingest-history': ProtocolWithReturn<IngestHistoryRequest, IngestHistoryResponse>;
    'mcp:execute-browser-action': ProtocolWithReturn<ExecuteBrowserActionRequest, unknown>;

    // One-way broadcasts from background to UI
    'connection:status-changed': ConnectionStatusChangedBroadcast;
    'mcp:tool-update': ToolUpdateBroadcast;
    'mcp:server-config-updated': ServerConfigUpdatedBroadcast;
    'mcp:heartbeat-response': HeartbeatResponseBroadcast;
  }
}
