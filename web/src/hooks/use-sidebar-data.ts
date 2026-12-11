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
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { SidebarData } from '@/components/layout/types'
import { useChatPresets } from '@/features/chat/hooks/use-chat-presets'
import { getChatStatus } from '@/features/community/api'
import {
  exemptionRequest,
  personalPath,
  type GrantStatus,
} from '@/features/filter-exemption/api'
import { ticketSettingsQuery } from '@/features/tickets/api'
import {
  useIsSidebarModuleVisible,
  useSidebarLayout,
} from '@/hooks/use-sidebar-config'
import { canReadUserPortrait } from '@/lib/admin-permissions'
import { ROLE } from '@/lib/roles'
import {
  resolveSidebarNavGroups,
  type SidebarRuntimeContext,
} from '@/lib/sidebar-modules'
import { useAuthStore } from '@/stores/auth-store'

export function useSidebarRuntimeContext(): SidebarRuntimeContext {
  const userID = useAuthStore((s) => s.auth.user?.id)
  const userPortraitVisible = useAuthStore((s) =>
    canReadUserPortrait(s.auth.user)
  )
  const { chatPresets, serverAddress } = useChatPresets()
  const tickets = useQuery({ ...ticketSettingsQuery, enabled: Boolean(userID) })
  const showExemptions = useIsSidebarModuleVisible('/filter-exemption')
  const exemptions = useQuery({
    queryKey: ['filter-exemption', userID, 'status'],
    queryFn: () =>
      exemptionRequest<GrantStatus>('get', `${personalPath}/status`),
    enabled: Boolean(userID) && showExemptions,
    refetchInterval: 30000,
    retry: false,
  })
  const community = useQuery({
    queryKey: ['community-status'],
    queryFn: getChatStatus,
    enabled: Boolean(userID),
    staleTime: 30_000,
    refetchInterval: 30000,
  })

  return useMemo<SidebarRuntimeContext>(
    () => ({
      chatPresets: chatPresets.filter((preset) => preset.type !== 'fluent'),
      serverAddress,
      communityEnabled: community.data?.enabled === true,
      communityName: community.data?.name || undefined,
      ticketsEnabled: tickets.data?.enabled === true && !tickets.isError,
      ticketsName: tickets.data?.name || undefined,
      exemptionVisible:
        showExemptions &&
        (exemptions.data?.available === true ||
          exemptions.data?.state === 'banned'),
      userPortraitVisible,
    }),
    [
      chatPresets,
      serverAddress,
      community.data?.enabled,
      community.data?.name,
      tickets.data?.enabled,
      tickets.data?.name,
      tickets.isError,
      showExemptions,
      exemptions.data?.available,
      exemptions.data?.state,
      userPortraitVisible,
    ]
  )
}

/**
 * Root navigation groups for the application sidebar, resolved directly from
 * the admin-configured V2 sidebar layout, active user role, and feature gates.
 */
export function useSidebarData(): SidebarData {
  const { t } = useTranslation()
  const userRole = useAuthStore((s) => s.auth.user?.role)
  const layout = useSidebarLayout()
  const runtime = useSidebarRuntimeContext()

  const navGroups = useMemo(
    () =>
      resolveSidebarNavGroups({
        layout,
        role: userRole ?? ROLE.GUEST,
        runtime,
        t,
      }),
    [layout, userRole, runtime, t]
  )

  return { navGroups }
}
