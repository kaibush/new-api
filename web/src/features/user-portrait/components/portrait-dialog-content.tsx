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
import { useMemo, useState } from 'react'

import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { getPortraitRange } from '../lib/time-range'
import type { PortraitSearch } from '../types'
import { PortraitControls } from './portrait-controls'
import { PortraitProfile } from './portrait-profile'

export function PortraitDialogContent(props: {
  initialSearch: PortraitSearch & { userId: number }
}) {
  const userId = props.initialSearch.userId
  const [search, setSearch] = useState<PortraitSearch>(props.initialSearch)
  const [now, setNow] = useState(() => new Date())
  const queryClient = useQueryClient()
  const viewerId = useAuthStore((state) => state.auth.user?.id ?? 0)
  const viewerRole = useAuthStore(
    (state) => state.auth.user?.role ?? ROLE.GUEST
  )
  const sessionId = useAuthStore((state) => state.auth.session?.sid)
  const viewer = useMemo(
    () => ({ id: viewerId, sessionId }),
    [viewerId, sessionId]
  )
  const queryKey = ['user-portrait', viewer, userId]
  const fetching = useIsFetching({ queryKey }) > 0
  const { end, granularity, preset, start } = search
  const range = useMemo(
    () => getPortraitRange({ end, granularity, preset, start }, now),
    [end, granularity, now, preset, start]
  )

  function changeSearch(change: Partial<PortraitSearch>) {
    if (change.preset) setNow(new Date())
    setSearch((current) => ({ ...current, ...change }))
  }

  return (
    <div className='flex min-w-0 flex-col gap-3'>
      <PortraitControls
        search={search}
        range={range}
        fetching={fetching}
        onChangeRange={changeSearch}
        onRefresh={() => {
          setNow(new Date())
          void queryClient.invalidateQueries({ queryKey })
        }}
      />
      <PortraitProfile
        key={`${viewerId}:${sessionId ?? ''}:${userId}`}
        viewer={viewer}
        viewerRole={viewerRole}
        userId={userId}
        range={range}
        search={search}
        onChangeSearch={changeSearch}
        onToggleModel={(model) =>
          setSearch((current) => ({
            ...current,
            model: current.model === model ? undefined : model,
          }))
        }
      />
    </div>
  )
}
