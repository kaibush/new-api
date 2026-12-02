import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { MessageContent } from '@/components/ai-elements/message'
import { AvatarPreview } from '@/components/avatar-preview'
import { DataTableRowActionMenu } from '@/components/data-table'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { DropdownMenuItem } from '@/components/ui/dropdown-menu'
import { toIntlLocale } from '@/i18n/languages'
import { cn } from '@/lib/utils'

import type { ChatAttachment, ChatMessage } from './api'
import { EventCard } from './event-card'
import { FileAttachmentCard } from './file-attachment-card'
import {
  FilePreviewDialog,
  type PreviewableCommunityFile,
} from './file-preview-dialog'
import { ImagePreviewDialog } from './image-preview-dialog'
import { MessageText } from './message-text'
import type { RedPacket } from './red-packet-api'
import { RedPacketCard } from './red-packet-card'

export function ChatMessageBubble(props: {
  message: ChatMessage
  currentUserId?: number
  showDeletedContent?: boolean
  onReply?: (message: ChatMessage) => void
  onRemove?: (message: ChatMessage) => void
  redPacket?: RedPacket
  onOpenRedPacket?: (id: number) => void
  onOpenEvent?: (id: number) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const message = props.message
  const [previewIndex, setPreviewIndex] = useState<number | null>(null)
  const [previewFile, setPreviewFile] =
    useState<PreviewableCommunityFile | null>(null)
  const triggerRefs = useRef<(HTMLButtonElement | null)[]>([])
  const fileTriggerRef = useRef<HTMLButtonElement | null>(null)
  const lastPreviewIndex = useRef<number | null>(null)
  let messageImages: ChatAttachment[] = []
  if (message.kind === 'image' || message.kind === 'sticker') {
    if (message.attachments?.length) {
      messageImages = message.attachments
    } else if (message.url) {
      messageImages = [
        {
          url: message.url,
          filename: message.filename,
          size: message.size,
        },
      ]
    }
  }
  let replyText = t('Referenced message is unavailable')
  if (message.reply) {
    replyText = message.reply.text || message.reply.filename
    if (message.reply.deleted && !props.showDeletedContent) {
      replyText = t('Message deleted')
    }
  }
  return (
    <article
      id={`message-${message.id}`}
      tabIndex={-1}
      aria-busy={message.sending || undefined}
      className={cn(
        'group group/message flex items-start gap-3 rounded-lg focus-visible:outline-2 focus-visible:outline-primary',
        {
          'flex-row-reverse is-user': message.user_id === props.currentUserId,
          'is-assistant': message.user_id !== props.currentUserId,
        }
      )}
    >
      <AvatarPreview
        src={message.avatar}
        name={message.name}
        className='size-9'
      />
      <div
        className={cn('flex min-w-0 max-w-[min(80%,42rem)] flex-col gap-1', {
          'items-end': message.user_id === props.currentUserId,
          'items-start': message.user_id !== props.currentUserId,
        })}
      >
        <div
          className={cn(
            'flex max-w-full flex-wrap items-baseline gap-x-2 gap-y-0.5',
            {
              'justify-end': message.user_id === props.currentUserId,
            }
          )}
        >
          <span className='max-w-full min-w-0 font-medium break-words'>
            {message.name}
          </span>
          {message.deleted && props.showDeletedContent && (
            <Badge variant='outline'>{t('Message deleted')}</Badge>
          )}
          {message.cleared && props.showDeletedContent && (
            <Badge variant='outline'>{t('Cleared from chat')}</Badge>
          )}
          {message.is_bot && <Badge variant='secondary'>{t('Bot')}</Badge>}
          <time
            className='text-muted-foreground max-w-full shrink-0 text-xs break-words'
            dateTime={new Date(message.created_at * 1000).toISOString()}
          >
            {new Date(message.created_at * 1000).toLocaleString(locale)}
          </time>
        </div>
        <MessageContent
          variant='contained'
          className={cn(
            'min-w-0 max-w-full rounded-2xl border px-3.5 py-2.5 leading-relaxed shadow-xs group-[.is-user]:bg-primary/10 group-[.is-user]:text-foreground group-[.is-assistant]:bg-muted/50',
            {
              'items-end rounded-tr-sm border-primary/10':
                message.user_id === props.currentUserId,
              'items-start rounded-tl-sm border-border/60':
                message.user_id !== props.currentUserId,
              'w-72 p-0 border-0':
                (message.kind === 'red_packet' || message.kind === 'event') &&
                !message.deleted,
            }
          )}
        >
          {message.reply_to_id &&
            (!message.deleted || props.showDeletedContent) && (
              <blockquote className='border-primary bg-muted max-w-full border-l-2 p-2 text-sm'>
                <p className='font-medium'>
                  {message.reply?.name || t('Reply')}
                </p>
                <p className='line-clamp-2 break-words'>
                  <MessageText
                    text={replyText}
                    currentUserId={props.currentUserId}
                  />
                </p>
              </blockquote>
            )}
          {message.deleted && !props.showDeletedContent ? (
            <p className='text-muted-foreground italic'>
              {t('Message deleted')}
            </p>
          ) : (
            <>
              {message.deleted &&
                !message.text &&
                !message.url &&
                !message.attachments?.length && (
                  <p className='text-muted-foreground italic'>
                    {t('Original content is no longer available')}
                  </p>
                )}
              {message.kind === 'red_packet' && props.onOpenRedPacket && (
                <RedPacketCard
                  id={message.id}
                  greeting={message.text}
                  packet={props.redPacket}
                  onOpen={props.onOpenRedPacket}
                />
              )}
              {message.kind === 'event' && props.onOpenEvent && (
                <EventCard
                  id={message.id}
                  title={message.text}
                  event={message.event}
                  onOpen={props.onOpenEvent}
                />
              )}
              {message.text &&
                (message.kind !== 'event' || !props.onOpenEvent) &&
                (message.kind !== 'red_packet' || !props.onOpenRedPacket) && (
                  <p className='max-w-full text-left break-words whitespace-pre-wrap'>
                    <MessageText
                      text={message.text}
                      currentUserId={props.currentUserId}
                    />
                  </p>
                )}
              {messageImages.length === 1 && (
                <Button
                  ref={(el) => {
                    triggerRefs.current[0] = el
                  }}
                  type='button'
                  variant='ghost'
                  className='h-auto max-w-full cursor-zoom-in p-0'
                  aria-label={messageImages[0].filename || t('Image Preview')}
                  onClick={() => {
                    lastPreviewIndex.current = 0
                    setPreviewIndex(0)
                  }}
                >
                  <img
                    src={messageImages[0].url}
                    alt={messageImages[0].filename || t('Image Preview')}
                    loading='lazy'
                    className={
                      message.kind === 'sticker'
                        ? 'max-h-40 max-w-[min(10rem,100%)] rounded-md object-contain'
                        : 'max-h-64 max-w-full rounded-md object-contain'
                    }
                  />
                </Button>
              )}
              {messageImages.length > 1 && (
                <div
                  className={cn(
                    'grid max-w-full gap-1.5',
                    messageImages.length === 2 || messageImages.length === 4
                      ? 'grid-cols-[repeat(2,minmax(0,8rem))]'
                      : 'grid-cols-[repeat(3,minmax(0,7rem))]'
                  )}
                >
                  {messageImages.map((item, index) => (
                    <Button
                      key={item.url}
                      ref={(el) => {
                        triggerRefs.current[index] = el
                      }}
                      type='button'
                      variant='ghost'
                      className='border-border/50 bg-muted/40 aspect-square h-auto w-full cursor-zoom-in overflow-hidden rounded-md border p-0'
                      aria-label={item.filename || t('Image Preview')}
                      onClick={() => {
                        lastPreviewIndex.current = index
                        setPreviewIndex(index)
                      }}
                    >
                      <img
                        src={item.url}
                        alt={item.filename || t('Image Preview')}
                        loading='lazy'
                        className='size-full object-cover'
                      />
                    </Button>
                  ))}
                </div>
              )}
              {messageImages.length > 0 && (
                <ImagePreviewDialog
                  images={messageImages}
                  index={previewIndex}
                  onClose={() => setPreviewIndex(null)}
                  onIndexChange={(nextIndex) => {
                    lastPreviewIndex.current = nextIndex
                    setPreviewIndex(nextIndex)
                  }}
                  finalFocus={() =>
                    (lastPreviewIndex.current !== null
                      ? triggerRefs.current[lastPreviewIndex.current]
                      : null) ?? true
                  }
                />
              )}
              {message.url && message.kind === 'file' && (
                <>
                  <FileAttachmentCard
                    filename={message.filename}
                    url={message.url}
                    size={message.size}
                    locale={locale}
                    triggerRef={fileTriggerRef}
                    onPreview={() =>
                      setPreviewFile({
                        messageId: message.id > 0 ? message.id : undefined,
                        url: message.url,
                        filename: message.filename,
                        size: message.size,
                      })
                    }
                  />
                  <FilePreviewDialog
                    file={previewFile}
                    onClose={() => setPreviewFile(null)}
                    finalFocus={() => fileTriggerRef.current ?? true}
                  />
                </>
              )}
            </>
          )}
        </MessageContent>
        {message.sending && (
          <span role='status'>
            <LoadingState inline size='sm' message={t('Sending...')} />
          </span>
        )}
        {(props.onReply || props.onRemove) &&
          !message.deleted &&
          !message.sending && (
            <div
              data-message-actions
              className='text-muted-foreground flex h-6 items-center gap-1'
            >
              <DataTableRowActionMenu
                ariaLabel={t('More actions')}
                triggerSize='icon-xs'
                contentClassName='w-36'
              >
                {props.onReply && (
                  <DropdownMenuItem onClick={() => props.onReply?.(message)}>
                    {t('Reply')}
                  </DropdownMenuItem>
                )}
                {props.onRemove && (
                  <DropdownMenuItem
                    variant='destructive'
                    onClick={() => props.onRemove?.(message)}
                  >
                    {t('Delete')}
                  </DropdownMenuItem>
                )}
              </DataTableRowActionMenu>
            </div>
          )}
      </div>
    </article>
  )
}
