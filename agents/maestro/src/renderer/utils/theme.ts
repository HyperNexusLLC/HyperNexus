/**
 * renderer/utils/theme — theme and icon helpers.
 *
 * Reconstructed from import sites (FileExplorerPanel imports getFileIcon).
 */
import React from 'react';
import {
  FileText,
  FileCode,
  FileJson,
  FileImage,
  FileVideo,
  FileAudio,
  FileArchive,
  File,
  Folder,
  FolderOpen,
} from 'lucide-react';

/** Return a lucide-react icon component appropriate for a filename. */
export function getFileIcon(name: string, isFolder = false): React.ComponentType<{ className?: string; style?: React.CSSProperties }> {
  if (isFolder) return Folder;
  const ext = name.split('.').pop()?.toLowerCase() ?? '';
  switch (ext) {
    case 'ts':
    case 'tsx':
    case 'js':
    case 'jsx':
    case 'py':
    case 'go':
    case 'rs':
    case 'java':
    case 'c':
    case 'cpp':
    case 'h':
      return FileCode;
    case 'json':
      return FileJson;
    case 'md':
    case 'txt':
    case 'log':
      return FileText;
    case 'png':
    case 'jpg':
    case 'jpeg':
    case 'gif':
    case 'svg':
    case 'webp':
      return FileImage;
    case 'mp4':
    case 'avi':
    case 'mov':
    case 'webm':
      return FileVideo;
    case 'mp3':
    case 'wav':
    case 'ogg':
    case 'flac':
      return FileAudio;
    case 'zip':
    case 'tar':
    case 'gz':
    case '7z':
    case 'rar':
      return FileArchive;
    default:
      return File;
  }
}
