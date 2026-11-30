import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

export const personalPath = '/api/filter-exemption'
export const adminPath = '/api/input-audit/self-exemption'

export type Grant = {
  id: number
  reason: string
  minutes: number
  starts_at: number
  expires_at: number
  ended_at: number
  state: string
}
export type AdminGrant = Grant & {
  user_id: number
  template_name: string
  instances: string[]
  end_reason: string
}
export type Ban = {
  user_id: number
  reason: string
  expires_at: number
  created_by: number
}
export type GrantPage<T> = { items: T[]; total: number }
export type GrantStatus = {
  available: boolean
  state: string
  active_id: number
  expires_at: number
  next_at: number
  reset_at: number
  remaining_count: number
  remaining_minutes: number
  max_count: number
  total_minutes: number
  min_minutes: number
  max_minutes: number
}
export type Template = {
  id: string
  name: string
  group: string
  audience: string
  instances: string[]
  period: string
  timezone: string
  max_count: number
  total_minutes: number
  min_minutes: number
  max_minutes: number
  cooldown: number
}
export type Policy = {
  version: number
  enabled: boolean
  templates: Template[]
}

export async function exemptionRequest<T = null>(
  method: 'get' | 'post' | 'put' | 'delete',
  url: string,
  data?: unknown,
  params?: Record<string, unknown>
): Promise<T> {
  const result = await api.request<{
    success: boolean
    data: T
    message?: string
  }>({ method, url, data, params })
  return requireServerSuccess(result.data).data
}
