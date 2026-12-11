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
import { AreaChart, BarChart3 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { toIntlLocale } from '@/i18n/languages'
import { cn } from '@/lib/utils'

import {
  formatPortraitMetric,
  type PortraitModelColors,
} from '../lib/portrait-chart-data'
import {
  comparisonTrend,
  modelTrend,
  tokenTrend,
} from '../lib/portrait-trend-data'
import {
  comparisonTrendSpec,
  stackedTrendSpec,
  trendTimeFormatter,
  type TrendChartType,
} from '../lib/portrait-trend-spec'
import type { PortraitAnalytics, PortraitMetric } from '../types'
import { PortraitChart, type PortraitChartAppearance } from './portrait-chart'

type TrendView = 'models' | 'token_io' | 'comparison'

type TrendProps = {
  data: PortraitAnalytics
  metric: PortraitMetric
  colors: PortraitModelColors
  appearance: PortraitChartAppearance
  className?: string
  selectedModel?: string
  onMetricChange: (metric: PortraitMetric) => void
}

export function PortraitTrendChart(props: TrendProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [chartType, setChartType] = useState<TrendChartType>('bar')
  const [trendView, setTrendView] = useState<TrendView>('models')
  const { data, metric, selectedModel, colors, appearance } = props
  const comparisonAvailable =
    selectedModel === undefined && data.meta.prev_buckets.length > 0
  let view = trendView
  if (
    (view === 'comparison' && !comparisonAvailable) ||
    (view === 'token_io' && metric !== 'tokens')
  ) {
    view = 'models'
  }
  const hasRows =
    data.series_by_model.some(
      (row) => selectedModel === undefined || row.model_name === selectedModel
    ) ||
    (view === 'comparison' && data.prev_totals_by_bucket.length > 0)

  const spec = useMemo(() => {
    if (!hasRows) return undefined
    const options = {
      type: chartType,
      radius: appearance.radius,
      buckets: data.meta.buckets,
      formatAxisValue: (value: number) =>
        formatPortraitMetric(value, metric, locale, true),
      formatTooltipValue: (value: number) =>
        formatPortraitMetric(value, metric, locale),
      formatTime: trendTimeFormatter(
        data.meta.granularity,
        data.meta.timezone,
        locale
      ),
    }
    if (view === 'comparison') {
      return comparisonTrendSpec(
        comparisonTrend(data, metric),
        options,
        t('Current period'),
        t('Previous period'),
        data.meta.prev_buckets
      )
    }

    let trend
    if (view === 'token_io') {
      trend = tokenTrend(
        data,
        selectedModel,
        t('Input tokens'),
        t('Output tokens'),
        t('Unsplit tokens'),
        colors.other
      )
    } else {
      const models =
        selectedModel === undefined ? colors.topModels : [selectedModel]
      trend = modelTrend(
        data,
        metric,
        models.map((model) => ({
          model,
          label: model || t('Unknown'),
          color: colors.getColor(model),
        })),
        { label: t('Other models'), color: colors.other },
        selectedModel
      )
    }
    const percent = new Intl.NumberFormat(locale, {
      style: 'percent',
      maximumFractionDigits: 1,
    })
    return stackedTrendSpec(trend, {
      ...options,
      totalLabel: t('Total'),
      ratioLabel: view === 'token_io' ? t('Input / output ratio') : undefined,
      formatRatio: (value) => percent.format(value),
    })
  }, [
    appearance.radius,
    chartType,
    colors,
    data,
    hasRows,
    locale,
    metric,
    selectedModel,
    t,
    view,
  ])

  const metrics = [
    { value: 'quota', label: t('Net consumption') },
    { value: 'tokens', label: t('Tokens') },
    { value: 'requests', label: t('Requests') },
  ] satisfies { label: string; value: PortraitMetric }[]
  const views = [
    { value: 'models', label: t('By model') },
    { value: 'token_io', label: t('Input and output tokens') },
    {
      value: 'comparison',
      label: t('Compare periods'),
      disabled: !comparisonAvailable,
    },
  ] satisfies { label: string; value: TrendView; disabled?: boolean }[]

  return (
    <Card className={cn('min-w-0', props.className)}>
      <CardHeader className='gap-3'>
        <div className='flex flex-wrap items-start justify-between gap-3'>
          <div className='min-w-0'>
            <CardTitle>
              <h2>{t('Usage trend')}</h2>
            </CardTitle>
            <CardDescription
              className='truncate'
              title={selectedModel ?? data.meta.timezone}
            >
              {selectedModel ?? data.meta.timezone}
            </CardDescription>
          </div>
          <ToggleGroup
            aria-label={t('Chart type')}
            size='sm'
            variant='outline'
            value={[chartType]}
            onValueChange={(values) => {
              if (values[0] === 'bar' || values[0] === 'area') {
                setChartType(values[0])
              }
            }}
          >
            <ToggleGroupItem
              aria-label={t('Bar Chart')}
              title={t('Bar Chart')}
              value='bar'
            >
              <BarChart3 aria-hidden='true' />
            </ToggleGroupItem>
            <ToggleGroupItem
              aria-label={t('Area Chart')}
              title={t('Area Chart')}
              value='area'
            >
              <AreaChart aria-hidden='true' />
            </ToggleGroupItem>
          </ToggleGroup>
        </div>
        <div className='flex flex-wrap items-center gap-2'>
          <Select<PortraitMetric>
            value={metric}
            items={metrics}
            onValueChange={(value) => {
              if (!value) return
              if (value !== 'tokens' && view === 'token_io') {
                setTrendView('models')
              }
              props.onMetricChange(value)
            }}
          >
            <SelectTrigger size='sm' aria-label={t('Usage Metric')}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {metrics.map((item) => (
                <SelectItem key={item.value} value={item.value}>
                  {item.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Select<TrendView>
            value={view}
            items={views}
            onValueChange={(value) => {
              if (!value) return
              setTrendView(value)
              if (value === 'token_io') props.onMetricChange('tokens')
            }}
          >
            <SelectTrigger size='sm' aria-label={t('Trend breakdown')}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {views.map((item) => (
                <SelectItem
                  key={item.value}
                  value={item.value}
                  disabled={item.disabled}
                >
                  {item.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      </CardHeader>
      <CardContent>
        {spec ? (
          <div className='h-72 sm:h-84'>
            <PortraitChart
              appearance={appearance}
              chartKey={`trend-${chartType}-${view}`}
              label={t('Usage trend')}
              spec={spec}
            />
          </div>
        ) : (
          <EmptyState
            title={t('No usage in this period')}
            className='h-72 min-h-0 sm:h-84'
          />
        )}
      </CardContent>
    </Card>
  )
}
