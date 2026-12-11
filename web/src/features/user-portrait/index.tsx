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
import { useIsFetching, useQueryClient } from '@tanstack/react-query'
import { getRouteApi, Navigate } from '@tanstack/react-router'
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { canReadUserPortrait } from '@/lib/admin-permissions'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'
import {
  EMPTY_RECENT_PORTRAITS,
  useRecentPortraits,
} from '@/stores/user-portrait-store'

import { PortraitControls } from './components/portrait-controls'
import { PortraitLanding } from './components/portrait-landing'
import { PortraitProfile } from './components/portrait-profile'
import { getPortraitRange } from './lib/time-range'
import type { PortraitSearch } from './types'

const route = getRouteApi('/_authenticated/users/portrait')

export function UserPortrait() {
  const { t } = useTranslation()
  const search = route.useSearch()
  const navigate = route.useNavigate()
  const queryClient = useQueryClient()
  const [now, setNow] = useState(() => new Date())
  const allowed = useAuthStore((state) => canReadUserPortrait(state.auth.user))
  const viewerId = useAuthStore((state) => state.auth.user?.id ?? 0)
  const viewerRole = useAuthStore(
    (state) => state.auth.user?.role ?? ROLE.GUEST
  )
  const sessionId = useAuthStore((state) => state.auth.session?.sid)
  const viewer = useMemo(
    () => ({ id: viewerId, sessionId }),
    [sessionId, viewerId]
  )
  const fetching = useIsFetching({ queryKey: ['user-portrait', viewer] }) > 0
  const recent = useRecentPortraits(
    (state) => state.byViewer[viewerId] ?? EMPTY_RECENT_PORTRAITS
  )
  const otherRecent = recent.filter((id) => id !== search.userId)
  const { end, granularity, preset, start } = search
  const range = useMemo(
    () => getPortraitRange({ end, granularity, preset, start }, now),
    [end, granularity, now, preset, start]
  )

  const selectUser = useCallback(
    (userId?: number) => {
      setNow(new Date())
      void navigate({
        search: (current) => ({ ...current, userId, model: undefined }),
      })
    },
    [navigate]
  )

  const changeSearch = useCallback(
    (change: Partial<PortraitSearch>) => {
      if (change.preset) setNow(new Date())
      void navigate({ search: (current) => ({ ...current, ...change }) })
    },
    [navigate]
  )

  const toggleModel = useCallback(
    (model: string) => {
      void navigate({
        search: (current) => ({
          ...current,
          model: current.model === model ? undefined : model,
        }),
      })
    },
    [navigate]
  )

  if (!allowed || viewerId <= 0) return <Navigate to='/403' replace />

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('User portrait')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className='mx-auto flex max-w-[1680px] min-w-0 flex-col gap-3 pb-2'>
          <PortraitControls
            search={search}
            range={range}
            recent={otherRecent}
            fetching={fetching}
            onChangeRange={changeSearch}
            onSelectUser={selectUser}
            onRefresh={() => {
              setNow(new Date())
              void queryClient.invalidateQueries({
                queryKey: ['user-portrait', viewer],
              })
            }}
          />
          {search.userId ? (
            <PortraitProfile
              key={`${viewerId}:${sessionId ?? ''}:${search.userId}`}
              viewer={viewer}
              viewerRole={viewerRole}
              userId={search.userId}
              range={range}
              search={search}
              onChangeSearch={changeSearch}
              onToggleModel={toggleModel}
            />
          ) : (
            <PortraitLanding viewer={viewer} onSelectUser={selectUser} />
          )}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
