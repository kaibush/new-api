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
import { t } from 'i18next'

import type { ApiResponse } from '@/features/profile/types'
import { api } from '@/lib/api'
import {
  createServerError,
  requireServerSuccess,
} from '@/lib/server-error-message'

export interface InputAudit {
  id: number
  user_id: number
  username: string
  created_at: number
  token_id: number
  model: string
  request_id: string
  route: string
  ip: string
  content: string
  input_hash?: string
  evidence_state?: string
  content_hash: string
  content_chars: number
  truncated: boolean
  turn_key?: string
  turn_item?: number
  thread_id?: number
  item_count?: number
  new_items?: number
  request_count?: number
  first_at?: number
  last_at?: number
  // Tool calls and the latest assistant message until the next user message.
  activity?: {
    tool_calls: number
    tools: string[]
    reply: string
    more: boolean
  }
}

export interface InputAuditSettings {
  enabled: boolean
  retention_days: number
  max_records: number
  max_chars: number
  evidence_enabled?: boolean
  evidence_max_chars?: number
  evidence_max_records?: number
  evidence_max_bytes?: number
  case_retention_days?: number
  match_max_chars?: number
  match_max_records?: number
  match_max_bytes?: number
}

export interface InputAuditStatus {
  match_pending?: number
  match_dropped?: number
  match_write_failures?: number
  settings: InputAuditSettings
  pending: number
  dropped: number
  write_failures: number
  evidence_pending?: number
  evidence_dropped?: number
  evidence_write_failures?: number
}

export interface InputAuditFilters {
  p: number
  page_size: number
  user_id?: number
  request_id?: string
  keyword?: string
  start_timestamp?: number
  end_timestamp?: number
}

export interface InputAuditAllowlistEntry {
  id: string
  user_id: number
  instances: string[]
  reason: string
  expires_at: number
  created_at?: number
  created_by?: number
  updated_at?: number
  updated_by?: number
}

export interface InputAuditAllowlist {
  version: number
  entries: InputAuditAllowlistEntry[]
}

export async function getInputAuditAllowlist(): Promise<InputAuditAllowlist> {
  const response = await api.get<ApiResponse<InputAuditAllowlist>>(
    '/api/input-audit/allowlist'
  )
  return requireAuditData(response.data)
}

export async function updateInputAuditAllowlist(
  policy: InputAuditAllowlist
): Promise<InputAuditAllowlist> {
  const response = await api.put<ApiResponse<InputAuditAllowlist>>(
    '/api/input-audit/allowlist',
    policy
  )
  return requireAuditData(response.data)
}

function requireAuditData<T>(response: ApiResponse<T>): T {
  requireServerSuccess(response)
  if (!response.data) {
    throw createServerError(response, t('Failed to load audit records'))
  }
  return response.data
}

export interface InputAuditEvidenceDocument {
  version?: number
  previous_response_id?: string
  source: string
  scope: string
  messages: {
    index?: number
    role: string
    text: string
    kind?: string
    path?: string
    call_id?: string
    name?: string
    original_chars?: number
    original_hash?: string
    truncated?: boolean
  }[]
  truncated: boolean
  context_missing: boolean
  omitted: string[]
}

export interface InputAuditEvidenceResponse {
  reason?: string
  available: boolean
  complete: boolean
  document?: InputAuditEvidenceDocument
  evidence?: {
    id: number
    document_hash: string
    created_at: number
    request_id: string
  }
}

export interface InputAuditCase {
  id: number
  audit_id: number
  user_id: number
  request_id: string
  created_at: number
  created_by: number
  expires_at: number
  updated_at: number
  version: number
  status: string
  category: string
  reason: string
}

export interface InputAuditEvidenceReference {
  message_index: number
  quote: string
  start?: number
  end?: number
}

export interface InputAuditCaseDetail {
  reviewable?: boolean
  case: InputAuditCase
  complete: boolean
  snapshot: {
    audit: InputAudit
    evidence_id: number
    document_hash: string
    document: InputAuditEvidenceDocument
    allowlist: InputAuditAllowlist
    self_exemption?: {
      id: number
      reason: string
      template_name: string
      starts_at: number
      expires_at: number
    }
  }
  decisions: {
    id: number
    created_at: number
    created_by: number
    version: number
    status: string
    category: string
    reason: string
    references: InputAuditEvidenceReference[]
  }[]
}

export interface InputAuditTranscriptItem {
  seq: number
  role: string
  kind: string
  name?: string
  call_id?: string
  text: string
  original_chars: number
  media?: number
  truncated?: boolean
  unavailable?: boolean
  created_at?: number
}

export interface InputAuditTranscript {
  request: InputAudit
  reason?: string
  turn_seq: number
  turn_requests: InputAudit[]
  turn_request_count: number
  outline: { seq: number; text: string; requests: number; created_at: number }[]
  source: 'thread' | 'legacy' | 'preview'
  thread?: {
    id: number
    item_count: number
    parent_id: number
    truncated: boolean
    context_missing: boolean
    tools: string[]
    request_count: number
    first_at: number
    last_at: number
  }
  context_missing?: boolean
  offset: number
  total: number
  items: InputAuditTranscriptItem[]
  request_range: { start: number; end: number }
}

export async function getInputAuditTranscript(
  auditID: number,
  window: { offset?: number; limit?: number }
): Promise<InputAuditTranscript> {
  const response = await api.get<ApiResponse<InputAuditTranscript>>(
    `/api/input-audit/${auditID}/transcript`,
    { params: window }
  )
  return requireAuditData(response.data)
}

// Matching items of the request's whole conversation, not only loaded ones.
export async function searchInputAuditTranscript(
  auditID: number,
  query: string
): Promise<{ seqs: number[]; more: boolean }> {
  const response = await api.get<
    ApiResponse<{ seqs: number[]; more: boolean }>
  >(`/api/input-audit/${auditID}/transcript/search`, { params: { q: query } })
  return requireAuditData(response.data)
}

export async function getInputAuditCases(params: {
  p?: number
  page_size?: number
  audit_id?: number
  // Cases of any request issued for the same user message.
  turn_of?: number
  user_id?: number
  status?: string
}): Promise<{ items: InputAuditCase[]; total: number }> {
  const response = await api.get<
    ApiResponse<{ items: InputAuditCase[]; total: number }>
  >('/api/input-audit/cases', { params })
  return requireAuditData(response.data)
}

export async function getInputAuditCase(
  id: number
): Promise<InputAuditCaseDetail> {
  const response = await api.get<ApiResponse<InputAuditCaseDetail>>(
    `/api/input-audit/cases/${id}`
  )
  return requireAuditData(response.data)
}

export async function createInputAuditCase(request: {
  audit_id: number
  reason: string
}): Promise<InputAuditCase> {
  const response = await api.post<ApiResponse<InputAuditCase>>(
    '/api/input-audit/cases',
    request
  )
  return requireAuditData(response.data)
}

export async function decideInputAuditCase(
  id: number,
  request: {
    version: number
    status: string
    category: string
    reason: string
    references: InputAuditEvidenceReference[]
  }
): Promise<void> {
  const response = await api.post<ApiResponse<never>>(
    `/api/input-audit/cases/${id}/decisions`,
    request
  )
  requireServerSuccess(response.data)
}

export async function getInputAuditAllowlistHistory(): Promise<
  { created_at: number; policy: InputAuditAllowlist }[]
> {
  const response = await api.get<
    ApiResponse<{ created_at: number; policy: InputAuditAllowlist }[]>
  >('/api/input-audit/allowlist/history')
  return requireAuditData(response.data)
}

export async function exportInputAuditLabels(p: number): Promise<{
  items: unknown[]
  total_cases: number
  page: number
  page_size: number
}> {
  const response = await api.get<
    ApiResponse<{
      items: unknown[]
      total_cases: number
      page: number
      page_size: number
    }>
  >('/api/input-audit/cases/export', { params: { p, page_size: 100 } })
  return requireAuditData(response.data)
}

export async function getInputAudits(
  params: InputAuditFilters
): Promise<{ items: InputAudit[]; total: number }> {
  const response = await api.get<
    ApiResponse<{ items: InputAudit[]; total: number }>
  >('/api/input-audit', { params })
  if (!response.data.success || !response.data.data) {
    throw createServerError(response.data, t('Failed to load audit records'))
  }
  return response.data.data
}

export async function getInputAuditStatus(): Promise<InputAuditStatus> {
  const response = await api.get<ApiResponse<InputAuditStatus>>(
    '/api/input-audit/status'
  )
  if (!response.data.success || !response.data.data) {
    throw createServerError(response.data, t('Failed to load audit records'))
  }
  return response.data.data
}

export async function updateInputAuditSettings(
  settings: InputAuditSettings
): Promise<ApiResponse> {
  const response = await api.put<ApiResponse>(
    '/api/input-audit/settings',
    settings
  )
  return requireServerSuccess(response.data)
}

export interface InputAuditTurnRef {
  user_id: number
  turn_key: string
}

export type InputAuditDeletion = {
  ids?: number[]
  turns?: InputAuditTurnRef[]
  all?: boolean
} & Partial<InputAuditFilters>

export async function deleteInputAudits(values: InputAuditDeletion) {
  const response = await api.delete<ApiResponse>('/api/input-audit', {
    data: values,
  })
  requireServerSuccess(response.data)
}
