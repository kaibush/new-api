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
import z from 'zod'

const presets = [
  'today',
  '24h',
  'yesterday',
  '7d',
  'this_week',
  '30d',
  'this_month',
  'last_month',
  'custom',
] as const
const granularities = ['hour', 'day', 'week', 'month'] as const
const metrics = ['quota', 'tokens', 'requests'] as const

export type PortraitPreset = (typeof presets)[number]
export type PortraitGranularity = (typeof granularities)[number]
export type PortraitMetric = (typeof metrics)[number]

const positiveInteger = z.number().int().positive().optional().catch(undefined)

export const portraitSearchSchema = z.object({
  userId: positiveInteger,
  preset: z.enum(presets).optional().catch(undefined),
  start: positiveInteger,
  end: positiveInteger,
  granularity: z.enum(granularities).optional().catch(undefined),
  metric: z.enum(metrics).optional().catch(undefined),
  model: z.string().min(1).max(256).optional().catch(undefined),
})

export type PortraitSearch = z.infer<typeof portraitSearchSchema>

export type PortraitRange = {
  start_timestamp: number
  end_timestamp: number
  prev_start_timestamp?: number
  prev_end_timestamp?: number
  granularity: PortraitGranularity
  preset: PortraitPreset
  tz: string
  compare: boolean
}

export type PortraitCandidate = {
  id: number
  username: string
  display_name: string
  quota: number
  wallet_quota: number
}

export type PortraitSummary = {
  user: {
    id: number
    username: string
    display_name: string
    status: number
    role: number
    group: string
    email_masked?: string
    remark?: string
    created_at?: number
    last_login_at?: number
    last_active_at?: number
    bindings?: string[]
  }
  balance: {
    total_available_quota: number
    wallet_quota: number
    subscription_quota: number
    unlimited_subscription: boolean
    active_subscriptions: number
    subscription_nearest_expire_at?: number
    subscription_nearest_reset_at?: number
    checkin_quota: number
    checkin_nearest_expire_at?: number
    aff_quota: number
    lifetime_used_quota: number
    lifetime_request_count: number
    avg_daily_quota_7d: number
    estimated_runway_days?: number | null
  }
}

export type PortraitUsage = {
  quota: number
  gross_quota: number
  refund_quota: number
  token_used: number
  prompt_tokens: number
  completion_tokens: number
  unsplit_tokens: number
  count: number
}

export type PortraitModel = PortraitUsage & {
  model_name: string
  quota_share: number
  token_share: number
  last_used_at?: number
}

export type PortraitFlow = PortraitUsage & {
  node_name?: string
  token_id: number
  token_name: string
  use_group: string
  model_name: string
  channel_id: number
  channel_name: string
}

export type PortraitFunding = {
  wallet_quota: number
  subscription_quota: number
  checkin_quota: number
  unclassified_quota: number
  history_complete: boolean
  coverage_since?: number
}

export type PortraitAnalytics = {
  meta: {
    start_timestamp: number
    end_timestamp: number
    effective_start_timestamp: number
    effective_end_timestamp: number
    prev_start_timestamp?: number
    prev_end_timestamp?: number
    granularity: PortraitGranularity
    timezone: string
    resolution_seconds: number
    approximate: boolean
    includes_realtime_cache: boolean
    buckets: number[]
    prev_buckets: number[]
  }
  kpis: {
    quota: number
    gross_quota: number
    refund_quota: number
    prev_quota?: number
    total_tokens: number
    prev_total_tokens?: number
    prompt_tokens: number
    completion_tokens: number
    unsplit_tokens: number
    request_count: number
    prev_request_count?: number
    distinct_models: number
    active_buckets: number
    total_buckets: number
    funding_source?: PortraitFunding
  }
  tags: string[]
  series_by_model: (PortraitUsage & { bucket: number; model_name: string })[]
  prev_totals_by_bucket: (Pick<
    PortraitUsage,
    'quota' | 'token_used' | 'count'
  > & { bucket_index: number })[]
  models: PortraitModel[]
  tokens_breakdown: (Pick<
    PortraitFlow,
    'token_id' | 'token_name' | 'quota' | 'gross_quota' | 'count' | 'token_used'
  > & { quota_share: number; deleted?: boolean })[]
  flows: PortraitFlow[]
  weekday_hour_heatmap: (Pick<
    PortraitUsage,
    'quota' | 'token_used' | 'count'
  > & { weekday: number; hour: number })[]
}
