import type { FrontendRelease } from '@/features/frontend-release/store'
import { api } from '@/lib/api'
import { authResult } from '@/lib/secure-verification'
import { requireServerSuccess } from '@/lib/server-error-message'

import type { CommunityEvent } from './event-api'

export type ChatAttachment = {
  url: string
  filename: string
  size: number
}

export type ChatMessage = {
  event?: CommunityEvent
  cleared?: boolean
  client_id?: string
  is_bot?: boolean
  sending?: boolean
  expires_at?: number
  reply_to_id?: number
  reply?: {
    id: number
    name: string
    text: string
    filename: string
    deleted: boolean
    expires_at?: number
  }
  id: number
  user_id: number
  name: string
  avatar: string
  text: string
  kind: 'text' | 'image' | 'sticker' | 'file' | 'red_packet' | 'event'
  url: string
  filename: string
  size: number
  attachments?: ChatAttachment[]
  created_at: number
  deleted: boolean
}
export type ChatMember = { user_id: number; name: string; avatar: string }
export type ChatStatus = {
  frontend_release?: FrontendRelease
  name: string
  enabled: boolean
  bot_enabled: boolean
  bot_name: string
  history_days: number
  red_packet_retention_minutes?: number
  max_image_size_mb?: number
  max_file_size_mb?: number
}
export type ChatSettings = ChatStatus & {
  bot_reply: string
  app_id: string
  template_id: string
  receiver: string
  app_secret: string
  callback_token: string
}
export async function getChatStatus() {
  const res = await api.get<{ success: boolean; data: ChatStatus }>(
    '/api/community/status'
  )
  return requireServerSuccess(res.data).data
}
export async function getChatSettings() {
  const res = await api.get<{
    success: boolean
    data: ChatSettings
    has_secret: boolean
    has_callback_token: boolean
  }>('/api/option/community')
  return requireServerSuccess(res.data)
}
export async function saveChatSettings(values: ChatSettings) {
  return requireServerSuccess(
    (await api.put('/api/option/community', values)).data
  )
}
export async function getChatCredentials(proof: string, signal: AbortSignal) {
  return authResult<Pick<ChatSettings, 'app_secret' | 'callback_token'>>(
    api.post('/api/option/community/credentials', undefined, {
      headers: { 'X-Security-Proof': proof },
      singleUseAuthorization: true,
      signal,
    })
  )
}
export async function testChatWeChat() {
  return requireServerSuccess(
    (await api.post('/api/option/community/wechat/test')).data
  )
}
export type ChatSendResult = {
  success: boolean
  data: ChatMessage
}
export async function sendChatMessage(
  text: string,
  replyToId?: number,
  clientId?: string
) {
  return requireServerSuccess(
    (
      await api.post<ChatSendResult>('/api/community/messages', {
        text,
        ...(clientId ? { client_id: clientId } : {}),
        ...(replyToId ? { reply_to_id: replyToId } : {}),
      })
    ).data
  )
}
export async function uploadChatFile(
  files: File | File[],
  kind: string,
  text = '',
  replyToId?: number,
  clientId?: string
) {
  const data = new FormData()
  const list = Array.isArray(files) ? files : [files]
  for (const file of list) {
    data.append('file', file)
  }
  data.append('kind', kind)
  data.append('text', text)
  if (replyToId) data.append('reply_to_id', String(replyToId))
  if (clientId) data.append('client_id', clientId)
  return requireServerSuccess(
    (await api.post<ChatSendResult>('/api/community/attachments', data)).data
  )
}

export type BotFeedback = {
  id: number
  message_id: number
  reply_id: number
  user_id: number
  name: string
  text: string
  filename: string
  bot_name: string
  reply_text: string
  created_at: number
}

export async function getBotFeedback(page: number, pageSize: number) {
  const res = await api.get<{
    success: boolean
    data: { items: BotFeedback[]; total: number }
  }>('/api/community/bot-feedback', {
    params: { page, page_size: pageSize },
  })
  return requireServerSuccess(res.data).data
}
export async function deleteChatMessage(id: number) {
  return requireServerSuccess(
    (await api.delete(`/api/community/messages/${id}`)).data
  )
}

export type ChatHistory = {
  cleared_through_id?: number
  items: ChatMessage[]
  has_more: boolean
  day_start: number
  day_end: number
  deleted_ids: number[]
  history_days?: number
}

export async function getChatHistory(beforeId = 0, archive = false) {
  const res = await api.get<{ success: boolean; data: ChatHistory }>(
    archive ? '/api/community/history' : '/api/community/messages',
    { params: { before_id: beforeId, limit: 50 } }
  )
  return requireServerSuccess(res.data).data
}

export async function clearChatMessages() {
  const res = await api.post<{
    success: boolean
    data: { cleared_through_id: number; message_count: number }
  }>('/api/community/messages/clear', { confirm: true })
  return requireServerSuccess(res.data).data
}

export async function fetchCommunityFilePreview(
  messageId: number,
  options?: {
    signal?: AbortSignal
    onProgress?: (percent: number) => void
  }
): Promise<ArrayBuffer> {
  const res = await api.get<ArrayBuffer>(
    `/api/community/messages/${messageId}/preview`,
    {
      responseType: 'arraybuffer',
      signal: options?.signal,
      skipErrorHandler: true,
      disableDuplicate: true,
      onDownloadProgress: (event: { loaded: number; total?: number }) => {
        if (!options?.onProgress || !event.total || event.total <= 0) return
        const percent = Math.min(
          100,
          Math.max(0, Math.round((event.loaded / event.total) * 100))
        )
        options.onProgress(percent)
      },
    } as Record<string, unknown>
  )
  return res.data
}
