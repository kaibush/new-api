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
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { toIntlLocale } from '@/i18n/languages'
import { formatCompactNumber, formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import type { PortraitAnalytics } from '../types'
import { PortraitChart, type PortraitChartAppearance } from './portrait-chart'

const DAYS = [1, 2, 3, 4, 5, 6, 7]
const HOURS = Array.from({ length: 24 }, (_, hour) => hour)
const SHORT_RANGE_SECONDS = 48 * 60 * 60

type ActivityProps = {
  appearance: PortraitChartAppearance
  data: PortraitAnalytics
  className?: string
}

export function PortraitActivityChart(props: ActivityProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { appearance, data } = props
  const shortRange =
    data.meta.end_timestamp - data.meta.start_timestamp <= SHORT_RANGE_SECONDS

  const activity = useMemo(() => {
    const dates = new Intl.DateTimeFormat(locale, {
      weekday: 'short',
      timeZone: 'UTC',
    })
    const times = new Intl.DateTimeFormat(locale, {
      hour: '2-digit',
      minute: '2-digit',
      hourCycle: 'h23',
      timeZone: 'UTC',
    })
    const dateLabel = (weekday: number) =>
      dates.format(Date.UTC(2024, 0, weekday))
    const hourLabel = (hour: number) => times.format(Date.UTC(2024, 0, 1, hour))
    const cells = new Map(
      data.weekday_hour_heatmap.map((row) => [
        row.weekday * 24 + row.hour,
        row.count,
      ])
    )
    const grid = DAYS.flatMap((weekday) =>
      HOURS.map((hour) => ({
        weekday,
        hour,
        label: `${dateLabel(weekday)} · ${hourLabel(hour)}`,
        count: cells.get(weekday * 24 + hour) ?? 0,
      }))
    )
    const countsByHour = HOURS.map((hour) => ({
      hour,
      label: hourLabel(hour),
      count: 0,
    }))
    for (const cell of grid) countsByHour[cell.hour].count += cell.count
    const peak = countsByHour.reduce(
      (max, row) => (row.count > max.count ? row : max),
      countsByHour[0]
    )
    return { grid, countsByHour, peak, dateLabel, hourLabel }
  }, [data.weekday_hour_heatmap, locale])

  const spec = useMemo<ISpec>(() => {
    const tooltips = {
      activeType: 'mark' as const,
      mark: {
        title: {
          value: (datum?: Record<string, unknown>) =>
            String(datum?.label ?? ''),
        },
        content: [
          {
            key: t('Requests'),
            value: (datum?: Record<string, unknown>) =>
              formatNumber(Number(datum?.count ?? 0), locale),
          },
        ],
      },
    }
    const xAxis = {
      orient: 'bottom' as const,
      type: 'band' as const,
      domain: HOURS,
      domainLine: { visible: false },
      tick: { visible: false },
      label: {
        autoHide: true,
        formatMethod: (value: unknown) => activity.hourLabel(Number(value)),
      },
    }
    const padding = { top: 8, right: 10, bottom: 0, left: 2 }
    if (shortRange) {
      return {
        type: 'bar',
        data: [{ id: 'active-hours', values: activity.countsByHour }],
        xField: 'hour',
        yField: 'count',
        color: ['#1664ff'],
        barMaxWidth: 24,
        bar: {
          style: { cornerRadius: [appearance.radius, appearance.radius, 0, 0] },
        },
        axes: [
          xAxis,
          {
            orient: 'left',
            type: 'linear',
            zero: true,
            label: {
              formatMethod: (value) =>
                formatCompactNumber(Number(value), locale),
            },
            grid: { visible: true, style: { lineDash: [3, 4] } },
            domainLine: { visible: false },
          },
        ],
        padding,
        tooltip: tooltips,
        animation: false,
      }
    }

    const palette =
      appearance.theme === 'dark'
        ? ['#1e293b', '#1e3a8a', '#1d4ed8', '#3b82f6', '#7cb9ff']
        : ['#f1f5f9', '#dbeafe', '#93c5fd', '#3b82f6', '#1d4ed8']
    const max = Math.max(1, ...activity.grid.map((cell) => cell.count))
    return {
      type: 'heatmap',
      data: [{ id: 'weekday-hours', values: activity.grid }],
      xField: 'hour',
      yField: 'weekday',
      valueField: 'count',
      color: {
        type: 'linear',
        domain: [0, max / 4, max / 2, max * 0.75, max],
        range: palette,
      },
      cell: {
        style: {
          cornerRadius: Math.min(appearance.radius, 3),
          stroke: appearance.theme === 'dark' ? '#111827' : '#fff',
          lineWidth: 1.5,
        },
      },
      axes: [
        xAxis,
        {
          orient: 'left',
          type: 'band',
          domain: DAYS,
          inverse: true,
          label: { formatMethod: (value) => activity.dateLabel(Number(value)) },
          domainLine: { visible: false },
          tick: { visible: false },
        },
      ],
      padding,
      tooltip: tooltips,
      animation: false,
    }
  }, [activity, appearance.radius, appearance.theme, locale, shortRange, t])

  return (
    <Card className={cn('min-w-0', props.className)}>
      <CardHeader>
        <CardTitle>
          <h2>{t('User activity')}</h2>
        </CardTitle>
        <CardDescription>
          {t('Requests by local hour')} · {data.meta.timezone}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {activity.peak.count > 0 ? (
          <>
            <div
              className='overflow-x-auto'
              role='region'
              aria-label={t('User activity')}
              tabIndex={0}
            >
              <div className={cn('h-60', !shortRange && 'min-w-[27rem]')}>
                <PortraitChart
                  appearance={appearance}
                  chartKey={shortRange ? 'activity-hour' : 'activity-weekday'}
                  label={t('Requests by local hour')}
                  spec={spec}
                />
              </div>
            </div>
            <p className='text-muted-foreground mt-3 text-xs'>
              {t('Peak hour')} {activity.peak.label} · {t('Requests')}{' '}
              {formatNumber(activity.peak.count, locale)}
            </p>
          </>
        ) : (
          <EmptyState
            title={t('No usage in this period')}
            className='h-60 min-h-0'
          />
        )}
      </CardContent>
    </Card>
  )
}
