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
  Code,
  Download,
  ExternalLink,
  Eye,
  FileAudio,
  ShieldCheck,
  WrapText,
} from 'lucide-react'
import { useEffect, useMemo, useState, type ComponentProps } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button, buttonVariants } from '@/components/ui/button'
import { Markdown } from '@/components/ui/markdown'
import { toIntlLocale } from '@/i18n/languages'
import { cn } from '@/lib/utils'

import { fetchCommunityFilePreview } from './api'
import {
  buildSvgPreviewDocument,
  classifyCommunityFile,
  formatFileSize,
  MAX_TEXT_PREVIEW_BYTES,
} from './file-preview-utils'

export type PreviewableCommunityFile = {
  messageId?: number
  url: string
  filename: string
  size: number
  localFile?: File
}

type LoadedPreview = {
  objectUrl?: string
  text?: string
  tooLargeForText?: boolean
}

type FilePreviewDialogProps = {
  file: PreviewableCommunityFile | null
  onClose: () => void
  finalFocus?: ComponentProps<typeof Dialog>['finalFocus']
}

function isTextCategory(category: string): boolean {
  return (
    category === 'html' ||
    category === 'svg' ||
    category === 'markdown' ||
    category === 'code'
  )
}

export function FilePreviewDialog(props: FilePreviewDialogProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const file = props.file
  const info = useMemo(
    () => (file ? classifyCommunityFile(file.filename, file.url) : null),
    [file]
  )

  const [state, setState] = useState<'idle' | 'loading' | 'ready' | 'error'>(
    'idle'
  )
  const [progress, setProgress] = useState<number | null>(null)
  const [loaded, setLoaded] = useState<LoadedPreview>({})
  const [reloadNonce, setReloadNonce] = useState(0)
  const [viewMode, setViewMode] = useState<'preview' | 'source'>('preview')
  const [prettyJson, setPrettyJson] = useState(true)
  const [wrapLines, setWrapLines] = useState(true)

  useEffect(() => {
    setViewMode('preview')
    setPrettyJson(true)
  }, [file?.messageId, file?.url, file?.filename])

  useEffect(() => {
    if (!file || !info || !info.previewable) {
      setState('idle')
      setLoaded({})
      setProgress(null)
      return
    }

    const controller = new AbortController()
    let createdUrl: string | undefined
    let active = true

    const load = async () => {
      setState('loading')
      setProgress(null)
      setLoaded({})

      try {
        const needsText = isTextCategory(info.category)
        if (needsText && file.size > MAX_TEXT_PREVIEW_BYTES) {
          if (!active) return
          setLoaded({ tooLargeForText: true })
          setState('ready')
          return
        }

        let buffer: ArrayBuffer
        if (file.localFile) {
          buffer = await file.localFile.arrayBuffer()
        } else if (file.url.startsWith('blob:')) {
          const response = await fetch(file.url, { signal: controller.signal })
          if (!response.ok) throw new Error('Failed to load blob preview')
          buffer = await response.arrayBuffer()
        } else if (file.messageId && file.messageId > 0) {
          buffer = await fetchCommunityFilePreview(file.messageId, {
            signal: controller.signal,
            onProgress: (percent) => {
              if (active) setProgress(percent)
            },
          })
        } else {
          throw new Error('Missing preview source')
        }

        if (!active) return

        if (needsText) {
          if (buffer.byteLength > MAX_TEXT_PREVIEW_BYTES) {
            setLoaded({ tooLargeForText: true })
          } else {
            const text = new TextDecoder('utf-8').decode(buffer)
            setLoaded({ text })
          }
          setState('ready')
          return
        }

        const blob = new Blob([buffer], { type: info.mimeType })
        createdUrl = URL.createObjectURL(blob)
        setLoaded({ objectUrl: createdUrl })
        setState('ready')
      } catch {
        if (!active || controller.signal.aborted) return
        setState('error')
      }
    }

    void load()

    return () => {
      active = false
      controller.abort()
      if (createdUrl) {
        URL.revokeObjectURL(createdUrl)
      }
    }
  }, [file, info, reloadNonce])

  const formattedCodeText = useMemo(() => {
    const raw = loaded.text ?? ''
    if (!info?.isJson || !prettyJson) return raw
    try {
      return JSON.stringify(JSON.parse(raw), null, 2)
    } catch {
      return raw
    }
  }, [info?.isJson, loaded.text, prettyJson])

  const svgDocument = useMemo(() => {
    if (info?.category !== 'svg' || !loaded.text) return ''
    return buildSvgPreviewDocument(loaded.text)
  }, [info?.category, loaded.text])

  const hasDualMode =
    info?.category === 'html' ||
    info?.category === 'svg' ||
    info?.category === 'markdown'

  const isCompactModal = info?.category === 'audio'
  const showSourceToolbar =
    state === 'ready' &&
    !loaded.tooLargeForText &&
    (hasDualMode || info?.category === 'code')

  const renderPreviewBody = () => {
    if (!file || !info) return null

    if (state === 'loading' || state === 'idle') {
      const loadingLabel =
        progress !== null && progress > 0 && progress < 100
          ? t('Loading preview ({{percent}}%)...', { percent: progress })
          : t('Loading preview...')
      return (
        <div className='flex h-full min-h-60 items-center justify-center'>
          <LoadingState message={loadingLabel} />
        </div>
      )
    }

    if (state === 'error') {
      return (
        <div className='flex h-full min-h-60 items-center justify-center'>
          <ErrorState
            title={t('Failed to load file preview')}
            description={t(
              'You can retry loading the preview or download the original file directly.'
            )}
            onRetry={() => setReloadNonce((prev) => prev + 1)}
            action={
              file.url && !file.url.startsWith('blob:') ? (
                <a
                  href={file.url}
                  target='_blank'
                  rel='noopener noreferrer'
                  className={buttonVariants({ variant: 'default', size: 'sm' })}
                >
                  <Download data-icon='inline-start' />
                  {t('Download')}
                </a>
              ) : null
            }
          />
        </div>
      )
    }

    if (loaded.tooLargeForText) {
      return (
        <div className='flex h-full min-h-60 flex-col items-center justify-center gap-3 text-center'>
          <p className='text-muted-foreground max-w-md text-sm'>
            {t(
              'This file is too large for inline text preview. Please download the original file to view it.'
            )}
          </p>
          {file.url && !file.url.startsWith('blob:') ? (
            <a
              href={file.url}
              target='_blank'
              rel='noopener noreferrer'
              className={buttonVariants({ variant: 'default', size: 'sm' })}
            >
              <Download data-icon='inline-start' />
              {t('Download')}
            </a>
          ) : null}
        </div>
      )
    }

    if (info.category === 'video' && loaded.objectUrl) {
      return (
        <div className='flex h-full min-h-64 w-full items-center justify-center overflow-hidden rounded-lg bg-black'>
          <video
            src={loaded.objectUrl}
            controls
            playsInline
            autoPlay
            preload='auto'
            className='max-h-full max-w-full'
          />
        </div>
      )
    }

    if (info.category === 'audio' && loaded.objectUrl) {
      return (
        <div className='bg-muted/30 flex flex-col items-center gap-4 rounded-xl border p-6'>
          <div className='bg-primary/10 text-primary flex size-14 items-center justify-center rounded-full'>
            <FileAudio className='size-7' aria-hidden='true' />
          </div>
          <p className='max-w-full truncate text-sm font-medium'>
            {file.filename}
          </p>
          <audio
            src={loaded.objectUrl}
            controls
            preload='auto'
            className='w-full'
          />
        </div>
      )
    }

    if (info.category === 'image' && loaded.objectUrl) {
      return (
        <div className='bg-muted/20 flex h-full min-h-64 w-full items-center justify-center overflow-hidden rounded-lg border p-2'>
          <img
            src={loaded.objectUrl}
            alt={file.filename}
            className='max-h-full max-w-full rounded object-contain'
          />
        </div>
      )
    }

    if (info.category === 'pdf' && loaded.objectUrl) {
      return (
        <div className='flex h-full min-h-72 flex-col gap-2'>
          <object
            data={loaded.objectUrl}
            type='application/pdf'
            aria-label={file.filename}
            className='min-h-0 w-full flex-1 rounded-lg border bg-white'
          >
            <div className='flex h-full flex-col items-center justify-center gap-3 p-6 text-center'>
              <p className='text-muted-foreground text-sm'>
                {t(
                  'If the embedded PDF viewer is limited on mobile, open it in a new tab or download the file.'
                )}
              </p>
              <a
                href={loaded.objectUrl}
                target='_blank'
                rel='noopener noreferrer'
                className={buttonVariants({ variant: 'default', size: 'sm' })}
              >
                <ExternalLink data-icon='inline-start' />
                {t('Open in new tab')}
              </a>
            </div>
          </object>
          <p className='text-muted-foreground text-xs'>
            {t(
              'If the embedded PDF viewer is limited on mobile, open it in a new tab or download the file.'
            )}
          </p>
        </div>
      )
    }

    if (info.category === 'html') {
      if (viewMode === 'preview') {
        return (
          <iframe
            title={file.filename}
            sandbox='allow-scripts'
            referrerPolicy='no-referrer'
            srcDoc={loaded.text ?? ''}
            className='h-full min-h-72 w-full rounded-lg border bg-white'
          />
        )
      }
      return (
        <pre
          className={cn(
            'bg-muted/30 h-full overflow-auto rounded-lg border p-4 font-mono text-xs leading-relaxed',
            wrapLines ? 'break-words whitespace-pre-wrap' : 'whitespace-pre'
          )}
        >
          <code>{loaded.text ?? ''}</code>
        </pre>
      )
    }

    if (info.category === 'svg') {
      if (viewMode === 'preview') {
        return (
          <iframe
            title={file.filename}
            sandbox=''
            referrerPolicy='no-referrer'
            srcDoc={svgDocument}
            className='h-full min-h-72 w-full rounded-lg border bg-white'
          />
        )
      }
      return (
        <pre
          className={cn(
            'bg-muted/30 h-full overflow-auto rounded-lg border p-4 font-mono text-xs leading-relaxed',
            wrapLines ? 'break-words whitespace-pre-wrap' : 'whitespace-pre'
          )}
        >
          <code>{loaded.text ?? ''}</code>
        </pre>
      )
    }

    if (info.category === 'markdown') {
      if (viewMode === 'preview') {
        return (
          <div className='bg-background h-full overflow-y-auto rounded-lg border p-4 sm:p-6'>
            <Markdown>{loaded.text ?? ''}</Markdown>
          </div>
        )
      }
      return (
        <pre
          className={cn(
            'bg-muted/30 h-full overflow-auto rounded-lg border p-4 font-mono text-xs leading-relaxed',
            wrapLines ? 'break-words whitespace-pre-wrap' : 'whitespace-pre'
          )}
        >
          <code>{loaded.text ?? ''}</code>
        </pre>
      )
    }

    return (
      <pre
        className={cn(
          'bg-muted/30 h-full overflow-auto rounded-lg border p-4 font-mono text-xs leading-relaxed',
          wrapLines ? 'break-words whitespace-pre-wrap' : 'whitespace-pre'
        )}
      >
        <code>{formattedCodeText}</code>
      </pre>
    )
  }

  return (
    <Dialog
      open={file !== null}
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
      finalFocus={props.finalFocus}
      title={
        file ? (
          <span className='block truncate pr-6' title={file.filename}>
            {file.filename}
          </span>
        ) : (
          t('File preview')
        )
      }
      description={
        file && info ? (
          <span className='flex flex-wrap items-center gap-2 pt-0.5'>
            <Badge variant='secondary' className='font-mono text-[11px]'>
              {info.label}
            </Badge>
            <span className='tabular-nums'>
              {formatFileSize(file.size, locale)}
            </span>
            {(info.category === 'html' || info.category === 'svg') && (
              <Badge variant='outline' className='gap-1 text-[11px]'>
                <ShieldCheck className='size-3' aria-hidden='true' />
                {t('Sandboxed preview')}
              </Badge>
            )}
          </span>
        ) : undefined
      }
      contentHeight={isCompactModal ? 'auto' : 'min(72dvh, 44rem)'}
      contentClassName={cn(
        isCompactModal ? 'sm:max-w-lg' : 'sm:max-w-4xl',
        'w-[calc(100vw-1.5rem)]'
      )}
      scrollAreaClassName='mx-0 overflow-hidden'
      bodyClassName='flex h-full min-h-0 flex-col gap-3 p-0'
      footer={
        file ? (
          <div className='flex w-full flex-wrap items-center justify-between gap-2'>
            <div className='flex flex-wrap items-center gap-2'>
              {loaded.objectUrl && info?.category === 'pdf' ? (
                <a
                  href={loaded.objectUrl}
                  target='_blank'
                  rel='noopener noreferrer'
                  className={buttonVariants({ variant: 'outline', size: 'sm' })}
                >
                  <ExternalLink data-icon='inline-start' />
                  {t('Open in new tab')}
                </a>
              ) : null}
              {file.url && !file.url.startsWith('blob:') ? (
                <a
                  href={file.url}
                  target='_blank'
                  rel='noopener noreferrer'
                  className={buttonVariants({ variant: 'outline', size: 'sm' })}
                >
                  <Download data-icon='inline-start' />
                  {t('Download')}
                </a>
              ) : null}
            </div>
            <Button
              type='button'
              variant='secondary'
              size='sm'
              onClick={props.onClose}
            >
              {t('Close')}
            </Button>
          </div>
        ) : null
      }
    >
      {showSourceToolbar ? (
        <div className='flex shrink-0 flex-wrap items-center justify-between gap-2'>
          <div className='flex flex-wrap items-center gap-1.5'>
            {hasDualMode ? (
              <>
                <Button
                  type='button'
                  size='sm'
                  variant={viewMode === 'preview' ? 'default' : 'outline'}
                  onClick={() => setViewMode('preview')}
                >
                  <Eye data-icon='inline-start' />
                  {t('Preview')}
                </Button>
                <Button
                  type='button'
                  size='sm'
                  variant={viewMode === 'source' ? 'default' : 'outline'}
                  onClick={() => setViewMode('source')}
                >
                  <Code data-icon='inline-start' />
                  {t('Source')}
                </Button>
              </>
            ) : null}
            {info?.isJson ? (
              <Button
                type='button'
                size='sm'
                variant='outline'
                onClick={() => setPrettyJson((prev) => !prev)}
              >
                {prettyJson ? t('Raw') : t('Format JSON')}
              </Button>
            ) : null}
          </div>

          <div className='flex items-center gap-1.5'>
            {(viewMode === 'source' || info?.category === 'code') && (
              <Button
                type='button'
                size='sm'
                variant={wrapLines ? 'secondary' : 'outline'}
                onClick={() => setWrapLines((prev) => !prev)}
              >
                <WrapText data-icon='inline-start' />
                {t('Wrap lines')}
              </Button>
            )}
            {loaded.text !== undefined ? (
              <CopyButton
                value={
                  info?.category === 'code' ? formattedCodeText : loaded.text
                }
                size='sm'
                variant='outline'
                aria-label={t('Copy content')}
              >
                {t('Copy')}
              </CopyButton>
            ) : null}
          </div>
        </div>
      ) : null}

      <div className='min-h-0 flex-1 overflow-hidden'>
        {renderPreviewBody()}
      </div>
    </Dialog>
  )
}
