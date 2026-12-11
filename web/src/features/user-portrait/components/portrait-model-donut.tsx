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
import { useCallback, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { toIntlLocale } from '@/i18n/languages'
import { cn } from '@/lib/utils'

import {
  formatPortraitMetric,
  portraitMetricValue,
  type PortraitModelColors,
} from '../lib/portrait-chart-data'
import type { PortraitMetric, PortraitModel } from '../types'
import {
  PortraitChart,
  type PortraitChartAppearance,
  type PortraitChartClickHandler,
} from './portrait-chart'

type DonutProps = {
  models: PortraitModel[]
  colors: PortraitModelColors
  appearance: PortraitChartAppearance
  metric: PortraitMetric
  selectedModel?: string
  className?: string
  onToggleModel: (model: string) => void
}

type Slice = {
  id: string
  model?: string
  label: string
  value: number
  color: string
}

export function PortraitModelDonut(props: DonutProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { appearance, models, metric, colors, selectedModel, onToggleModel } =
    props
  const metricLabel = {
    quota: t('Gross consumption'),
    tokens: t('Tokens'),
    requests: t('Requests'),
  }[metric]
  const percent = useMemo(
    () =>
      new Intl.NumberFormat(locale, {
        style: 'percent',
        maximumFractionDigits: 1,
      }),
    [locale]
  )
  const slices = useMemo(() => {
    const topModels = new Set(colors.topModels)
    const entries: Slice[] = []
    let remaining = 0
    for (const model of models) {
      const value = portraitMetricValue(model, metric, true)
      if (value <= 0) continue
      if (topModels.has(model.model_name)) {
        entries.push({
          id: `model:${model.model_name}`,
          model: model.model_name,
          label: model.model_name || t('Unknown'),
          value,
          color: colors.getColor(model.model_name),
        })
      } else {
        remaining += value
      }
    }
    entries.sort((a, b) => b.value - a.value || a.label.localeCompare(b.label))
    if (remaining > 0) {
      entries.push({
        id: 'other',
        label: t('Other models'),
        value: remaining,
        color: colors.other,
      })
    }
    return entries
  }, [colors, metric, models, t])

  const total = slices.reduce((sum, slice) => sum + slice.value, 0)
  const focused =
    selectedModel === undefined
      ? undefined
      : models.find((model) => model.model_name === selectedModel)
  const focusedValue =
    focused === undefined
      ? undefined
      : portraitMetricValue(focused, metric, true)
  const showOtherAsSelected =
    focused !== undefined && !colors.topModels.includes(focused.model_name)
  const spec = useMemo<ISpec>(
    () => ({
      type: 'pie',
      data: [{ id: 'models', values: slices }],
      categoryField: 'id',
      valueField: 'value',
      innerRadius: 0.68,
      outerRadius: 0.93,
      padAngle: 1.6,
      padding: 4,
      color: {
        type: 'ordinal',
        domain: slices.map((slice) => slice.id),
        range: slices.map((slice) => slice.color),
      },
      pie: {
        style: {
          cornerRadius: Math.min(appearance.radius, 5),
          fillOpacity: (datum) => {
            if (!focused) return 1
            if (
              datum?.model === focused.model_name ||
              (datum?.id === 'other' && showOtherAsSelected)
            ) {
              return 1
            }
            return 0.34
          },
          cursor: (datum) => (datum?.model ? 'pointer' : 'default'),
        },
      },
      label: { visible: false },
      legends: { visible: false },
      tooltip: {
        activeType: 'mark',
        mark: {
          title: { value: (datum) => String(datum?.label ?? '') },
          content: [
            {
              key: metricLabel,
              value: (datum) =>
                formatPortraitMetric(Number(datum?.value), metric, locale),
            },
            {
              key: t('Share'),
              value: (datum) =>
                percent.format(Number(datum?.value ?? 0) / total),
            },
          ],
        },
      },
    }),
    [
      appearance.radius,
      focused,
      locale,
      metric,
      metricLabel,
      percent,
      showOtherAsSelected,
      slices,
      t,
      total,
    ]
  )

  const onChartClick = useCallback<PortraitChartClickHandler>(
    (event) => {
      const model: unknown = event.datum?.model
      if (typeof model === 'string' && model) onToggleModel(model)
    },
    [onToggleModel]
  )

  return (
    <Card className={cn('min-w-0', props.className)}>
      <CardHeader>
        <CardTitle>
          <h2>{t('Model distribution')}</h2>
        </CardTitle>
        <CardDescription>{metricLabel}</CardDescription>
      </CardHeader>
      <CardContent>
        {total > 0 ? (
          <>
            <div className='relative mx-auto h-44 max-w-72'>
              <PortraitChart
                appearance={appearance}
                chartKey='model-distribution'
                label={t('Model distribution')}
                spec={spec}
                onClick={onChartClick}
              />
              <div className='pointer-events-none absolute inset-0 grid place-content-center text-center'>
                <span
                  className='max-w-28 truncate text-xl font-semibold tracking-tight tabular-nums'
                  title={formatPortraitMetric(
                    focusedValue ?? total,
                    metric,
                    locale
                  )}
                >
                  {formatPortraitMetric(
                    focusedValue ?? total,
                    metric,
                    locale,
                    true
                  )}
                </span>
                <span
                  title={focused?.model_name}
                  className='text-muted-foreground max-w-28 truncate text-xs'
                >
                  {focused?.model_name || t('Total')}
                </span>
                {focusedValue !== undefined && (
                  <span className='text-muted-foreground text-xs tabular-nums'>
                    {percent.format(focusedValue / total)}
                  </span>
                )}
              </div>
            </div>
            <ul
              className='mt-2 max-h-44 space-y-1 overflow-y-auto'
              aria-label={t('Models')}
            >
              {slices.map((slice) => {
                const share = slice.value / total
                const content = (
                  <>
                    <span
                      className='size-2 shrink-0 rounded-full'
                      style={{ backgroundColor: slice.color }}
                      aria-hidden='true'
                    />
                    <span
                      className='min-w-0 flex-1 truncate text-left'
                      title={slice.label}
                    >
                      {slice.label}
                    </span>
                    <span
                      className='text-muted-foreground shrink-0 text-xs tabular-nums'
                      title={formatPortraitMetric(slice.value, metric, locale)}
                    >
                      {percent.format(share)}
                    </span>
                  </>
                )
                return (
                  <li key={slice.id}>
                    {slice.model ? (
                      <Button
                        type='button'
                        variant='ghost'
                        size='sm'
                        aria-pressed={slice.model === selectedModel}
                        className='aria-pressed:bg-accent w-full min-w-0 justify-start px-2 font-normal'
                        onClick={() => onToggleModel(slice.model ?? '')}
                      >
                        {content}
                      </Button>
                    ) : (
                      <div className='flex h-7 min-w-0 items-center gap-1.5 px-2 text-sm'>
                        {content}
                      </div>
                    )}
                  </li>
                )
              })}
            </ul>
          </>
        ) : (
          <EmptyState
            title={t('No usage in this period')}
            className='h-64 min-h-0'
          />
        )}
      </CardContent>
    </Card>
  )
}
