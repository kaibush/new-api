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
import { useMemo } from 'react'

import type { NavGroup, NavItem } from '@/components/layout/types'
import { useStatus } from '@/hooks/use-status'
import {
  isSidebarItemEnabledInLayout,
  isSidebarUrlEnabled,
  parseSidebarLayout,
  type SidebarLayoutConfig,
} from '@/lib/sidebar-modules'

function isNavItemVisible(item: NavItem, layout: SidebarLayoutConfig): boolean {
  if ('type' in item && item.type === 'chat-presets') {
    return isSidebarItemEnabledInLayout(layout, 'chat_presets')
  }

  if ('url' in item && item.url) {
    const configUrls = item.configUrls ?? [item.url]
    return configUrls.some((url) => isSidebarUrlEnabled(url as string, layout))
  }

  if ('items' in item && item.items) {
    return item.items.some((subItem) =>
      isSidebarUrlEnabled(subItem.url as string, layout)
    )
  }

  return true
}

function filterNavItems(
  items: NavItem[],
  layout: SidebarLayoutConfig
): NavItem[] {
  return items
    .map((item) => {
      if ('items' in item && item.items) {
        return {
          ...item,
          items: item.items.filter((subItem) =>
            isSidebarUrlEnabled(subItem.url as string, layout)
          ),
        }
      }
      return item
    })
    .filter((item) => isNavItemVisible(item, layout))
}

/**
 * Parse the authoritative admin-configured sidebar layout from `/api/status`.
 */
export function useSidebarLayout(): SidebarLayoutConfig {
  const { status } = useStatus()

  return useMemo(
    () =>
      parseSidebarLayout(
        status?.SidebarModulesAdmin as string | null | undefined
      ),
    [status?.SidebarModulesAdmin]
  )
}

/**
 * Filter arbitrary navigation groups (such as Usage Logs sub-tabs) against the
 * authoritative admin sidebar layout.
 */
export function useSidebarConfig(navGroups: NavGroup[]): NavGroup[] {
  const layout = useSidebarLayout()

  return useMemo(
    () =>
      navGroups
        .map((group) => ({
          ...group,
          items: filterNavItems(group.items, layout),
        }))
        .filter((group) => group.items.length > 0),
    [navGroups, layout]
  )
}

/**
 * Check whether a single route is enabled under the admin sidebar layout.
 * Used by entries outside the sidebar (e.g. profile dropdown wallet/security links).
 */
export function useIsSidebarModuleVisible(url: string): boolean {
  const layout = useSidebarLayout()
  return isSidebarUrlEnabled(url, layout)
}
