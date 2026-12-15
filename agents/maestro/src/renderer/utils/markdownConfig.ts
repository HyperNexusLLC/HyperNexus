/**
 * renderer/utils/markdownConfig — style generators and component factories
 * for markdown rendering. Reconstructed from AutoRun.tsx and
 * HistoryDetailModal.tsx call sites.
 */
import React from 'react';

interface ThemeLike {
  colors: Record<string, string>;
  [key: string]: unknown;
}

/** Generate prose CSS for terminal-style markdown rendering. */
export function generateTerminalProseStyles(theme: ThemeLike): string {
  return `
    .prose { color: ${theme.colors.textMain ?? '#d4d4d4'}; line-height: 1.6; }
    .prose h1, .prose h2, .prose h3 { color: ${theme.colors.textMain ?? '#d4d4d4'}; }
    .prose code { background: ${theme.colors.bgActivity ?? '#333'}; padding: 2px 4px; border-radius: 3px; }
    .prose pre { background: ${theme.colors.bgActivity ?? '#333'}; padding: 12px; border-radius: 6px; overflow-x: auto; }
    .prose a { color: ${theme.colors.accent ?? '#007acc'}; }
    .prose blockquote { border-left: 3px solid ${theme.colors.border ?? '#404040'}; margin-left: 0; padding-left: 12px; }
  `;
}

/** Generate prose CSS for AutoRun markdown rendering. */
export function generateAutoRunProseStyles(theme: ThemeLike): string {
  return generateTerminalProseStyles(theme);
}

/** Create markdown component overrides (code blocks, links, etc.). */
export function createMarkdownComponents(options: {
  theme: ThemeLike;
  customLanguageRenderers?: Record<string, (props: { code: string; theme: ThemeLike }) => unknown>;
}): Record<string, React.ComponentType<Record<string, unknown>>> {
  const { customLanguageRenderers = {} } = options;
  return {
    code: ({ className, children }: { className?: string; children?: React.ReactNode }) => {
      const lang = className?.replace(/language-/, '') ?? '';
      const code = typeof children === 'string' ? children : String(children ?? '');
      const custom = customLanguageRenderers[lang];
      if (custom) return custom({ code, theme: options.theme }) as React.ReactElement;
      return React.createElement('code', { className }, children);
    },
  };
}
