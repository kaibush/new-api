/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { formatNumber } from '@/lib/format'

export type FilePreviewCategory =
  | 'video'
  | 'audio'
  | 'html'
  | 'svg'
  | 'pdf'
  | 'markdown'
  | 'code'
  | 'image'
  | 'none'

export type ClassifiedCommunityFile = {
  category: FilePreviewCategory
  extension: string
  mimeType: string
  label: string
  previewable: boolean
  isJson?: boolean
}

const VIDEO_TYPES: Record<string, string> = {
  mp4: 'video/mp4',
  m4v: 'video/mp4',
  webm: 'video/webm',
  mov: 'video/quicktime',
  ogv: 'video/ogg',
}

const AUDIO_TYPES: Record<string, string> = {
  mp3: 'audio/mpeg',
  wav: 'audio/wav',
  ogg: 'audio/ogg',
  oga: 'audio/ogg',
  m4a: 'audio/mp4',
  aac: 'audio/aac',
  flac: 'audio/flac',
  opus: 'audio/opus',
  weba: 'audio/webm',
}

const IMAGE_TYPES: Record<string, string> = {
  png: 'image/png',
  jpg: 'image/jpeg',
  jpeg: 'image/jpeg',
  webp: 'image/webp',
  gif: 'image/gif',
  avif: 'image/avif',
  bmp: 'image/bmp',
  ico: 'image/x-icon',
}

const CODE_EXTENSIONS = new Set([
  'txt',
  'log',
  'json',
  'jsonl',
  'yaml',
  'yml',
  'toml',
  'ini',
  'conf',
  'cfg',
  'env',
  'csv',
  'tsv',
  'xml',
  'js',
  'mjs',
  'cjs',
  'ts',
  'tsx',
  'jsx',
  'py',
  'go',
  'rs',
  'java',
  'kt',
  'c',
  'cc',
  'cpp',
  'h',
  'hpp',
  'cs',
  'rb',
  'php',
  'sh',
  'bash',
  'zsh',
  'ps1',
  'sql',
  'css',
  'scss',
  'less',
  'vue',
  'svelte',
  'diff',
  'patch',
  'dockerfile',
  'gitignore',
])

const EXTENSIONLESS_TEXT_NAMES = new Set([
  'dockerfile',
  'makefile',
  'readme',
  'license',
])

export const MAX_TEXT_PREVIEW_BYTES = 2 * 1024 * 1024

function extractExtension(value: string): string {
  const clean = value.split(/[?#]/, 1)[0]?.trim() ?? ''
  const lastSlash = Math.max(clean.lastIndexOf('/'), clean.lastIndexOf('\\'))
  const base = lastSlash >= 0 ? clean.slice(lastSlash + 1) : clean
  const dot = base.lastIndexOf('.')
  if (dot <= 0 || dot === base.length - 1) return ''
  return base.slice(dot + 1).toLowerCase()
}

export function classifyCommunityFile(
  filename: string,
  url?: string
): ClassifiedCommunityFile {
  const ext = extractExtension(filename) || (url ? extractExtension(url) : '')
  const lowerBase = filename.trim().toLowerCase()

  if (ext && VIDEO_TYPES[ext]) {
    return {
      category: 'video',
      extension: ext,
      mimeType: VIDEO_TYPES[ext],
      label: ext.toUpperCase(),
      previewable: true,
    }
  }
  if (ext && AUDIO_TYPES[ext]) {
    return {
      category: 'audio',
      extension: ext,
      mimeType: AUDIO_TYPES[ext],
      label: ext.toUpperCase(),
      previewable: true,
    }
  }
  if (ext === 'html' || ext === 'htm') {
    return {
      category: 'html',
      extension: ext,
      mimeType: 'text/html',
      label: 'HTML',
      previewable: true,
    }
  }
  if (ext === 'svg') {
    return {
      category: 'svg',
      extension: ext,
      mimeType: 'image/svg+xml',
      label: 'SVG',
      previewable: true,
    }
  }
  if (ext === 'pdf') {
    return {
      category: 'pdf',
      extension: ext,
      mimeType: 'application/pdf',
      label: 'PDF',
      previewable: true,
    }
  }
  if (ext === 'md' || ext === 'markdown' || ext === 'mdx') {
    return {
      category: 'markdown',
      extension: ext,
      mimeType: 'text/markdown',
      label: 'MD',
      previewable: true,
    }
  }
  if (ext && IMAGE_TYPES[ext]) {
    return {
      category: 'image',
      extension: ext,
      mimeType: IMAGE_TYPES[ext],
      label: ext.toUpperCase(),
      previewable: true,
    }
  }
  if (
    (ext && CODE_EXTENSIONS.has(ext)) ||
    EXTENSIONLESS_TEXT_NAMES.has(lowerBase)
  ) {
    return {
      category: 'code',
      extension: ext || 'txt',
      mimeType: 'text/plain; charset=utf-8',
      label: (ext || 'TXT').toUpperCase(),
      previewable: true,
      isJson: ext === 'json',
    }
  }

  return {
    category: 'none',
    extension: ext,
    mimeType: 'application/octet-stream',
    label: ext ? ext.toUpperCase() : 'FILE',
    previewable: false,
  }
}

export function formatFileSize(bytes: number, locale?: string): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '0 B'
  if (bytes < 1024) {
    return `${formatNumber(bytes, locale)} B`
  }
  const units = ['KB', 'MB', 'GB']
  let value = bytes / 1024
  let unitIndex = 0
  while (value >= 1024 && unitIndex < units.length - 1) {
    value /= 1024
    unitIndex += 1
  }
  let decimals = 2
  if (value >= 100) {
    decimals = 0
  } else if (value >= 10) {
    decimals = 1
  }
  const factor = 10 ** decimals
  const formatted = formatNumber(Math.round(value * factor) / factor, locale)
  return `${formatted} ${units[unitIndex]}`
}

export function buildSvgPreviewDocument(svgSource: string): string {
  return `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<style>
  html, body {
    margin: 0;
    padding: 16px;
    width: 100%;
    height: 100%;
    box-sizing: border-box;
    display: flex;
    align-items: center;
    justify-content: center;
    background: #f8fafc;
    overflow: auto;
  }
  svg {
    max-width: 100%;
    max-height: 100%;
    height: auto;
  }
</style>
</head>
<body>${svgSource}</body>
</html>`
}
