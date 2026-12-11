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
import type { ElementType } from 'react'

import { ROLE } from '@/lib/roles'

export const SIDEBAR_LAYOUT_VERSION = 2 as const
export const MAX_SIDEBAR_GROUPS = 20
export const MAX_SIDEBAR_ALIAS_LENGTH = 32
export const DEFAULT_CONSOLE_PAGE = '/dashboard/overview' as const

export type BuiltinSidebarGroupId = 'chat' | 'console' | 'personal' | 'admin'

export type BuiltinSidebarGroupDefinition = {
  id: BuiltinSidebarGroupId
  titleKey: string
  descriptionKey: string
}

export const BUILTIN_SIDEBAR_GROUPS: readonly BuiltinSidebarGroupDefinition[] =
  [
    {
      id: 'chat',
      titleKey: 'Chat',
      descriptionKey: 'Playground experiments and live conversations.',
    },
    {
      id: 'console',
      titleKey: 'General',
      descriptionKey: 'Dashboards, tokens, and usage analytics.',
    },
    {
      id: 'personal',
      titleKey: 'Personal',
      descriptionKey: 'Wallet management and personal preferences.',
    },
    {
      id: 'admin',
      titleKey: 'Admin',
      descriptionKey: 'Global configuration and administrative tools.',
    },
  ] as const

export const BUILTIN_SIDEBAR_GROUP_MAP: Record<
  BuiltinSidebarGroupId,
  BuiltinSidebarGroupDefinition
> = {
  chat: BUILTIN_SIDEBAR_GROUPS[0],
  console: BUILTIN_SIDEBAR_GROUPS[1],
  personal: BUILTIN_SIDEBAR_GROUPS[2],
  admin: BUILTIN_SIDEBAR_GROUPS[3],
}

export type SidebarFeatureGate =
  | 'community'
  | 'tickets'
  | 'filter_exemption'
  | 'chat_presets'

export type SidebarItemLegacyMapping = {
  section: BuiltinSidebarGroupId
  module: string
}

export type SidebarItemSubLink = {
  titleKey: string
  url: string
  requiredRole?: number
  featureGate?: 'user_portrait'
}

export type SidebarItemDefinition = {
  id: SidebarItemId
  defaultGroupId: BuiltinSidebarGroupId
  titleKey: string
  rootTitleKey?: string
  descriptionKey: string
  icon: ElementType
  url?: string
  type?: 'chat-presets'
  activeUrls?: string[]
  configUrls?: string[]
  subItems?: SidebarItemSubLink[]
  requiredRole?: number
  featureGate?: SidebarFeatureGate
  defaultEnabled: boolean
  canBeDefaultLanding?: boolean
  landingLabelKey?: string
  lockEnabled?: boolean
  legacyMappings: SidebarItemLegacyMapping[]
}

export const SIDEBAR_ITEM_IDS = [
  'community',
  'playground',
  'chat_presets',
  'overview',
  'dashboard',
  'channel_status',
  'keys',
  'usage_logs',
  'audit_logs',
  'task_logs',
  'tickets',
  'filter_exemption',
  'wallet',
  'profile',
  'security',
  'checkin_leaderboard',
  'visit_analytics',
  'channels',
  'models',
  'users',
  'user_activity',
  'redemption',
  'subscriptions',
  'system_info',
  'request_processing',
  'plugins',
  'system_settings',
] as const

export type SidebarItemId = (typeof SIDEBAR_ITEM_IDS)[number]

export const SIDEBAR_ITEM_REGISTRY: readonly SidebarItemDefinition[] = [
  // Chat group
  {
    id: 'community',
    defaultGroupId: 'chat',
    titleKey: 'Community chat',
    descriptionKey:
      'Show community chat in the sidebar when the feature is enabled.',
    icon: Users,
    url: '/community',
    configUrls: ['/community'],
    featureGate: 'community',
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'chat', module: 'community' }],
  },
  {
    id: 'playground',
    defaultGroupId: 'chat',
    titleKey: 'Playground',
    descriptionKey: 'Experiment with prompts and models in real time.',
    icon: FlaskConical,
    url: '/playground',
    configUrls: ['/playground'],
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'chat', module: 'playground' }],
  },
  {
    id: 'chat_presets',
    defaultGroupId: 'chat',
    titleKey: 'Chat',
    descriptionKey: 'Access previous conversations and start new ones.',
    icon: MessageSquare,
    type: 'chat-presets',
    featureGate: 'chat_presets',
    defaultEnabled: true,
    legacyMappings: [{ section: 'chat', module: 'chat' }],
  },
  // General (legacy: console) group
  {
    id: 'overview',
    defaultGroupId: 'console',
    titleKey: 'Overview',
    descriptionKey: 'Aggregated usage metrics and trend charts.',
    icon: Activity,
    url: '/dashboard/overview',
    configUrls: ['/dashboard', '/dashboard/overview'],
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'console', module: 'detail' }],
  },
  {
    id: 'dashboard',
    defaultGroupId: 'console',
    titleKey: 'Dashboard',
    descriptionKey: 'Aggregated usage metrics and trend charts.',
    icon: LayoutDashboard,
    url: '/dashboard/models',
    configUrls: ['/dashboard/models', '/dashboard/users'],
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'console', module: 'detail' }],
  },
  {
    id: 'channel_status',
    defaultGroupId: 'console',
    titleKey: 'Channel status',
    descriptionKey: 'Channel availability',
    icon: Activity,
    url: '/channel-status',
    configUrls: ['/channel-status'],
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'console', module: 'channel_status' }],
  },
  {
    id: 'keys',
    defaultGroupId: 'console',
    titleKey: 'API Keys',
    descriptionKey: 'Create, revoke, and audit API tokens.',
    icon: Key,
    url: '/keys',
    configUrls: ['/keys'],
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'console', module: 'token' }],
  },
  {
    id: 'usage_logs',
    defaultGroupId: 'console',
    titleKey: 'Usage Logs',
    descriptionKey: 'Detailed request logs for investigations.',
    icon: FileText,
    url: '/usage-logs/common',
    configUrls: ['/usage-logs', '/usage-logs/common'],
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'console', module: 'log' }],
  },
  {
    id: 'audit_logs',
    defaultGroupId: 'console',
    titleKey: 'Audit Logs',
    descriptionKey: 'Login, security and access records',
    icon: ClipboardList,
    url: '/usage-logs/audit',
    configUrls: ['/usage-logs/audit'],
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'console', module: 'audit' }],
  },
  {
    id: 'task_logs',
    defaultGroupId: 'console',
    titleKey: 'Task Logs',
    descriptionKey: 'Background job tracker for queued work.',
    icon: ListTodo,
    url: '/usage-logs/task',
    activeUrls: ['/usage-logs/drawing'],
    configUrls: ['/usage-logs/drawing', '/usage-logs/task'],
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [
      { section: 'console', module: 'task' },
      { section: 'console', module: 'midjourney' },
    ],
  },
  // Personal group
  {
    id: 'tickets',
    defaultGroupId: 'personal',
    titleKey: 'Support tickets',
    descriptionKey: 'Ticket conversation',
    icon: Tickets,
    url: '/tickets',
    configUrls: ['/tickets'],
    featureGate: 'tickets',
    defaultEnabled: true,
    legacyMappings: [{ section: 'personal', module: 'tickets' }],
  },
  {
    id: 'filter_exemption',
    defaultGroupId: 'personal',
    titleKey: 'Temporary filter exemption',
    descriptionKey: 'Show the application menu and accept exemption requests.',
    icon: ShieldCheck,
    url: '/filter-exemption',
    configUrls: ['/filter-exemption'],
    featureGate: 'filter_exemption',
    defaultEnabled: false,
    legacyMappings: [{ section: 'personal', module: 'filter_exemption' }],
  },
  {
    id: 'wallet',
    defaultGroupId: 'personal',
    titleKey: 'Wallet',
    descriptionKey: 'Top up balance and view billing history.',
    icon: Wallet,
    url: '/wallet',
    configUrls: ['/wallet'],
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'personal', module: 'topup' }],
  },
  {
    id: 'profile',
    defaultGroupId: 'personal',
    titleKey: 'Profile',
    descriptionKey: 'Personal settings and profile management.',
    icon: User,
    url: '/profile',
    configUrls: ['/profile'],
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'personal', module: 'personal' }],
  },
  {
    id: 'security',
    defaultGroupId: 'personal',
    titleKey: 'Security & Access',
    descriptionKey: 'Manage your security settings and account access',
    icon: ShieldCheck,
    url: '/security',
    configUrls: ['/security'],
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'personal', module: 'security' }],
  },
  {
    id: 'checkin_leaderboard',
    defaultGroupId: 'personal',
    titleKey: 'Check-in leaderboard',
    descriptionKey: 'Show daily winners and recent high rewards to users.',
    icon: Trophy,
    url: '/checkin-leaderboard',
    configUrls: ['/checkin-leaderboard'],
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'personal', module: 'checkin_leaderboard' }],
  },
  // Admin group
  {
    id: 'visit_analytics',
    defaultGroupId: 'admin',
    titleKey: 'Visit analytics',
    descriptionKey: 'Site traffic and visitor metrics.',
    icon: LayoutDashboard,
    url: '/visit-analytics',
    configUrls: ['/visit-analytics'],
    requiredRole: ROLE.ADMIN,
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'admin', module: 'visit_analytics' }],
  },
  {
    id: 'channels',
    defaultGroupId: 'admin',
    titleKey: 'Channels',
    descriptionKey: 'Configure upstream providers and routing.',
    icon: Radio,
    url: '/channels',
    configUrls: ['/channels'],
    requiredRole: ROLE.ADMIN,
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'admin', module: 'channel' }],
  },
  {
    id: 'models',
    defaultGroupId: 'admin',
    titleKey: 'Models',
    descriptionKey: 'Manage catalog visibility and pricing.',
    icon: Box,
    url: '/models/metadata',
    configUrls: ['/models', '/models/metadata', '/models/deployments'],
    requiredRole: ROLE.ADMIN,
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'admin', module: 'models' }],
  },
  {
    id: 'users',
    defaultGroupId: 'admin',
    titleKey: 'Users',
    rootTitleKey: 'User management',
    descriptionKey: 'Administer user accounts and roles.',
    icon: Users,
    url: '/users',
    configUrls: ['/users', '/users/portrait', '/users/permission-groups'],
    subItems: [
      { titleKey: 'All users', url: '/users' },
      {
        titleKey: 'User portrait',
        url: '/users/portrait',
        featureGate: 'user_portrait',
      },
      {
        titleKey: 'Permission groups',
        url: '/users/permission-groups',
        requiredRole: ROLE.SUPER_ADMIN,
      },
    ],
    requiredRole: ROLE.ADMIN,
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'admin', module: 'user' }],
  },
  {
    id: 'user_activity',
    defaultGroupId: 'admin',
    titleKey: 'User activity',
    descriptionKey: 'Check-in Rewards',
    icon: Activity,
    url: '/checkin',
    configUrls: ['/checkin'],
    requiredRole: ROLE.ADMIN,
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'admin', module: 'checkin' }],
  },
  {
    id: 'redemption',
    defaultGroupId: 'admin',
    titleKey: 'Redemption Codes',
    descriptionKey: 'Create and review invite or credit codes.',
    icon: Ticket,
    url: '/redemption-codes',
    configUrls: ['/redemption-codes'],
    requiredRole: ROLE.ADMIN,
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'admin', module: 'redemption' }],
  },
  {
    id: 'subscriptions',
    defaultGroupId: 'admin',
    titleKey: 'Subscriptions',
    descriptionKey: 'Manage subscription plans and pricing.',
    icon: CreditCard,
    url: '/subscriptions',
    configUrls: ['/subscriptions'],
    requiredRole: ROLE.ADMIN,
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'admin', module: 'subscription' }],
  },
  {
    id: 'system_info',
    defaultGroupId: 'admin',
    titleKey: 'System Info',
    descriptionKey: 'Runtime health, versions, and environment status.',
    icon: ServerCog,
    url: '/system-info',
    configUrls: ['/system-info'],
    requiredRole: ROLE.SUPER_ADMIN,
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'admin', module: 'system_info' }],
  },
  {
    id: 'request_processing',
    defaultGroupId: 'admin',
    titleKey: 'Request processing',
    descriptionKey: 'Input audit policies and request processing rules.',
    icon: Workflow,
    url: '/request-processing',
    configUrls: ['/request-processing'],
    requiredRole: ROLE.SUPER_ADMIN,
    defaultEnabled: true,
    legacyMappings: [{ section: 'admin', module: 'request_processing' }],
  },
  {
    id: 'plugins',
    defaultGroupId: 'admin',
    titleKey: 'Plugins',
    landingLabelKey: 'Task Plugins',
    descriptionKey: 'Manage JavaScript task plugins and runtime.',
    icon: PlugZap,
    url: '/task-plugins',
    configUrls: ['/task-plugins'],
    requiredRole: ROLE.SUPER_ADMIN,
    defaultEnabled: true,
    canBeDefaultLanding: true,
    legacyMappings: [{ section: 'admin', module: 'plugins' }],
  },
  {
    id: 'system_settings',
    defaultGroupId: 'admin',
    titleKey: 'System Settings',
    descriptionKey: 'Advanced platform configuration.',
    icon: Settings,
    url: '/system-settings/site',
    activeUrls: ['/system-settings'],
    configUrls: ['/system-settings', '/system-settings/site'],
    requiredRole: ROLE.SUPER_ADMIN,
    defaultEnabled: true,
    canBeDefaultLanding: true,
    lockEnabled: true,
    legacyMappings: [{ section: 'admin', module: 'setting' }],
  },
] as const

export const SIDEBAR_ITEM_MAP: Record<SidebarItemId, SidebarItemDefinition> =
  SIDEBAR_ITEM_REGISTRY.reduce(
    (acc, item) => {
      acc[item.id] = item
      return acc
    },
    {} as Record<SidebarItemId, SidebarItemDefinition>
  )

export const SIDEBAR_URL_TO_ITEM_ID: Record<string, SidebarItemId> =
  SIDEBAR_ITEM_REGISTRY.reduce(
    (acc, item) => {
      if (item.url) {
        acc[item.url] = item.id
      }
      if (item.configUrls) {
        for (const url of item.configUrls) {
          acc[url] = item.id
        }
      }
      return acc
    },
    {} as Record<string, SidebarItemId>
  )

export function isBuiltinSidebarGroupId(
  id: string
): id is BuiltinSidebarGroupId {
  return Object.hasOwn(BUILTIN_SIDEBAR_GROUP_MAP, id)
}

export function isSidebarItemId(id: string): id is SidebarItemId {
  return Object.hasOwn(SIDEBAR_ITEM_MAP, id)
}

export function getLegacyMappedItemIds(
  section: string,
  module: string
): SidebarItemId[] {
  return SIDEBAR_ITEM_REGISTRY.filter((item) =>
    item.legacyMappings.some(
      (mapping) => mapping.section === section && mapping.module === module
    )
  ).map((item) => item.id)
}
