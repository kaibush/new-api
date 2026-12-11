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
import { useId, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  buildDashboardFlowData,
  buildFlowSankeySpec,
} from '@/features/dashboard/lib/flow'
import type { FlowNodeKind } from '@/features/dashboard/types'
import { toIntlLocale } from '@/i18n/languages'
import { ROLE } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import {
  formatPortraitMetric,
  portraitMetricValue,
} from '../lib/portrait-chart-data'
import type { PortraitAnalytics, PortraitFlow, PortraitMetric } from '../types'
import { PortraitChart, type PortraitChartAppearance } from './portrait-chart'

type FlowProps = {
  appearance: PortraitChartAppearance
  data: PortraitAnalytics
  metric: PortraitMetric
  selectedModel?: string
  className?: string
}

type RankingEntry = { id: number; label: string; value: number }

function tokenRanking(
  tokens: PortraitAnalytics['tokens_breakdown'] | PortraitFlow[],
  metric: PortraitMetric
): { ranked: RankingEntry[]; total: number } {
  const byToken = new Map<number, RankingEntry>()
  let total = 0
  for (const row of tokens) {
    const value = portraitMetricValue(row, metric, true)
    if (value <= 0) continue
    const current = byToken.get(row.token_id) ?? {
      id: row.token_id,
      label: row.token_name,
      value: 0,
    }
    current.value += value
    byToken.set(row.token_id, current)
    total += value
  }
  const ranked = [...byToken.values()]
    .sort((a, b) => b.value - a.value || a.id - b.id)
    .slice(0, 10)
  return { ranked, total }
}

export function PortraitFlowChart(props: FlowProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [showNodes, setShowNodes] = useState(false)
  const switchId = useId()
  const actorRole = useAuthStore((state) => state.auth.user?.role ?? 0)
  const { data, selectedModel, metric, appearance } = props
  const canShowNodes =
    actorRole >= ROLE.SUPER_ADMIN && data.flows.some((row) => row.node_name)
  const withNodes = canShowNodes && showNodes
  const flows = useMemo(
    () =>
      selectedModel === undefined
        ? data.flows
        : data.flows.filter((row) => row.model_name === selectedModel),
    [data.flows, selectedModel]
  )
  const ranking = useMemo(
    () =>
      tokenRanking(
        selectedModel === undefined ? data.tokens_breakdown : flows,
        metric
      ),
    [data.tokens_breakdown, flows, metric, selectedModel]
  )
  const percent = new Intl.NumberFormat(locale, {
    style: 'percent',
    maximumFractionDigits: 1,
  })
  const spec = useMemo(() => {
    const visibleStages: FlowNodeKind[] = ['token', 'group', 'model', 'channel']
    if (withNodes) visibleStages.unshift('node')
    const otherLabels = {
      user: t('Other users'),
      node: t('Other nodes'),
      token: t('Other tokens'),
      group: t('Other groups'),
      model: t('Other models'),
      channel: t('Other channels'),
    }
    const { flow } = buildDashboardFlowData(
      flows
        .filter((row) => portraitMetricValue(row, metric, true) > 0)
        .map((row) => ({ ...row, quota: row.gross_quota })),
      metric,
      {
        // The graph builder calls the stage set containing both tokens and
        // channels "root". Visibility is restricted to the explicit stages.
        role: 'root',
        visibleStages,
        topNodeLimit: 6,
        otherNodeLabel: (kind) => otherLabels[kind],
        deletedTokenLabel: (id) => `${t('Deleted')} #${id}`,
      }
    )
    if (flow.links.length === 0) return undefined
    const sankey = buildFlowSankeySpec(
      flow,
      t('Request flow'),
      (value) => formatPortraitMetric(value, 'quota', locale),
      {
        quota: t('Gross consumption'),
        tokens: t('Tokens'),
        requests: t('Requests'),
        share: t('Share'),
      }
    )
    return {
      ...sankey,
      label: {
        ...sankey.label,
        limit: 96,
        style: {
          ...sankey.label.style,
          fill: appearance.theme === 'dark' ? '#cbd5e1' : '#475569',
        },
      },
      padding: { top: 4, right: 102, bottom: 8, left: 8 },
    } as ISpec
  }, [appearance.theme, flows, locale, metric, t, withNodes])
  const stageLabels = [
    t('API key'),
    t('Billing group'),
    t('Model'),
    t('Channel'),
  ]
  if (withNodes) stageLabels.unshift(t('Node'))
  const currencyLabel = {
    quota: t('Gross consumption'),
    tokens: t('Tokens'),
    requests: t('Requests'),
  }[metric]

  return (
    <Card className={cn('min-w-0', props.className)}>
      <CardHeader>
        <CardTitle>
          <h2>{t('Request flow')}</h2>
        </CardTitle>
        <CardDescription>{currencyLabel}</CardDescription>
      </CardHeader>
      <CardContent>
        <Tabs defaultValue='flow'>
          <TabsList wrap aria-label={t('Request flow')}>
            <TabsTrigger value='flow'>{t('Flow')}</TabsTrigger>
            <TabsTrigger value='ranking'>{t('API key ranking')}</TabsTrigger>
          </TabsList>
          <TabsContent value='flow' className='pt-2'>
            {canShowNodes && (
              <label
                htmlFor={switchId}
                className='text-muted-foreground mb-3 flex w-fit items-center gap-2 text-xs'
              >
                <Switch
                  id={switchId}
                  size='sm'
                  checked={withNodes}
                  onCheckedChange={setShowNodes}
                />
                {t('Show nodes')}
              </label>
            )}
            {spec ? (
              <div
                className='overflow-x-auto'
                role='region'
                aria-label={t('Request flow')}
                tabIndex={0}
              >
                <div className='min-w-[32rem]'>
                  <ol className='text-muted-foreground border-border/70 mb-2 flex justify-between gap-2 border-b pr-20 pb-2 text-xs'>
                    {stageLabels.map((label) => (
                      <li key={label}>{label}</li>
                    ))}
                  </ol>
                  <div className='h-60'>
                    <PortraitChart
                      appearance={appearance}
                      chartKey={`flow-${metric}-${withNodes}`}
                      label={t('Request flow')}
                      spec={spec}
                    />
                  </div>
                </div>
              </div>
            ) : (
              <EmptyState
                title={t('No usage in this period')}
                className='h-60 min-h-0'
              />
            )}
          </TabsContent>
          <TabsContent value='ranking' className='pt-2'>
            {ranking.total > 0 ? (
              <ol aria-label={t('API key ranking')} className='space-y-3'>
                {ranking.ranked.map((entry) => {
                  const share = entry.value / ranking.total
                  const label =
                    entry.label ||
                    (entry.id > 0
                      ? `${t('Deleted')} #${entry.id}`
                      : t('Unknown'))
                  return (
                    <li key={entry.id} className='space-y-1.5'>
                      <div className='flex min-w-0 justify-between gap-3 text-xs'>
                        <span
                          className='min-w-0 truncate font-medium'
                          title={label}
                        >
                          {label}
                        </span>
                        <span className='text-muted-foreground shrink-0 tabular-nums'>
                          {formatPortraitMetric(entry.value, metric, locale)} ·{' '}
                          {percent.format(share)}
                        </span>
                      </div>
                      <div
                        className='bg-muted h-1.5 overflow-hidden rounded-full'
                        aria-hidden='true'
                      >
                        <div
                          className='bg-primary h-full rounded-full'
                          style={{ width: `${share * 100}%` }}
                        />
                      </div>
                    </li>
                  )
                })}
              </ol>
            ) : (
              <EmptyState
                title={t('No usage in this period')}
                className='h-60 min-h-0'
              />
            )}
          </TabsContent>
        </Tabs>
      </CardContent>
    </Card>
  )
}
