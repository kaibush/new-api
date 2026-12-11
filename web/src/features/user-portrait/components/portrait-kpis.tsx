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
import { Activity, Blocks, Coins, Hash, Zap } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatCompactNumber, formatNumber } from '@/lib/format'

import type { PortraitAnalytics } from '../types'

export function PortraitKpis(props: { data: PortraitAnalytics }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const percent = new Intl.NumberFormat(locale, {
    style: 'percent',
    maximumFractionDigits: 1,
    signDisplay: 'exceptZero',
  })
  const share = new Intl.NumberFormat(locale, {
    style: 'percent',
    maximumFractionDigits: 1,
  })
  const kpis = props.data.kpis
  const top = props.data.models[0]
  const compare = (value: number, previous?: number) =>
    previous != null && previous > 0
      ? percent.format((value - previous) / previous)
      : undefined
  const tokenPools = [
    {
      label: t('Input tokens'),
      value: kpis.prompt_tokens,
      color: 'bg-chart-1',
    },
    {
      label: t('Output tokens'),
      value: kpis.completion_tokens,
      color: 'bg-chart-2',
    },
    {
      label: t('Unsplit tokens'),
      value: kpis.unsplit_tokens,
      color: 'bg-muted-foreground/50',
    },
  ]
  const tokenTotal = tokenPools.reduce((sum, pool) => sum + pool.value, 0)
  const funding = kpis.funding_source
  const fundingPools = funding
    ? [
        { label: t('Wallet'), value: funding.wallet_quota },
        { label: t('Subscription'), value: funding.subscription_quota },
        { label: t('Check-in rewards'), value: funding.checkin_quota },
        { label: t('Unclassified quota'), value: funding.unclassified_quota },
      ].filter((pool) => pool.value !== 0)
    : []
  const positiveFunding = fundingPools.every((pool) => pool.value > 0)
    ? fundingPools.reduce((sum, pool) => sum + pool.value, 0)
    : 0

  const items = [
    {
      icon: Coins,
      color: 'text-chart-1',
      label: t('Net quota used'),
      value: formatQuotaWithCurrency(kpis.quota, { locale }),
      comparison: compare(kpis.quota, kpis.prev_quota),
      detail:
        kpis.refund_quota > 0
          ? t('{{quota}} refunded', {
              quota: formatQuotaWithCurrency(kpis.refund_quota, { locale }),
            })
          : undefined,
    },
    {
      icon: Hash,
      color: 'text-chart-2',
      label: t('Total tokens'),
      value: formatCompactNumber(kpis.total_tokens, locale),
      exact: formatNumber(kpis.total_tokens, locale),
      comparison: compare(kpis.total_tokens, kpis.prev_total_tokens),
      detail: tokenTotal > 0 && (
        <>
          <div
            aria-hidden='true'
            className='mb-1.5 flex h-1.5 gap-px overflow-hidden rounded-full'
          >
            {tokenPools
              .filter((pool) => pool.value > 0)
              .map((pool) => (
                <div
                  key={pool.label}
                  className={pool.color}
                  style={{ width: `${(pool.value / tokenTotal) * 100}%` }}
                />
              ))}
          </div>
          <div className='flex flex-wrap gap-x-2 gap-y-0.5'>
            {tokenPools
              .filter((pool) => pool.value > 0)
              .map((pool) => (
                <span key={pool.label} title={formatNumber(pool.value, locale)}>
                  {pool.label} {share.format(pool.value / tokenTotal)}
                </span>
              ))}
          </div>
        </>
      ),
    },
    {
      icon: Zap,
      color: 'text-chart-3',
      label: t('Requests'),
      value: formatNumber(kpis.request_count, locale),
      comparison: compare(kpis.request_count, kpis.prev_request_count),
      detail:
        kpis.request_count > 0
          ? t('{{quota}} per request', {
              quota: formatQuotaWithCurrency(kpis.quota / kpis.request_count, {
                locale,
              }),
            })
          : undefined,
    },
    {
      icon: Blocks,
      color: 'text-chart-4',
      label: t('Models used'),
      value: formatNumber(kpis.distinct_models, locale),
      detail:
        top && top.quota_share > 0
          ? `${top.model_name} · ${share.format(top.quota_share)}`
          : undefined,
    },
    {
      icon: Activity,
      color: 'text-chart-5',
      label: t('Active intervals'),
      value: `${formatNumber(kpis.active_buckets, locale)} / ${formatNumber(kpis.total_buckets, locale)}`,
      detail: funding && (
        <div className='space-y-1'>
          {fundingPools.map((pool) => (
            <div
              key={pool.label}
              className='flex flex-wrap items-center justify-between gap-x-2'
            >
              <span>{pool.label}</span>
              <span className='font-medium tabular-nums'>
                {formatQuotaWithCurrency(pool.value, { locale })}
                {positiveFunding > 0 &&
                  ` · ${share.format(pool.value / positiveFunding)}`}
              </span>
            </div>
          ))}
          {!funding.history_complete && (
            <p>{t('Funding history is partial')}</p>
          )}
        </div>
      ),
    },
  ]

  return (
    <section
      aria-label={t('Usage')}
      className='grid min-w-0 grid-cols-2 gap-2.5 lg:grid-cols-3 2xl:grid-cols-5'
    >
      {items.map((item) => (
        <Card
          key={item.label}
          className='min-w-0 gap-2 py-3 last:max-lg:col-span-2'
        >
          <CardHeader className='px-3 sm:px-4'>
            <CardTitle className='text-muted-foreground flex flex-wrap items-center gap-1.5 text-xs font-medium sm:text-sm'>
              <item.icon
                aria-hidden='true'
                className={`size-4 ${item.color}`}
              />
              {item.label}
            </CardTitle>
          </CardHeader>
          <CardContent className='space-y-1.5 px-3 sm:px-4'>
            <div className='flex flex-wrap items-center gap-x-2 gap-y-1'>
              <p
                className='text-xl leading-7 font-semibold tracking-tight break-all tabular-nums sm:text-2xl'
                title={item.exact}
              >
                {item.value}
              </p>
              {item.comparison && (
                <Badge
                  variant='secondary'
                  title={t('Compared with the previous period')}
                  className='font-medium tabular-nums'
                >
                  {item.comparison}
                </Badge>
              )}
            </div>
            {item.detail && (
              <div className='text-muted-foreground text-xs [overflow-wrap:anywhere]'>
                {item.detail}
              </div>
            )}
          </CardContent>
        </Card>
      ))}
    </section>
  )
}
