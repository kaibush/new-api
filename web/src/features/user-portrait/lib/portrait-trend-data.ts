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
import type { PortraitAnalytics, PortraitMetric } from '../types'
import { portraitMetricValue } from './portrait-chart-data'

const OTHER_MODELS = 'other'

type TrendValue = {
  bucket: number
  series: string
  value: number
}

type Series = {
  id: string
  label: string
  color: string
}

export type TrendData = {
  values: TrendValue[]
  series: Series[]
}

export function modelTrend(
  data: PortraitAnalytics,
  metric: PortraitMetric,
  series: Array<Omit<Series, 'id'> & { model: string }>,
  other: Omit<Series, 'id'>,
  selectedModel: string | undefined
): TrendData {
  const seriesByModel = new Map(
    series.map((item) => [item.model, { ...item, id: `model:${item.model}` }])
  )
  const totalsByBucket = new Map<number, Map<string, number>>()
  let includesOther = false

  for (const row of data.series_by_model) {
    if (selectedModel !== undefined && row.model_name !== selectedModel) {
      continue
    }
    const value = portraitMetricValue(row, metric)
    const id = seriesByModel.get(row.model_name)?.id ?? OTHER_MODELS
    if (id === OTHER_MODELS && value !== 0) includesOther = true
    const totals = totalsByBucket.get(row.bucket) ?? new Map<string, number>()
    totals.set(id, (totals.get(id) ?? 0) + value)
    totalsByBucket.set(row.bucket, totals)
  }

  const activeSeries = [...seriesByModel.values()]
  if (includesOther) {
    activeSeries.push({ ...other, id: OTHER_MODELS, model: '' })
  }
  return {
    series: activeSeries,
    values: data.meta.buckets.flatMap((bucket) =>
      activeSeries.map((item) => ({
        bucket,
        series: item.id,
        value: totalsByBucket.get(bucket)?.get(item.id) ?? 0,
      }))
    ),
  }
}

export function tokenTrend(
  data: PortraitAnalytics,
  selectedModel: string | undefined,
  promptLabel: string,
  completionLabel: string,
  unsplitLabel: string,
  otherColor: string
): TrendData {
  const totalsByBucket = new Map<
    number,
    { prompt: number; completion: number; unsplit: number }
  >()
  let includesUnsplit = false
  for (const row of data.series_by_model) {
    if (selectedModel !== undefined && row.model_name !== selectedModel) {
      continue
    }
    const totals = totalsByBucket.get(row.bucket) ?? {
      prompt: 0,
      completion: 0,
      unsplit: 0,
    }
    totals.prompt += row.prompt_tokens
    totals.completion += row.completion_tokens
    totals.unsplit += row.unsplit_tokens
    includesUnsplit ||= row.unsplit_tokens > 0
    totalsByBucket.set(row.bucket, totals)
  }

  const series = [
    { id: 'prompt', label: promptLabel, color: '#1664ff' },
    { id: 'completion', label: completionLabel, color: '#0d9488' },
  ] as const
  const activeSeries: Array<
    Series & { id: 'prompt' | 'completion' | 'unsplit' }
  > = [...series]
  if (includesUnsplit) {
    activeSeries.push({ id: 'unsplit', label: unsplitLabel, color: otherColor })
  }
  return {
    series: activeSeries,
    values: data.meta.buckets.flatMap((bucket) =>
      activeSeries.map((item) => ({
        bucket,
        series: item.id,
        value: totalsByBucket.get(bucket)?.[item.id] ?? 0,
      }))
    ),
  }
}

export function comparisonTrend(
  data: PortraitAnalytics,
  metric: PortraitMetric
): {
  current: Array<Omit<TrendValue, 'series'>>
  previous: Array<Omit<TrendValue, 'series'>>
} {
  const currentByBucket = new Map<number, number>()
  for (const row of data.series_by_model) {
    currentByBucket.set(
      row.bucket,
      (currentByBucket.get(row.bucket) ?? 0) + portraitMetricValue(row, metric)
    )
  }
  const previousByIndex = new Map(
    data.prev_totals_by_bucket.map((row) => [
      row.bucket_index,
      portraitMetricValue(row, metric),
    ])
  )
  return {
    current: data.meta.buckets.map((bucket) => ({
      bucket,
      value: currentByBucket.get(bucket) ?? 0,
    })),
    previous: data.meta.buckets
      .slice(0, data.meta.prev_buckets.length)
      .map((bucket, index) => ({
        bucket,
        value: previousByIndex.get(index) ?? 0,
      })),
  }
}
