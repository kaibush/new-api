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
import {
  Activity,
  Box,
  ClipboardList,
  CreditCard,
  FileText,
  FlaskConical,
  Key,
  LayoutDashboard,
  ListTodo,
  MessageSquare,
  PlugZap,
  Radio,
  ServerCog,
  Settings,
  ShieldCheck,
  Ticket,
  Tickets,
  Trophy,
  User,
  Users,
  Wallet,
  Workflow,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { SidebarData } from '@/components/layout/types'
import { getChatStatus } from '@/features/community/api'
import {
  exemptionRequest,
  personalPath,
  type GrantStatus,
} from '@/features/filter-exemption/api'
import { ticketSettingsQuery } from '@/features/tickets/api'
import { useIsSidebarModuleVisible } from '@/hooks/use-sidebar-config'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

/**
 * Root navigation groups for the application sidebar.
 *
 * These are shown when the URL does not match any nested sidebar view
 * registered in `layout/lib/sidebar-view-registry.ts`.
 */
export function useSidebarData(): SidebarData {
  const { t } = useTranslation()
  const userID = useAuthStore((s) => s.auth.user?.id)
  const isRoot = useAuthStore((s) => s.auth.user?.role === ROLE.SUPER_ADMIN)
  const tickets = useQuery({ ...ticketSettingsQuery, enabled: Boolean(userID) })
  const showExemptions = useIsSidebarModuleVisible('/filter-exemption')
  const exemptions = useQuery({
    queryKey: ['filter-exemption', userID, 'status'],
    queryFn: () =>
      exemptionRequest<GrantStatus>('get', `${personalPath}/status`),
    enabled: !!userID && showExemptions,
    refetchInterval: 30000,
    retry: false,
  })
  const community = useQuery({
    queryKey: ['community-status'],
    queryFn: getChatStatus,
    enabled: Boolean(userID),
    refetchInterval: 30000,
  })

  return {
    navGroups: [
      {
        id: 'chat',
        title: t('Chat'),
        items: [
          ...(community.data?.enabled
            ? [
                {
                  title: community.data.name || t('Community chat'),
                  url: '/community' as const,
                  icon: Users,
                },
              ]
            : []),
          {
            title: t('Playground'),
            url: '/playground',
            icon: FlaskConical,
          },
          {
            title: t('Chat'),
            icon: MessageSquare,
            type: 'chat-presets',
          },
        ],
      },
      {
        id: 'general',
        title: t('General'),
        items: [
          {
            title: t('Overview'),
            url: '/dashboard/overview',
            icon: Activity,
          },
          {
            title: t('Dashboard'),
            url: '/dashboard/models',
            icon: LayoutDashboard,
          },
          {
            title: t('Channel status'),
            url: '/channel-status',
            icon: Activity,
          },
          {
            title: t('API Keys'),
            url: '/keys',
            icon: Key,
          },
          {
            title: t('Usage Logs'),
            url: '/usage-logs/common',
            icon: FileText,
          },
          {
            title: t('Audit Logs'),
            url: '/usage-logs/audit',
            icon: ClipboardList,
          },
          {
            title: t('Task Logs'),
            url: '/usage-logs/task',
            activeUrls: ['/usage-logs/drawing'],
            configUrls: ['/usage-logs/drawing', '/usage-logs/task'],
            icon: ListTodo,
          },
        ],
      },
      {
        id: 'personal',
        title: t('Personal'),
        items: [
          ...(tickets.data?.enabled && !tickets.isError
            ? [
                {
                  title: tickets.data.name || t('Support tickets'),
                  url: '/tickets' as const,
                  icon: Tickets,
                },
              ]
            : []),
          ...(showExemptions &&
          (exemptions.data?.available || exemptions.data?.state === 'banned')
            ? [
                {
                  title: t('Temporary filter exemption'),
                  url: '/filter-exemption' as const,
                  icon: ShieldCheck,
                },
              ]
            : []),
          {
            title: t('Wallet'),
            url: '/wallet',
            icon: Wallet,
          },
          {
            title: t('Profile'),
            url: '/profile',
            icon: User,
          },
          {
            title: t('Security & Access'),
            url: '/security',
            icon: ShieldCheck,
          },
          {
            title: t('Check-in leaderboard'),
            url: '/checkin-leaderboard',
            icon: Trophy,
          },
        ],
      },
      {
        id: 'admin',
        title: t('Admin'),
        items: [
          {
            title: t('Visit analytics'),
            url: '/visit-analytics',
            icon: LayoutDashboard,
          },
          {
            title: t('Channels'),
            url: '/channels',
            icon: Radio,
          },
          {
            title: t('Models'),
            url: '/models/metadata',
            icon: Box,
          },
          {
            icon: Users,
            ...(isRoot
              ? {
                  title: t('User management'),
                  items: [
                    { title: t('All users'), url: '/users' },
                    {
                      title: t('Permission groups'),
                      url: '/users/permission-groups',
                    },
                  ],
                }
              : { title: t('Users'), url: '/users' }),
          },
          {
            title: t('User activity'),
            url: '/checkin',
            icon: Activity,
          },
          {
            title: t('Redemption Codes'),
            url: '/redemption-codes',
            icon: Ticket,
          },
          {
            title: t('Subscriptions'),
            url: '/subscriptions',
            icon: CreditCard,
          },
          {
            title: t('System Info'),
            url: '/system-info',
            icon: ServerCog,
            requiredRole: ROLE.SUPER_ADMIN,
          },
          {
            title: t('Request processing'),
            url: '/request-processing',
            icon: Workflow,
            requiredRole: ROLE.SUPER_ADMIN,
          },
          {
            title: t('Plugins'),
            url: '/task-plugins',
            icon: PlugZap,
            requiredRole: ROLE.SUPER_ADMIN,
          },
          {
            title: t('System Settings'),
            url: '/system-settings/site',
            activeUrls: ['/system-settings'],
            icon: Settings,
            requiredRole: ROLE.SUPER_ADMIN,
          },
        ],
      },
    ],
  }
}
