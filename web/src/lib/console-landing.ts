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
import type { QueryClient } from '@tanstack/react-query'

import { getChatStatus } from '@/features/community/api'
import { ROLE } from '@/lib/roles'
import {
  parseSidebarLayout,
  type SidebarLayoutConfig,
} from '@/lib/sidebar-modules'
import {
  DEFAULT_CONSOLE_PAGE as REGISTRY_DEFAULT_CONSOLE_PAGE,
  SIDEBAR_ITEM_MAP,
  SIDEBAR_ITEM_REGISTRY,
  type SidebarItemId,
} from '@/lib/sidebar-registry'
import { statusQueryOptions } from '@/lib/status-query'

export type ConsoleLandingPageDef = {
  itemId: SidebarItemId
  url: string
  labelKey: string
  requiredRole?: number
}

// Fixed sidebar destinations only: never use a stored value as an arbitrary URL.
export const CONSOLE_LANDING_PAGES: readonly ConsoleLandingPageDef[] =
  SIDEBAR_ITEM_REGISTRY.filter(
    (item): item is (typeof SIDEBAR_ITEM_REGISTRY)[number] & { url: string } =>
      Boolean(item.canBeDefaultLanding && item.url)
  ).map((item) => ({
    itemId: item.id,
    url: item.url,
    labelKey: item.landingLabelKey ?? item.titleKey,
    ...(item.requiredRole !== undefined
      ? { requiredRole: item.requiredRole }
      : {}),
  }))

export type ConsoleLandingPage = string
export const DEFAULT_CONSOLE_PAGE: ConsoleLandingPage =
  REGISTRY_DEFAULT_CONSOLE_PAGE

export function parseConsoleDefaultPage(
  raw: string | null | undefined
): ConsoleLandingPage {
  return parseSidebarLayout(raw).default_page
}

export type ConsoleNavigationUser = {
  role?: number
}

export function getAvailableConsolePagesFromLayout(
  layout: SidebarLayoutConfig,
  user: ConsoleNavigationUser | null | undefined,
  communityEnabled: boolean
): ConsoleLandingPageDef[] {
  const role = user?.role ?? ROLE.USER
  const available: ConsoleLandingPageDef[] = []

  for (const group of layout.groups) {
    if (!group.enabled) continue
    for (const item of group.items) {
      if (!item.enabled) continue
      const def = SIDEBAR_ITEM_MAP[item.id]
      if (!def?.canBeDefaultLanding || !def.url) continue
      if (def.requiredRole !== undefined && role < def.requiredRole) continue
      if (item.id === 'community' && !communityEnabled) continue
      available.push({
        itemId: def.id,
        url: def.url,
        labelKey: def.landingLabelKey ?? def.titleKey,
        ...(def.requiredRole !== undefined
          ? { requiredRole: def.requiredRole }
          : {}),
      })
    }
  }

  return available
}

export function getAvailableConsolePages(
  raw: string | null | undefined,
  user: ConsoleNavigationUser | null | undefined,
  communityEnabled: boolean
): ConsoleLandingPageDef[] {
  const layout = parseSidebarLayout(raw)
  return getAvailableConsolePagesFromLayout(layout, user, communityEnabled)
}

export function resolveConsoleLanding(
  raw: string | null | undefined,
  user: ConsoleNavigationUser | null | undefined,
  communityEnabled: boolean
): ConsoleLandingPage {
  return resolveConsoleLandingFromLayout(
    parseSidebarLayout(raw),
    user,
    communityEnabled
  )
}

export function resolveConsoleLandingFromLayout(
  layout: SidebarLayoutConfig,
  user: ConsoleNavigationUser | null | undefined,
  communityEnabled: boolean
): ConsoleLandingPage {
  const pages = getAvailableConsolePagesFromLayout(
    layout,
    user,
    communityEnabled
  )
  const preferred = layout.default_page
  const preferredPage = pages.find((page) => page.url === preferred)
  if (preferredPage) return preferredPage.url

  const defaultPage = pages.find((page) => page.url === DEFAULT_CONSOLE_PAGE)
  if (defaultPage) return defaultPage.url

  return pages[0]?.url ?? '/profile'
}

// The generic console entry waits for fresh settings; explicit page URLs keep
// their own route and are never replaced by the configured landing preference.
export async function getConsoleLandingForGuard(
  queryClient: QueryClient,
  user: ConsoleNavigationUser | null | undefined
): Promise<ConsoleLandingPage> {
  const status = await queryClient
    .fetchQuery(statusQueryOptions)
    .catch(() => null)
  const raw =
    typeof status?.SidebarModulesAdmin === 'string'
      ? status.SidebarModulesAdmin
      : undefined
  const layout = parseSidebarLayout(raw)
  const candidate = resolveConsoleLandingFromLayout(layout, user, true)
  if (candidate !== '/community') return candidate

  const community = await queryClient
    .fetchQuery({
      queryKey: ['community-status'],
      queryFn: getChatStatus,
      staleTime: 30_000,
      retry: false,
    })
    .catch(() => null)
  return community?.enabled === true
    ? candidate
    : resolveConsoleLandingFromLayout(layout, user, false)
}
