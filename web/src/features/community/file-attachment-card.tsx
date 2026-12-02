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
import {
  Download,
  File,
  FileAudio,
  FileCode,
  FileImage,
  FileText,
  Globe,
  Play,
} from 'lucide-react'
import type { Ref } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import {
  classifyCommunityFile,
  formatFileSize,
  type FilePreviewCategory,
} from './file-preview-utils'

type FileAttachmentCardProps = {
  filename: string
  url: string
  size: number
  locale?: string
  triggerRef?: Ref<HTMLButtonElement>
  onPreview: () => void
}

function getCategoryIcon(category: FilePreviewCategory) {
  switch (category) {
    case 'video':
      return Play
    case 'audio':
      return FileAudio
    case 'html':
      return Globe
    case 'svg':
    case 'image':
      return FileImage
    case 'code':
      return FileCode
    case 'pdf':
    case 'markdown':
      return FileText
    default:
      return File
  }
}

export function FileAttachmentCard(props: FileAttachmentCardProps) {
  const { t } = useTranslation()
  const info = classifyCommunityFile(props.filename, props.url)
  const Icon = getCategoryIcon(info.category)
  const sizeLabel = formatFileSize(props.size, props.locale)

  if (!info.previewable) {
    return (
      <a
        href={props.url}
        target='_blank'
        rel='noopener noreferrer'
        className='bg-background/80 hover:bg-background border-border/70 flex w-full max-w-sm items-center gap-3 rounded-xl border px-3 py-2.5 text-left transition-colors'
      >
        <div className='bg-muted text-muted-foreground flex size-10 shrink-0 items-center justify-center rounded-lg'>
          <Icon className='size-5' aria-hidden='true' />
        </div>
        <div className='min-w-0 flex-1'>
          <p className='truncate text-sm font-medium' title={props.filename}>
            {props.filename}
          </p>
          <div className='text-muted-foreground mt-0.5 flex items-center gap-1.5 text-xs'>
            <Badge
              variant='secondary'
              className='h-4 px-1 font-mono text-[10px]'
            >
              {info.label}
            </Badge>
            <span className='tabular-nums'>{sizeLabel}</span>
          </div>
        </div>
        <Download
          className='text-muted-foreground size-4 shrink-0'
          aria-hidden='true'
        />
      </a>
    )
  }

  const actionHint = info.category === 'video' ? t('Play video') : t('Preview')

  return (
    <div className='bg-background/80 border-border/70 flex w-full max-w-sm items-center gap-1.5 rounded-xl border p-1.5'>
      <button
        ref={props.triggerRef}
        type='button'
        onClick={props.onPreview}
        aria-label={t('Preview {{filename}}', { filename: props.filename })}
        className='hover:bg-accent/60 flex min-w-0 flex-1 items-center gap-3 rounded-lg px-2 py-1.5 text-left transition-colors'
      >
        <div
          className={cn(
            'flex size-10 shrink-0 items-center justify-center rounded-lg',
            info.category === 'video'
              ? 'bg-primary text-primary-foreground'
              : 'bg-primary/10 text-primary'
          )}
        >
          <Icon className='size-5' aria-hidden='true' />
        </div>
        <div className='min-w-0 flex-1'>
          <p className='truncate text-sm font-medium' title={props.filename}>
            {props.filename}
          </p>
          <div className='text-muted-foreground mt-0.5 flex flex-wrap items-center gap-1.5 text-xs'>
            <Badge
              variant='secondary'
              className='h-4 px-1 font-mono text-[10px]'
            >
              {info.label}
            </Badge>
            <span className='tabular-nums'>{sizeLabel}</span>
            <span>·</span>
            <span className='text-primary font-medium'>{actionHint}</span>
          </div>
        </div>
      </button>

      {!props.url.startsWith('blob:') ? (
        <a
          href={props.url}
          target='_blank'
          rel='noopener noreferrer'
          aria-label={t('Download {{filename}}', { filename: props.filename })}
          title={t('Download')}
          className={cn(
            buttonVariants({ variant: 'ghost', size: 'icon-sm' }),
            'text-muted-foreground hover:text-foreground shrink-0'
          )}
        >
          <Download className='size-4' aria-hidden='true' />
        </a>
      ) : null}
    </div>
  )
}
