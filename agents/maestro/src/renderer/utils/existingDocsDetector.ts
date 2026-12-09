/**
 * Detection of existing Auto Run documents in a project.
 *
 * Never existed in git history (verified 2026-12-08); its 379-line test file
 * is the specification. Every rule below maps to an assertion there —
 * verify with:
 * vitest run agents/maestro/src/__tests__/renderer/utils/existingDocsDetector.test.ts
 *
 * Pinned semantics:
 *   - AUTO_RUN_FOLDER_NAME is exactly 'Auto Run Docs' (the test pins the
 *     literal string; it is load-bearing — existing project folders on disk
 *     use this name).
 *   - Path join strips ONE trailing slash before appending, empty project
 *     path yields '/Auto Run Docs', and forward slashes are preserved even
 *     for Windows-style inputs (the IPC bridge normalizes, this layer does
 *     not).
 *   - Every function swallows failure modes into empty results (false / [] /
 *     0): the folder not existing (success:false ENOENT), the bridge
 *     REJECTING (permission denied / network), and files being undefined are
 *     all indistinguishable from "no docs yet" by design — the wizard uses
 *     these to decide whether to offer iteration, and a probe error must not
 *     masquerade as "docs exist".
 *   - Documents map name -> { name, filename: name + '.md', path: folder +
 *     '/' + name + '.md' }; special characters in names pass through
 *     untouched (the test pins 'phase-1 (draft)').
 */

/**
 * The literal on-disk folder name. Tests pin the exact string.
 */
export const AUTO_RUN_FOLDER_NAME = 'Auto Run Docs';

/**
 * One Auto Run document as the wizard UI consumes it.
 */
export interface ExistingDocument {
  name: string;
  filename: string;
  path: string;
}

/** Response shape of the window.maestro.autorun.listDocs IPC bridge. */
interface ListDocsResponse {
  success: boolean;
  files?: string[];
  error?: string;
}

/**
 * The autorun IPC bridge. Typed loosely on purpose: the test suite replaces
 * window entirely with a stub object, so this accessor must tolerate a
 * missing window/maestro without throwing at import time.
 */
function autorunBridge(): { listDocs: (path: string) => Promise<ListDocsResponse> } | null {
  const w = (globalThis as { window?: unknown }).window as
    | { maestro?: { autorun?: { listDocs: (path: string) => Promise<ListDocsResponse> } } }
    | undefined;
  return w?.maestro?.autorun ?? null;
}

/**
 * Project path + the Auto Run folder, trailing-slash safe. One trailing
 * slash is stripped so '/p/' and '/p' both yield '/p/Auto Run Docs'; an
 * empty input yields '/Auto Run Docs' (pinned).
 */
export function getAutoRunFolderPath(projectPath: string): string {
  const base = projectPath.replace(/\/+$/, '');
  return `${base}/${AUTO_RUN_FOLDER_NAME}`;
}

/**
 * Shared probe: calls listDocs and returns the files array, or null on any
 * failure (unsuccessful response, missing files, missing bridge, or a
 * rejected promise — all pinned as empty-result cases).
 */
async function probeDocs(projectPath: string): Promise<string[] | null> {
  const bridge = autorunBridge();
  if (!bridge) return null;
  try {
    const res = await bridge.listDocs(getAutoRunFolderPath(projectPath));
    if (!res || res.success !== true || !Array.isArray(res.files)) return null;
    return res.files;
  } catch {
    // Rejections (permission denied, network, timeout) are "no docs" for
    // decision purposes — pinned by the mockRejectedValue cases.
    return null;
  }
}

export async function hasExistingAutoRunDocs(projectPath: string): Promise<boolean> {
  const files = await probeDocs(projectPath);
  return files !== null && files.length > 0;
}

export async function getExistingAutoRunDocs(projectPath: string): Promise<ExistingDocument[]> {
  const files = await probeDocs(projectPath);
  if (files === null) return [];
  const folder = getAutoRunFolderPath(projectPath);
  return files.map((name) => ({
    name,
    filename: `${name}.md`,
    path: `${folder}/${name}.md`,
  }));
}

export async function getExistingAutoRunDocsCount(projectPath: string): Promise<number> {
  const files = await probeDocs(projectPath);
  return files === null ? 0 : files.length;
}
