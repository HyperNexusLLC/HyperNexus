/**
 * renderer/types/fileTree — file-tree node shape.
 *
 * Reconstructed from import sites (FileExplorerPanel, HistoryDetailModal,
 * FilePreview, AppModals, AutoRun, useFileTreeManagement tests) and the
 * mockFileTree fixtures: nodes are `{ name, type: 'file'|'folder', children? }`.
 */

export interface FileNode {
  name: string;
  type: 'file' | 'folder';
  children?: FileNode[];
}
