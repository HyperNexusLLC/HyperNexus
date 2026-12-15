/**
 * renderer/services/inlineWizardDocumentGeneration
 *
 * Document parsing and phase-splitting utilities for the inline wizard's
 * document-generation flow. Reconstructed from the test suite.
 */

export interface GeneratedDocument {
  filename: string;
  content: string;
  phase: number;
  isUpdate: boolean;
}

/**
 * Parse `---BEGIN DOCUMENT---` / `---END DOCUMENT---` blocks from wizard output.
 * Each block may contain `FILENAME:`, `UPDATE:`, and `CONTENT:` fields.
 * Results are sorted by phase number (extracted from the filename).
 */
export function parseGeneratedDocuments(output: string): GeneratedDocument[] {
  if (!output || !output.includes('---BEGIN DOCUMENT---')) return [];

  const docs: GeneratedDocument[] = [];
  const blockRe = /---BEGIN DOCUMENT---([\s\S]*?)---END DOCUMENT---/g;
  let match: RegExpExecArray | null;

  while ((match = blockRe.exec(output)) !== null) {
    const block = match[1];

    // Extract FILENAME
    const filenameMatch = block.match(/FILENAME:\s*(.+)/);
    const filename = filenameMatch ? filenameMatch[1].trim() : 'document.md';

    // Extract UPDATE flag (case-insensitive)
    const updateMatch = block.match(/UPDATE:\s*(\w+)/i);
    const isUpdate = updateMatch ? updateMatch[1].toLowerCase() === 'true' : false;

    // Extract CONTENT (everything after the CONTENT: line)
    const contentMatch = block.match(/CONTENT:\s*\n?([\s\S]*)/);
    const content = contentMatch ? contentMatch[1].trim() : '';

    // Extract phase number from filename (e.g. "Phase-01-Setup.md" → 1)
    const phaseMatch = filename.match(/Phase-(\d+)/i);
    const phase = phaseMatch ? parseInt(phaseMatch[1], 10) : 0;

    docs.push({ filename, content, phase, isUpdate });
  }

  // Sort by phase number
  docs.sort((a, b) => a.phase - b.phase);
  return docs;
}

/**
 * Split a markdown document into phases based on `# Phase N:` headers.
 * Content without phase headers is treated as Phase 1 ("Initial Setup").
 */
export function splitIntoPhases(content: string): GeneratedDocument[] {
  if (!content || !content.trim()) return [];

  // Find all phase headers: "# Phase N: Description" or "# Phase N - Description"
  const headerRe = /^#\s*Phase\s+(\d+)[:\s-]+(.+)$/gim;
  const headers: { index: number; phase: number; description: string }[] = [];
  let match: RegExpExecArray | null;

  while ((match = headerRe.exec(content)) !== null) {
    headers.push({
      index: match.index,
      phase: parseInt(match[1], 10),
      description: match[2].trim(),
    });
  }

  if (headers.length === 0) {
    // No phase headers — treat entire content as Phase 1
    return [
      {
        filename: 'Phase-01-Initial-Setup.md',
        content: content.trim(),
        phase: 1,
        isUpdate: false,
      },
    ];
  }

  const docs: GeneratedDocument[] = [];
  for (let i = 0; i < headers.length; i++) {
    const start = headers[i].index;
    const end = i + 1 < headers.length ? headers[i + 1].index : content.length;
    const phaseContent = content.slice(start, end).trim();

    // Build filename from phase number + sanitized description
    const desc = headers[i].description
      .replace(/[/\\]/g, '-')
      .replace(/\s+/g, '-')
      .replace(/[^a-zA-Z0-9\-_.]/g, '');
    const padded = String(headers[i].phase).padStart(2, '0');

    docs.push({
      filename: `Phase-${padded}-${desc}.md`,
      content: phaseContent,
      phase: headers[i].phase,
      isUpdate: false,
    });
  }

  return docs;
}

/**
 * Sanitize a filename: replace path separators with dashes, remove `..`
 * sequences, strip leading dots. Returns `'document'` if the result is empty.
 */
export function sanitizeFilename(name: string): string {
  let result = name.trim();
  // Replace path separators with dashes
  result = result.replace(/[/\\]/g, '-');
  // Remove `..` sequences
  result = result.replace(/\.\./g, '');
  // Strip leading dots
  result = result.replace(/^\.+/, '');
  // If empty, return default
  if (!result) return 'document';
  return result;
}

/**
 * Generate a date-based wizard folder name: `Wizard-YYYY-MM-DD`.
 */
export function generateWizardFolderBaseName(): string {
  const now = new Date();
  const year = now.getFullYear();
  const month = String(now.getMonth() + 1).padStart(2, '0');
  const day = String(now.getDate()).padStart(2, '0');
  return `Wizard-${year}-${month}-${day}`;
}

/**
 * Count markdown task items (`- [ ]` or `- [x]` / `- [X]`) in content.
 */
export function countTasks(content: string): number {
  if (!content) return 0;
  const matches = content.match(/^\s*[-*]\s*\[[ xX]\]/gm);
  return matches ? matches.length : 0;
}
