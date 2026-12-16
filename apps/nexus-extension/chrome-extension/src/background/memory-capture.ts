import { createLogger } from '@extension/shared/lib/logger';

const logger = createLogger('MEMORY-CAPTURE');

/**
 * HyperMemory capture rail — slice 1 (parity gaps G1 + G2).
 *
 * G1: save the current page (title, URL, readable text) to the local
 *     HyperNexus kernel memory via POST /api/memory/add.
 * G2: save the current selection to kernel memory. D-9 is binding: the
 *     selection text comes ONLY from the context-menu click event
 *     (info.selectionText). The clipboard is never read.
 *
 * Kernel auth (go/internal/httpapi, requireWriteAuth): writes are open
 * unless the kernel runs with HYPERNEXUS_DASHBOARD_TOKEN set, in which case
 * the token is presented via X-Dashboard-Token / Authorization: Bearer.
 * Pink's kernel runs without the token, and the existing add-history call
 * in this background sends no auth header either — so neither do we.
 */

export const DEFAULT_KERNEL_BASE_URL = 'http://127.0.0.1:7778';
export const MAX_PAGE_TEXT_CHARS = 20_000;
// Kernel /api/memory/add writes measured 50-103s on the loaded pink kernel
export const MEMORY_ADD_TIMEOUT_MS = 240_000;

export const SAVE_PAGE_MENU_ID = 'hypermemory-save-page';
export const SAVE_SELECTION_MENU_ID = 'hypermemory-save-selection';

export interface MemoryPayload {
  content: string;
  title: string;
  category: string;
  tags: string[];
}

export interface PageCaptureData {
  title: string;
  url: string;
  text: string;
}

/**
 * Derive the kernel HTTP base URL from the configured MCP server URL
 * (chrome.storage.local 'mcpServerUrl', e.g. http://localhost:7778/api/sse
 * or ws://localhost:7778/api/ws). Falls back to the local kernel default.
 */
export function deriveKernelBaseUrl(serverUrl: string | undefined | null): string {
  if (!serverUrl) return DEFAULT_KERNEL_BASE_URL;
  try {
    const parsed = new URL(serverUrl);
    if (!parsed.host) return DEFAULT_KERNEL_BASE_URL;
    const protocol = parsed.protocol === 'wss:' ? 'https:' : 'http:';
    return `${protocol}//${parsed.host}`;
  } catch {
    return DEFAULT_KERNEL_BASE_URL;
  }
}

export function buildPageMemory(data: PageCaptureData): MemoryPayload {
  const text = (data.text || '').slice(0, MAX_PAGE_TEXT_CHARS);
  const title = data.title || data.url;
  return {
    content: [title, data.url, '', text].join('\n'),
    title,
    category: 'capture',
    tags: ['extension', 'page'],
  };
}

export function buildSelectionMemory(args: {
  selectionText: string;
  pageTitle?: string;
  pageUrl?: string;
}): MemoryPayload {
  const selection = (args.selectionText || '').trim();
  const content = args.pageUrl ? `${selection}\n\nSource: ${args.pageUrl}` : selection;
  return {
    content,
    title: args.pageTitle ? `Selection from ${args.pageTitle}` : 'Selection capture',
    category: 'capture',
    tags: ['extension', 'selection'],
  };
}

export async function postMemory(
  baseUrl: string,
  payload: MemoryPayload,
  fetchImpl: typeof fetch = fetch,
  timeoutMs: number = MEMORY_ADD_TIMEOUT_MS,
): Promise<unknown> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  try {
    const response = await fetchImpl(`${baseUrl}/api/memory/add`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
      signal: controller.signal,
    });
    if (!response.ok) {
      throw new Error(`Kernel memory add failed: HTTP ${response.status}`);
    }
    return await response.json().catch(() => ({}));
  } finally {
    clearTimeout(timer);
  }
}

/**
 * Runs inside the target page via chrome.scripting.executeScript.
 * Must stay fully self-contained: no imports, no closure references.
 */
export function extractPageContentInPage(): PageCaptureData {
  let text = '';
  try {
    text = document.body ? document.body.innerText || '' : '';
  } catch {
    text = '';
  }
  if (text.length > 60_000) {
    text = text.slice(0, 60_000);
  }
  return {
    title: document.title || '',
    url: window.location.href,
    text,
  };
}

async function flashBadge(ok: boolean): Promise<void> {
  try {
    await chrome.action.setBadgeText({ text: ok ? '✓' : '!' });
    await chrome.action.setBadgeBackgroundColor({ color: ok ? '#2e7d32' : '#c62828' });
    setTimeout(() => {
      chrome.action.setBadgeText({ text: '' }).catch(() => undefined);
    }, 3000);
  } catch {
    // Badge API unavailable (e.g. action disabled) — capture result is in the log.
  }
}

async function savePageToMemory(tab: chrome.tabs.Tab, getServerUrl: () => string): Promise<void> {
  if (!tab.id) return;
  try {
    const results = await chrome.scripting.executeScript({
      target: { tabId: tab.id },
      func: extractPageContentInPage,
    });
    const data = results?.[0]?.result as PageCaptureData | undefined;
    if (!data || !data.url) {
      throw new Error('Could not read page content (scripting returned no result)');
    }
    const payload = buildPageMemory(data);
    const result = await postMemory(deriveKernelBaseUrl(getServerUrl()), payload);
    logger.info('[MemoryCapture] Page saved to HyperMemory:', { url: data.url, result });
    await flashBadge(true);
  } catch (error) {
    logger.error('[MemoryCapture] Failed to save page:', error);
    await flashBadge(false);
  }
}

async function saveSelectionToMemory(
  info: chrome.contextMenus.OnClickData,
  tab: chrome.tabs.Tab | undefined,
  getServerUrl: () => string,
): Promise<void> {
  // D-9: selectionText from the menu event only — never the clipboard.
  const selectionText = (info.selectionText || '').trim();
  if (!selectionText) return;
  try {
    const payload = buildSelectionMemory({
      selectionText,
      pageTitle: tab?.title,
      pageUrl: info.pageUrl || tab?.url,
    });
    const result = await postMemory(deriveKernelBaseUrl(getServerUrl()), payload);
    logger.info('[MemoryCapture] Selection saved to HyperMemory:', { chars: selectionText.length, result });
    await flashBadge(true);
  } catch (error) {
    logger.error('[MemoryCapture] Failed to save selection:', error);
    await flashBadge(false);
  }
}

/**
 * Register the HyperMemory capture surfaces:
 * - context menu "Save page to HyperMemory" (page context) — G1
 * - context menu "Save selection to HyperMemory" (selection context) — G2
 * - toolbar action click saves the current page — G1
 */
export function initMemoryCapture(getServerUrl: () => string): void {
  chrome.runtime.onInstalled.addListener(() => {
    chrome.contextMenus.create({
      id: SAVE_PAGE_MENU_ID,
      title: 'Save page to HyperMemory',
      contexts: ['page'],
    });
    chrome.contextMenus.create({
      id: SAVE_SELECTION_MENU_ID,
      title: 'Save selection to HyperMemory',
      contexts: ['selection'],
    });
  });

  chrome.contextMenus.onClicked.addListener((info, tab) => {
    if (info.menuItemId === SAVE_PAGE_MENU_ID && tab) {
      void savePageToMemory(tab, getServerUrl);
    } else if (info.menuItemId === SAVE_SELECTION_MENU_ID) {
      void saveSelectionToMemory(info, tab, getServerUrl);
    }
  });

  chrome.action.onClicked.addListener(tab => {
    void savePageToMemory(tab, getServerUrl);
  });

  logger.debug('[MemoryCapture] HyperMemory capture (G1/G2) initialized');
}
