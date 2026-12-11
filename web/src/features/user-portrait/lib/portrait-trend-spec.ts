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
import type { ISpec } from '@visactor/vchart'

import type { PortraitGranularity } from '../types'
import type { TrendData } from './portrait-trend-data'

export type TrendChartType = 'bar' | 'area'

type TrendSpecOptions = {
  type: TrendChartType
  buckets: number[]
  radius: number
  formatAxisValue: (value: number) => string
  formatTooltipValue: (value: number) => string
  formatTime: (bucket: number, tooltip?: boolean) => string
}

const areaStyle = {
  line: { style: { curveType: 'monotone' as const, lineWidth: 1.5 } },
  area: { style: { curveType: 'monotone' as const, fillOpacity: 0.28 } },
  point: { visible: false },
}

export function trendTimeFormatter(
  granularity: PortraitGranularity,
  timezone: string,
  locale: string | undefined
) {
  const options: Intl.DateTimeFormatOptions = { timeZone: timezone }
  const shortOptions: Intl.DateTimeFormatOptions = {
    month: 'short',
    day: 'numeric',
  }
  if (granularity === 'hour') {
    Object.assign(shortOptions, {
      hour: '2-digit',
      minute: '2-digit',
      hourCycle: 'h23',
    })
  } else if (granularity === 'month') {
    delete shortOptions.day
    shortOptions.year = 'numeric'
  }
  const axis = new Intl.DateTimeFormat(locale, { ...options, ...shortOptions })
  const tooltip = new Intl.DateTimeFormat(locale, {
    ...options,
    ...shortOptions,
    year: 'numeric',
    ...(granularity === 'hour' ? { timeZoneName: 'shortOffset' } : {}),
  })
  return (bucket: number, detail = false) =>
    (detail ? tooltip : axis).format(bucket * 1000)
}

function trendAxes(
  options: TrendSpecOptions
): NonNullable<Extract<ISpec, { type: 'bar' }>['axes']> {
  return [
    {
      orient: 'bottom',
      type: 'band',
      domain: options.buckets,
      paddingInner: 0.24,
      label: {
        autoHide: true,
        formatMethod: (value) => options.formatTime(Number(value)),
      },
      tick: { visible: false },
      domainLine: { visible: false },
    },
    {
      orient: 'left',
      type: 'linear',
      zero: true,
      label: {
        formatMethod: (value) => options.formatAxisValue(Number(value)),
      },
      grid: { visible: true, style: { lineDash: [3, 4] } },
      domainLine: { visible: false },
    },
  ]
}

export function stackedTrendSpec(
  trend: TrendData,
  options: TrendSpecOptions & {
    totalLabel: string
    ratioLabel?: string
    formatRatio: (value: number) => string
  }
): ISpec {
  const names = new Map(trend.series.map((item) => [item.id, item.label]))
  const seriesLabel = (id: unknown) => names.get(String(id)) ?? String(id ?? '')
  const labels = (datum?: Record<string, unknown>) => seriesLabel(datum?.series)
  return {
    type: options.type,
    data: [{ id: 'trend', values: trend.values }],
    animation: options.buckets.length <= 72,
    xField: 'bucket',
    yField: 'value',
    seriesField: 'series',
    stack: true,
    barMaxWidth: 34,
    bar: { style: { stackCornerRadius: options.radius } },
    ...areaStyle,
    color: {
      type: 'ordinal',
      domain: trend.series.map((item) => item.id),
      range: trend.series.map((item) => item.color),
    },
    axes: trendAxes(options),
    padding: { top: 12, right: 12, bottom: 0, left: 0 },
    legends: {
      visible: trend.series.length > 1,
      orient: 'bottom',
      maxRow: 2,
      select: false,
      item: {
        label: { formatMethod: seriesLabel },
      },
    },
    tooltip: {
      activeType: ['dimension', 'mark'],
      mark: {
        title: {
          value: (datum) => options.formatTime(Number(datum?.bucket), true),
        },
        content: [
          {
            key: labels,
            value: (datum) => options.formatTooltipValue(Number(datum?.value)),
          },
        ],
      },
      dimension: {
        title: {
          value: (datum) => options.formatTime(Number(datum?.bucket), true),
        },
        content: [{ key: labels, value: (datum) => String(datum?.value ?? 0) }],
        updateContent: (items) => {
          const active = (items ?? []).filter(
            (item) => Number(item.value) !== 0
          )
          const total = active.reduce(
            (sum, item) => sum + Number(item.value),
            0
          )
          const lines = active
            .sort(
              (a, b) => Math.abs(Number(b.value)) - Math.abs(Number(a.value))
            )
            .map((item) => ({
              ...item,
              value: options.formatTooltipValue(Number(item.value)),
            }))
          const prompt = Number(
            active.find((line) => line.datum?.series === 'prompt')?.value ?? 0
          )
          const completion = Number(
            active.find((line) => line.datum?.series === 'completion')?.value ??
              0
          )
          const splitTotal = prompt + completion
          if (options.ratioLabel && splitTotal > 0) {
            lines.push({
              key: options.ratioLabel,
              value: `${options.formatRatio(prompt / splitTotal)} / ${options.formatRatio(completion / splitTotal)}`,
              hasShape: false,
            })
          }
          return [
            {
              key: options.totalLabel,
              value: options.formatTooltipValue(total),
              hasShape: false,
            },
            ...lines,
          ]
        },
      },
    },
  } as ISpec
}

export function comparisonTrendSpec(
  data: ReturnType<typeof import('./portrait-trend-data').comparisonTrend>,
  options: TrendSpecOptions,
  currentLabel: string,
  previousLabel: string,
  previousBuckets: number[]
): ISpec {
  const currentColor = '#1664ff'
  const previousColor = '#a76ec8'
  const animation = options.buckets.length <= 72
  const previousByBucket = new Map(
    options.buckets.map((bucket, index) => [bucket, previousBuckets[index]])
  )
  const tooltipValue = (datum?: Record<string, unknown>) =>
    options.formatTooltipValue(Number(datum?.value))
  return {
    type: 'common',
    data: [
      {
        id: 'current',
        values: data.current.map((row) => ({ ...row, period: currentLabel })),
      },
      {
        id: 'previous',
        values: data.previous.map((row) => ({ ...row, period: previousLabel })),
      },
    ],
    series: [
      {
        type: options.type,
        dataId: 'current',
        animation,
        xField: 'bucket',
        yField: 'value',
        seriesField: 'period',
        barMaxWidth: 34,
        bar: { style: { cornerRadius: options.radius } },
        ...areaStyle,
      },
      {
        type: 'line',
        dataId: 'previous',
        animation,
        xField: 'bucket',
        yField: 'value',
        seriesField: 'period',
        line: { style: { lineDash: [5, 4], lineWidth: 2 } },
        point: { visible: data.previous.length <= 24, style: { size: 4 } },
      },
    ],
    color: {
      type: 'ordinal',
      domain: [currentLabel, previousLabel],
      range: [currentColor, previousColor],
    },
    axes: trendAxes(options),
    legends: { visible: true, orient: 'bottom', select: false },
    tooltip: {
      activeType: 'dimension',
      dimension: {
        title: {
          value: (datum) => options.formatTime(Number(datum?.bucket), true),
        },
        content: [
          {
            key: (datum) => {
              if (datum?.period !== previousLabel) return currentLabel
              const bucket = previousByBucket.get(Number(datum.bucket))
              return bucket === undefined
                ? previousLabel
                : `${previousLabel} · ${options.formatTime(bucket, true)}`
            },
            value: tooltipValue,
          },
        ],
      },
    },
    padding: { top: 12, right: 12, bottom: 0, left: 0 },
  }
}
