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
import { useQuery } from '@tanstack/react-query'
import { Activity, X } from 'lucide-react'
import { lazy, Suspense, useEffect } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { ROLE } from '@/lib/roles'
import { useRecentPortraits } from '@/stores/user-portrait-store'

import {
  portraitAnalyticsQuery,
  portraitSummaryQuery,
  type PortraitViewer,
} from '../api'
import { usePortraitModelColors } from '../lib/portrait-chart-data'
import type { PortraitRange, PortraitSearch } from '../types'
import { PortraitAccount } from './portrait-account'
import { PortraitKpis } from './portrait-kpis'
import { PortraitModels } from './portrait-models'

const PortraitCharts = lazy(() =>
  import('./portrait-charts').then((module) => ({
    default: module.PortraitCharts,
  }))
)

type PortraitProfileProps = {
  viewer: PortraitViewer
  viewerRole: number
  userId: number
  range: PortraitRange | null
  search: PortraitSearch
  onChangeSearch: (change: Partial<PortraitSearch>) => void
  onToggleModel: (model: string) => void
}

export function PortraitProfile(props: PortraitProfileProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const summary = useQuery(portraitSummaryQuery(props.viewer, props.userId))
  const analytics = useQuery(
    portraitAnalyticsQuery(props.viewer, props.userId, props.range)
  )
  const colors = usePortraitModelColors(analytics.data?.models)
  const remember = useRecentPortraits((state) => state.remember)
  const openedUser = summary.data?.user.id

  useEffect(() => {
    if (openedUser) remember(props.viewer.id, openedUser)
  }, [openedUser, props.viewer.id, remember])

  const meta = analytics.data?.meta
  const rangeFormatter = meta
    ? new Intl.DateTimeFormat(locale, {
        dateStyle: 'medium',
        timeStyle: 'short',
        timeZone: meta.timezone,
      })
    : undefined
  const rangeLabel =
    meta &&
    rangeFormatter?.formatRange(
      meta.start_timestamp * 1000,
      meta.end_timestamp * 1000
    )
  const approximate = meta?.approximate ?? false
  const selectedModel = props.search.model
  const hasUsage =
    !!analytics.data &&
    (analytics.data.models.length > 0 || analytics.data.kpis.request_count > 0)

  return (
    <>
      {summary.isPending && (
        <LoadingState className='min-h-32 rounded-xl border' />
      )}
      {summary.isError && (
        <ErrorState
          className='min-h-32'
          onRetry={() => void summary.refetch()}
        />
      )}
      {summary.data && !summary.isError && (
        <PortraitAccount
          summary={summary.data}
          range={props.range}
          tags={analytics.data?.tags}
          canAdjustQuota={
            props.viewerRole === ROLE.SUPER_ADMIN ||
            props.viewerRole > summary.data.user.role
          }
          onQuotaChanged={() => void summary.refetch()}
        />
      )}
      {!props.range && (
        <EmptyState
          icon={Activity}
          title={t('Choose a valid time range')}
          description={t('Choose a start and end time within 366 days.')}
        />
      )}
      {props.range && analytics.isPending && (
        <LoadingState className='min-h-56 rounded-xl border' />
      )}
      {props.range && analytics.isError && (
        <ErrorState onRetry={() => void analytics.refetch()} />
      )}
      {props.range && analytics.data && !analytics.isError && (
        <section
          aria-busy={analytics.isFetching}
          aria-label={t('Period analysis')}
          className='flex min-w-0 flex-col gap-3'
        >
          <div className='text-muted-foreground flex flex-wrap items-start justify-between gap-2 px-1 text-xs tabular-nums'>
            <div className='space-y-0.5'>
              <p>
                {rangeLabel} · {meta?.timezone}
              </p>
              {approximate && meta && (
                <p
                  title={rangeFormatter?.formatRange(
                    meta.effective_start_timestamp * 1000,
                    meta.effective_end_timestamp * 1000
                  )}
                >
                  {t(
                    'Totals include whole hourly buckets at the selected boundaries.'
                  )}
                </p>
              )}
            </div>
            {analytics.isFetching && (
              <LoadingState inline size='sm' message={t('Loading...')} />
            )}
          </div>
          <PortraitKpis data={analytics.data} />
          {selectedModel && (
            <div className='flex items-center gap-2'>
              <Button
                variant='secondary'
                size='sm'
                aria-label={t('Clear model filter')}
                className='max-w-full'
                onClick={() => props.onChangeSearch({ model: undefined })}
              >
                <span className='min-w-0 truncate'>
                  {t('Focused model: {{model}}', { model: selectedModel })}
                </span>
                <X aria-hidden='true' />
              </Button>
            </div>
          )}
          {hasUsage ? (
            <>
              <Suspense
                fallback={
                  <LoadingState className='min-h-80 rounded-xl border' />
                }
              >
                <PortraitCharts
                  data={analytics.data}
                  colors={colors}
                  selectedModel={selectedModel}
                  metric={props.search.metric ?? 'quota'}
                  onMetricChange={(metric) => props.onChangeSearch({ metric })}
                  onToggleModel={props.onToggleModel}
                />
              </Suspense>
              <PortraitModels
                data={analytics.data}
                userId={props.userId}
                selectedModel={selectedModel}
                getModelColor={colors.getColor}
                onToggleModel={props.onToggleModel}
              />
            </>
          ) : (
            <EmptyState
              icon={Activity}
              bordered
              title={t('No usage for this time range')}
            />
          )}
        </section>
      )}
    </>
  )
}
