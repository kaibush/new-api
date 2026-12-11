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
import { useMemo } from 'react'

import { useTheme } from '@/context/theme-provider'
import { getDashboardChartColors } from '@/features/dashboard/lib/charts'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatCompactNumber, formatNumber } from '@/lib/format'

import type { PortraitMetric, PortraitModel, PortraitUsage } from '../types'

export const MODEL_SERIES_LIMIT = 8

export type PortraitModelColors = {
  topModels: readonly string[]
  other: string
  getColor: (model: string) => string
}

type Measures = Pick<PortraitUsage, 'quota' | 'token_used' | 'count'> &
  Partial<Pick<PortraitUsage, 'gross_quota'>>

export function portraitMetricValue(
  usage: Measures,
  metric: PortraitMetric,
  gross = false
): number {
  if (metric === 'requests') return usage.count
  if (metric === 'tokens') return usage.token_used
  return gross ? (usage.gross_quota ?? Math.max(0, usage.quota)) : usage.quota
}

export function formatPortraitMetric(
  value: number,
  metric: PortraitMetric,
  locale: string | undefined,
  compact = false
): string {
  if (metric === 'quota') {
    return formatQuotaWithCurrency(value, {
      locale,
      compact,
      digitsSmall: compact ? 2 : 6,
    })
  }
  return compact
    ? formatCompactNumber(value, locale)
    : formatNumber(value, locale)
}

export function usePortraitModelColors(
  models: readonly PortraitModel[] | undefined
): PortraitModelColors {
  const { resolvedTheme } = useTheme()
  return useMemo(() => {
    const topModels = [...(models ?? [])]
      .sort(
        (a, b) =>
          b.gross_quota - a.gross_quota ||
          b.token_used - a.token_used ||
          a.model_name.localeCompare(b.model_name)
      )
      .slice(0, MODEL_SERIES_LIMIT)
      .map((model) => model.model_name)
    const palette = getDashboardChartColors(MODEL_SERIES_LIMIT)
    const other = resolvedTheme === 'dark' ? '#64748b' : '#94a3b8'
    const colors = new Map(
      topModels.map((model, index) => [model, palette[index] ?? other])
    )
    return { topModels, other, getColor: (model) => colors.get(model) ?? other }
  }, [models, resolvedTheme])
}
