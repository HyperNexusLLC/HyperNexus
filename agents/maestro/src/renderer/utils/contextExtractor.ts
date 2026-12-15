/**
 * renderer/utils/contextExtractor — extract, format, and estimate context
 * for cross-agent context transfer. Reconstructed from the test suite.
 */
import type { LogEntry } from '../types';
import type { ContextSource, ContextUsageStats } from '../types/contextMerge';

const IMAGE_TOKEN_COST = 1500;
const MIN_DUPLICATE_LENGTH = 80;

// ---------------------------------------------------------------------------
// extractTabContext
// ---------------------------------------------------------------------------

export function extractTabContext(
  tab: {
    id: string;
    agentSessionId?: string | null;
    name?: string | null;
    logs: LogEntry[];
    usageStats?: ContextUsageStats;
  },
  projectName: string,
  session: { id: string; projectRoot: string; toolType: string }
): ContextSource {
  const tabLabel =
    tab.name ||
    (tab.agentSessionId ? tab.agentSessionId.slice(0, 8) : null) ||
    'New Tab';

  return {
    type: 'tab',
    sessionId: session.id,
    tabId: tab.id,
    agentSessionId: tab.agentSessionId ?? null,
    projectRoot: session.projectRoot,
    name: `${projectName} / ${tabLabel}`,
    logs: [...tab.logs],
    agentType: session.toolType,
    usageStats: tab.usageStats,
  };
}

// ---------------------------------------------------------------------------
// formatLogsForGrooming
// ---------------------------------------------------------------------------

interface GroomingOptions {
  maxImageTokens?: number;
}

function sourceToHeader(source: string): string {
  switch (source) {
    case 'user':
      return '## User';
    case 'ai':
      return '## Assistant';
    case 'error':
      return '## Error';
    case 'stdout':
      return '## Output';
    case 'stderr':
      return '## Error Output';
    default:
      return '## ' + source.charAt(0).toUpperCase() + source.slice(1);
  }
}

function stripLargeFileBlocks(text: string): string {
  // Pattern: ```lang:path\n...\n```  (code block with file path)
  text = text.replace(
    /```[\w+-]*:([^\n`]+)\n([\s\S]*?)```/g,
    (_match, filePath: string, code: string) => {
      const lineCount = code.split('\n').length;
      if (lineCount >= 15) {
        return `[File: ${filePath} — ${lineCount} lines, content available on disk]`;
      }
      return _match;
    }
  );

  // Pattern: "Contents of /path:" followed by a code block (Read tool output)
  text = text.replace(
    /Contents of ([^\n:]+):\s*\n```[\w+-]*\n([\s\S]*?)```/g,
    (_match, filePath: string, code: string) => {
      const lineCount = code.split('\n').length;
      if (lineCount >= 15) {
        return `[Read: ${filePath} — ${lineCount} lines, content available on disk]`;
      }
      return _match;
    }
  );

  return text;
}

function stripImages(logs: LogEntry[], maxImageTokens: number): { text: string; strippedCount: number } {
  // Collect all images with their timestamps, sorted oldest first
  const allImages: { path: string; timestamp: number }[] = [];
  for (const log of logs) {
    if (log.images && log.images.length > 0) {
      for (const img of log.images) {
        allImages.push({ path: img, timestamp: log.timestamp });
      }
    }
  }

  if (allImages.length === 0) return { text: '', strippedCount: 0 };

  // Sort oldest first
  allImages.sort((a, b) => a.timestamp - b.timestamp);

  const maxImages = Math.floor(maxImageTokens / IMAGE_TOKEN_COST);
  const strippedCount = Math.max(0, allImages.length - maxImages);

  if (strippedCount === 0) return { text: '', strippedCount: 0 };

  return {
    text: `[Note: ${strippedCount} image(s) stripped. Images can be re-referenced by path.]`,
    strippedCount,
  };
}

export function formatLogsForGrooming(
  logs: LogEntry[],
  options: GroomingOptions = {}
): string {
  const maxImageTokens = options.maxImageTokens ?? 0;
  const parts: string[] = [];

  for (const log of logs) {
    // Skip empty text
    if (!log.text || !log.text.trim()) continue;
    // Skip system messages
    if (log.source === 'system') continue;

    const header = sourceToHeader(log.source);
    const stripped = stripLargeFileBlocks(log.text);
    parts.push(`${header}\n${stripped}`);
  }

  // Image stripping note
  const imageResult = stripImages(logs, maxImageTokens);
  if (imageResult.text) {
    parts.push(imageResult.text);
  }

  return parts.join('\n\n');
}

// ---------------------------------------------------------------------------
// parseGroomedOutput
// ---------------------------------------------------------------------------

function headerToSource(header: string): string {
  const h = header.toLowerCase();
  if (h.includes('user')) return 'user';
  if (h.includes('assistant') || h.includes('ai')) return 'ai';
  if (h.includes('error')) return 'error';
  if (h.includes('system')) return 'system';
  return 'ai';
}

export function parseGroomedOutput(text: string): LogEntry[] {
  if (!text || !text.trim()) return [];

  const logs: LogEntry[] = [];
  const sections = text.split(/^(## .+)$/m);

  // sections[0] is before the first header (may be empty or unstructured text)
  const preamble = sections[0]?.trim();
  if (preamble) {
    logs.push({
      id: `log-${Date.now()}-0`,
      timestamp: Date.now(),
      source: 'ai',
      text: preamble,
    });
  }

  for (let i = 1; i < sections.length; i += 2) {
    const header = sections[i].replace(/^## /, '').trim();
    const body = (sections[i + 1] || '').trim();
    if (!body) continue;

    logs.push({
      id: `log-${Date.now()}-${i}`,
      timestamp: Date.now(),
      source: headerToSource(header) as LogEntry['source'],
      text: body,
    });
  }

  return logs;
}

// ---------------------------------------------------------------------------
// Token estimation
// ---------------------------------------------------------------------------

export function estimateTextTokenCount(text: string): number {
  return Math.ceil(text.length / 4);
}

export function estimateTokenCount(context: ContextSource): number {
  if (context.usageStats) {
    return (
      context.usageStats.inputTokens + context.usageStats.outputTokens
    );
  }

  let total = 0;
  for (const log of context.logs) {
    total += estimateTextTokenCount(log.text || '');
    if (log.images) {
      total += log.images.length * IMAGE_TOKEN_COST;
    }
  }
  return total;
}

export function calculateTotalTokens(contexts: ContextSource[]): number {
  return contexts.reduce((sum, ctx) => sum + estimateTokenCount(ctx), 0);
}

// ---------------------------------------------------------------------------
// findDuplicateContent
// ---------------------------------------------------------------------------

interface DuplicateInfo {
  sourceIndex: number;
  logIndex: number;
  estimatedTokens: number;
}

interface DuplicateResult {
  duplicates: DuplicateInfo[];
  estimatedSavings: number;
}

export function findDuplicateContent(contexts: ContextSource[]): DuplicateResult {
  const seen = new Map<string, number>(); // content -> first source index
  const duplicates: DuplicateInfo[] = [];
  let estimatedSavings = 0;

  for (let i = 0; i < contexts.length; i++) {
    for (let j = 0; j < contexts[i].logs.length; j++) {
      const text = contexts[i].logs[j].text || '';
      // Only check content above minimum length
      if (text.length < MIN_DUPLICATE_LENGTH) continue;

      // Also check for duplicate code blocks within the text
      const codeBlocks = text.match(/```[\s\S]*?```/g) || [];
      for (const block of codeBlocks) {
        if (block.length < MIN_DUPLICATE_LENGTH) continue;
        const key = block.trim();
        if (seen.has(key)) {
          const tokens = estimateTextTokenCount(key);
          duplicates.push({ sourceIndex: i, logIndex: j, estimatedTokens: tokens });
          estimatedSavings += tokens;
        } else {
          seen.set(key, i);
        }
      }

      // Check full text for exact duplicates
      const key = text.trim();
      if (seen.has(key)) {
        const tokens = estimateTextTokenCount(key);
        duplicates.push({ sourceIndex: i, logIndex: j, estimatedTokens: tokens });
        estimatedSavings += tokens;
      } else {
        seen.set(key, i);
      }
    }
  }

  return { duplicates, estimatedSavings };
}

// ---------------------------------------------------------------------------
// getContextSummary
// ---------------------------------------------------------------------------

interface ContextSummary {
  totalSources: number;
  totalLogs: number;
  estimatedTokens: number;
  byAgent: Record<string, number>;
}

export function getContextSummary(contexts: ContextSource[]): ContextSummary {
  const byAgent: Record<string, number> = {};
  let totalLogs = 0;

  for (const ctx of contexts) {
    totalLogs += ctx.logs.length;
    byAgent[ctx.agentType] = (byAgent[ctx.agentType] || 0) + 1;
  }

  return {
    totalSources: contexts.length,
    totalLogs,
    estimatedTokens: calculateTotalTokens(contexts),
    byAgent,
  };
}
