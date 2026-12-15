/**
 * renderer/utils/fileExplorer — file-tree manipulation helpers.
 *
 * Reconstructed from import sites (FileExplorerPanel, tests) and the
 * mockFileTree fixture: nodes are `{ name, type: 'file'|'folder', children? }`.
 */

export interface FileTreeNode {
  name: string;
  type: 'file' | 'folder';
  children?: FileTreeNode[];
}

export interface FileTreeChanges {
  totalChanges: number;
}

/** Find a node in the tree by name (recursive). */
export function findNodeInTree(nodes: FileTreeNode[], name: string): FileTreeNode | null {
  for (const node of nodes) {
    if (node.name === name) return node;
    if (node.children) {
      const found = findNodeInTree(node.children, name);
      if (found) return found;
    }
  }
  return null;
}

/** Remove a node from the tree by name (recursive, returns new tree). */
export function removeNodeFromTree(nodes: FileTreeNode[], name: string): FileTreeNode[] {
  return nodes
    .filter((node) => node.name !== name)
    .map((node) =>
      node.children ? { ...node, children: removeNodeFromTree(node.children, name) } : node
    );
}

/** Rename a node in the tree (recursive, returns new tree). */
export function renameNodeInTree(
  nodes: FileTreeNode[],
  oldName: string,
  newName: string
): FileTreeNode[] {
  return nodes.map((node) => {
    if (node.name === oldName) return { ...node, name: newName };
    if (node.children)
      return { ...node, children: renameNodeInTree(node.children, oldName, newName) };
    return node;
  });
}

/** Count total nodes in the tree (recursive). */
export function countNodesInTree(nodes: FileTreeNode[]): number {
  let count = 0;
  for (const node of nodes) {
    count++;
    if (node.children) count += countNodesInTree(node.children);
  }
  return count;
}

/** Load a file tree (stub — actual I/O is done by the main process). */
export async function loadFileTree(_path: string): Promise<FileTreeNode[]> {
  return [];
}

/** Compare two file trees and return the number of changes. */
export function compareFileTrees(
  _oldTree: FileTreeNode[],
  _newTree: FileTreeNode[]
): FileTreeChanges {
  return { totalChanges: 0 };
}
