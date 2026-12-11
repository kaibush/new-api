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
import { ArrowUpRight, Users } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { FadeIn } from '@/components/page-transition'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Button } from '@/components/ui/button'
import { UserIdentity } from '@/components/user-identity'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'

import { portraitCandidatesQuery, type PortraitViewer } from '../api'

type PortraitLandingProps = {
  viewer: PortraitViewer
  onSelectUser: (userId: number) => void
}

export function PortraitLanding(props: PortraitLandingProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const candidates = useQuery(portraitCandidatesQuery(props.viewer))

  return (
    <FadeIn className='border-border/70 bg-card/60 rounded-xl border p-4 sm:p-5'>
      <h3 className='text-base font-semibold tracking-tight'>
        {t('Highest usage in the last 7 days')}
      </h3>
      {candidates.isPending && <LoadingState />}
      {candidates.isError && (
        <ErrorState onRetry={() => void candidates.refetch()} />
      )}
      {candidates.data?.length === 0 && (
        <EmptyState
          icon={Users}
          title={t('No recent usage')}
          description={t('Search for a user to view their portrait.')}
        />
      )}
      {candidates.data && candidates.data.length > 0 && (
        <div className='mt-3 grid gap-2.5 sm:grid-cols-2 2xl:grid-cols-3'>
          {candidates.data.map((user) => (
            <Button
              key={user.id}
              variant='outline'
              onClick={() => props.onSelectUser(user.id)}
              className='bg-background hover:bg-muted/45 h-auto min-w-0 items-start justify-start gap-3 p-3 text-start font-normal whitespace-normal'
            >
              <Avatar aria-hidden='true'>
                <AvatarFallback className='bg-primary/10 text-primary font-semibold'>
                  {(user.display_name || user.username || '?')
                    .slice(0, 2)
                    .toUpperCase()}
                </AvatarFallback>
              </Avatar>
              <div className='min-w-0 flex-1'>
                <span className='block truncate font-semibold'>
                  {user.display_name || user.username}
                </span>
                <span className='text-muted-foreground block text-xs'>
                  <UserIdentity userId={user.id} username={user.username} />
                </span>
                <span className='mt-2 flex flex-wrap gap-x-3 gap-y-1 text-xs tabular-nums'>
                  <span className='text-muted-foreground'>
                    {t('Used')}{' '}
                    <strong className='text-foreground font-semibold'>
                      {formatQuotaWithCurrency(user.quota, { locale })}
                    </strong>
                  </span>
                  <span className='text-muted-foreground'>
                    {t('Wallet')}{' '}
                    <strong className='text-foreground font-semibold'>
                      {formatQuotaWithCurrency(user.wallet_quota, { locale })}
                    </strong>
                  </span>
                </span>
              </div>
              <ArrowUpRight
                aria-hidden='true'
                className='text-muted-foreground size-4 shrink-0'
              />
            </Button>
          ))}
        </div>
      )}
    </FadeIn>
  )
}
