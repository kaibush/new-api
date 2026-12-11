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
import { Link } from '@tanstack/react-router'
import { ArrowUpRight, ChevronDown, Wallet } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { GroupBadge } from '@/components/group-badge'
import { QuotaDetailsPopover } from '@/components/quota-details-popover'
import { StatusBadge, type StatusVariant } from '@/components/status-badge'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { UserIdentity } from '@/components/user-identity'
import { UserQuotaDialog } from '@/features/users/components/user-quota-dialog'
import { USER_STATUS } from '@/features/users/constants'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import {
  formatNumber,
  formatTimestampRelative,
  formatTimestampToDate,
} from '@/lib/format'
import { getRoleLabelKey } from '@/lib/roles'

import { portraitLogSearch } from '../lib/drilldown'
import type { PortraitRange, PortraitSummary } from '../types'

type PortraitAccountProps = {
  summary: PortraitSummary
  range: PortraitRange | null
  tags?: string[]
  canAdjustQuota: boolean
  onQuotaChanged: () => void
}

export function PortraitAccount(props: PortraitAccountProps) {
  const { t, i18n } = useTranslation()
  const [adjustOpen, setAdjustOpen] = useState(false)
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { user, balance } = props.summary
  const name = user.display_name || user.username
  const tagLabels: Record<string, string> = {
    high_frequency: t('High-frequency use'),
    model_concentrated: t('Concentrated model usage'),
    long_context: t('Long input'),
  }
  const bindingLabels: Record<string, string> = {
    email: t('Email'),
    github: t('GitHub'),
    discord: t('Discord'),
    oidc: t('OIDC'),
    wechat: t('WeChat'),
    telegram: t('Telegram'),
    linuxdo: t('LinuxDO'),
    '2fa': t('Two-factor Authentication'),
    passkey: t('Passkey'),
    oauth: t('OAuth'),
  }
  const dates = [
    { label: t('Registered'), value: user.created_at },
    { label: t('Last login'), value: user.last_login_at },
    { label: t('Last activity'), value: user.last_active_at },
  ]
  const pools = [
    {
      key: 'wallet',
      label: t('Wallet'),
      quota: balance.wallet_quota,
      color: 'bg-chart-1',
    },
    {
      key: 'subscription',
      label: t('Subscription'),
      quota: balance.subscription_quota,
      color: 'bg-chart-2',
    },
    {
      key: 'checkin',
      label: t('Check-in rewards'),
      quota: balance.checkin_quota,
      color: 'bg-chart-3',
    },
  ]
  const positivePools = pools.filter((pool) => pool.quota > 0)
  const positiveTotal = positivePools.reduce((sum, pool) => sum + pool.quota, 0)
  const runway = balance.estimated_runway_days
  let runwayStatus: StatusVariant = 'success'
  if (runway != null && runway < 3) runwayStatus = 'danger'
  else if (runway != null && runway <= 7) runwayStatus = 'warning'
  const enabled = user.status === USER_STATUS.ENABLED

  return (
    <div className='grid min-w-0 gap-3 xl:grid-cols-[5fr_7fr]'>
      <Card className='min-w-0 gap-3 py-4'>
        <CardHeader className='flex flex-wrap items-start gap-3 px-4 sm:px-5'>
          <Avatar size='lg' aria-hidden='true' className='size-12'>
            <AvatarFallback className='bg-primary/10 text-primary text-base font-semibold'>
              {name.slice(0, 2).toUpperCase()}
            </AvatarFallback>
          </Avatar>
          <div className='min-w-0 flex-1'>
            <CardTitle className='truncate text-lg' title={name}>
              {name}
            </CardTitle>
            <div className='text-muted-foreground mt-0.5 flex min-w-0 items-center gap-1.5 text-sm'>
              <div className='min-w-0'>
                <UserIdentity userId={user.id} username={user.username} />
              </div>
              <CopyButton
                value={String(user.id)}
                aria-label={t('Copy user ID')}
                className='size-6'
              />
            </div>
          </div>
          <StatusBadge
            label={enabled ? t('Enabled') : t('Disabled')}
            variant={enabled ? 'success' : 'neutral'}
          />
        </CardHeader>
        <CardContent className='flex flex-1 flex-col gap-3 px-4 sm:px-5'>
          <div className='flex flex-wrap items-center gap-1.5'>
            <GroupBadge group={user.group} />
            <Badge variant='outline'>{t(getRoleLabelKey(user.role))}</Badge>
            {props.tags?.map(
              (tag) =>
                tagLabels[tag] && (
                  <Badge key={tag} variant='secondary'>
                    {tagLabels[tag]}
                  </Badge>
                )
            )}
          </div>
          {user.email_masked && (
            <p className='text-muted-foreground text-xs break-all'>
              {user.email_masked}
            </p>
          )}
          {user.remark && (
            <p className='text-muted-foreground text-sm [overflow-wrap:anywhere]'>
              {user.remark}
            </p>
          )}
          <dl className='text-muted-foreground [&_dd]:text-foreground grid grid-cols-2 gap-2 text-xs sm:grid-cols-3 [&_dd]:mt-1'>
            {dates.map((date) => (
              <div key={date.label}>
                <dt>{date.label}</dt>
                <dd title={formatTimestampToDate(date.value)}>
                  {formatTimestampRelative(date.value ?? 0, 'seconds', locale)}
                </dd>
              </div>
            ))}
          </dl>
          {!!user.bindings?.length && (
            <div className='flex flex-wrap gap-1.5'>
              {user.bindings.map((binding) => (
                <Badge key={binding} variant='outline'>
                  {bindingLabels[binding] ?? binding}
                </Badge>
              ))}
            </div>
          )}
          <div className='mt-auto flex flex-wrap items-center gap-2 pt-1'>
            {props.canAdjustQuota && (
              <Button
                size='sm'
                variant='outline'
                onClick={() => setAdjustOpen(true)}
              >
                <Wallet aria-hidden='true' />
                {t('Adjust quota')}
              </Button>
            )}
            <Button
              size='sm'
              variant='ghost'
              nativeButton={false}
              render={
                <Link
                  to='/usage-logs/$section'
                  params={{ section: 'common' }}
                  search={portraitLogSearch(user.id, props.range)}
                />
              }
            >
              {t('View Logs')}
              <ArrowUpRight aria-hidden='true' />
            </Button>
          </div>
        </CardContent>
      </Card>
      <Card className='relative min-w-0 gap-3 overflow-hidden py-4'>
        <div
          aria-hidden='true'
          className='from-chart-1/10 pointer-events-none absolute inset-0 bg-linear-to-br to-transparent to-50%'
        />
        <CardHeader className='relative flex flex-wrap items-center justify-between gap-2 px-4 sm:px-5'>
          <CardTitle className='flex items-center gap-2 text-sm'>
            <Wallet aria-hidden='true' className='text-chart-1 size-4' />
            {t('Total available quota')}
          </CardTitle>
          {runway != null && !balance.unlimited_subscription && (
            <StatusBadge
              variant={runwayStatus}
              label={t('Estimated runway: {{days}} days', {
                days: formatNumber(runway, locale),
              })}
            />
          )}
        </CardHeader>
        <CardContent className='relative space-y-3 px-4 sm:px-5'>
          <QuotaDetailsPopover
            title={t('Quota details')}
            triggerLabel={t('Quota details')}
            details={[
              {
                label: t('Wallet'),
                value: formatQuotaWithCurrency(balance.wallet_quota, {
                  locale,
                }),
              },
              {
                label: t('Subscription'),
                value: balance.unlimited_subscription
                  ? t('Unlimited')
                  : formatQuotaWithCurrency(balance.subscription_quota, {
                      locale,
                    }),
              },
              {
                label: t('Active subscriptions'),
                value: formatNumber(balance.active_subscriptions, locale),
              },
              {
                label: t('Subscription expiration'),
                value: formatTimestampToDate(
                  balance.subscription_nearest_expire_at
                ),
              },
              ...(balance.subscription_nearest_reset_at
                ? [
                    {
                      label: t('Next reset'),
                      value: formatTimestampToDate(
                        balance.subscription_nearest_reset_at
                      ),
                    },
                  ]
                : []),
              {
                label: t('Check-in rewards'),
                value: formatQuotaWithCurrency(balance.checkin_quota, {
                  locale,
                }),
              },
              {
                label: t('Next reward expiry'),
                value: formatTimestampToDate(balance.checkin_nearest_expire_at),
              },
              {
                label: t('Invitation rewards'),
                value: formatQuotaWithCurrency(balance.aff_quota, { locale }),
              },
              {
                label: t('Average daily quota used (7 days)'),
                value: formatQuotaWithCurrency(balance.avg_daily_quota_7d, {
                  locale,
                }),
              },
            ]}
          >
            <strong className='text-3xl font-semibold tracking-tight break-all tabular-nums sm:text-4xl'>
              {balance.unlimited_subscription
                ? t('Unlimited')
                : formatQuotaWithCurrency(balance.total_available_quota, {
                    locale,
                  })}
            </strong>
            <ChevronDown
              aria-hidden='true'
              className='text-muted-foreground self-center'
            />
          </QuotaDetailsPopover>
          <div
            aria-hidden='true'
            className='bg-muted flex h-2 gap-px overflow-hidden rounded-full'
          >
            {positivePools.map((pool) => (
              <div
                key={pool.label}
                className={pool.color}
                style={{ width: `${(pool.quota / positiveTotal) * 100}%` }}
              />
            ))}
          </div>
          <dl className='grid grid-cols-2 gap-2 text-xs sm:grid-cols-3'>
            {pools.map((pool) => (
              <div key={pool.label}>
                <dt className='text-muted-foreground flex items-center gap-1.5'>
                  <span
                    aria-hidden='true'
                    className={`size-2 shrink-0 rounded-full ${pool.color}`}
                  />
                  {pool.label}
                </dt>
                <dd className='mt-1 font-medium break-all tabular-nums'>
                  {pool.key === 'subscription' && balance.unlimited_subscription
                    ? t('Unlimited')
                    : formatQuotaWithCurrency(pool.quota, { locale })}
                </dd>
              </div>
            ))}
          </dl>
          <div className='text-muted-foreground flex flex-wrap gap-x-4 gap-y-1 border-t pt-2 text-xs tabular-nums'>
            <span>
              {t('Lifetime quota used')}{' '}
              <strong className='text-foreground font-semibold'>
                {formatQuotaWithCurrency(balance.lifetime_used_quota, {
                  locale,
                })}
              </strong>
            </span>
            <span>
              {t('Lifetime requests')}{' '}
              <strong className='text-foreground font-semibold'>
                {formatNumber(balance.lifetime_request_count, locale)}
              </strong>
            </span>
          </div>
        </CardContent>
      </Card>
      {props.canAdjustQuota && (
        <UserQuotaDialog
          open={adjustOpen}
          onOpenChange={setAdjustOpen}
          userId={user.id}
          currentQuota={balance.wallet_quota}
          onSuccess={props.onQuotaChanged}
        />
      )}
    </div>
  )
}
