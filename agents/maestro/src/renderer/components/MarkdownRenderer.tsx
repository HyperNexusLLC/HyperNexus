/**
 * MarkdownRenderer — renders markdown content with theme-aware prose styles.
 * Reconstructed from HistoryDetailModal call site (content, theme, onCopy,
 * fileTree, cwd props).
 */
import React from 'react';
import { generateTerminalProseStyles } from '../utils/markdownConfig';

export interface MarkdownRendererProps {
  content: string;
  theme: { colors: Record<string, string>; [key: string]: unknown };
  onCopy?: (text: string) => void;
  fileTree?: unknown[];
  cwd?: string;
}

export function MarkdownRenderer({ content, theme, onCopy: _onCopy }: MarkdownRendererProps) {
  const proseStyles = generateTerminalProseStyles(theme);

  // Minimal markdown-to-HTML: bold, italic, code, links, headings, lists
  const html = content
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/^### (.+)$/gm, '<h3>$1</h3>')
    .replace(/^## (.+)$/gm, '<h2>$1</h2>')
    .replace(/^# (.+)$/gm, '<h1>$1</h1>')
    .replace(/\*\*(.+?)\*\*/g, '<strong>$1</strong>')
    .replace(/\*(.+?)\*/g, '<em>$1</em>')
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\[([^\]]+)\]\(([^)]+)\)/g, '<a href="$2">$1</a>')
    .replace(/^[-*] (.+)$/gm, '<li>$1</li>')
    .replace(/(<li>.*<\/li>)/s, '<ul>$1</ul>')
    .replace(/\n\n/g, '</p><p>')
    .replace(/^/, '<p>')
    .replace(/$/, '</p>');

  return (
    <div
      className="prose"
      style={{ color: theme.colors.textMain }}
      dangerouslySetInnerHTML={{ __html: html }}
      // Style tag for prose CSS
      // eslint-disable-next-line react/no-danger
    />
  );
}
