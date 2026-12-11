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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { resolveSidebarView } from '@/components/layout/lib/sidebar-view-registry'
import { checkIsActive } from '@/components/layout/lib/url-utils'
import { ROLE } from '@/lib/roles'
import {
  addCustomSidebarGroup,
  createDefaultSidebarLayout,
  moveSidebarItem,
  parseSidebarLayout,
  reorderSidebarGroups,
  serializeSidebarLayout,
  toggleSidebarItem,
  updateSidebarGroupAlias,
  updateSidebarItemAlias,
} from '@/lib/sidebar-modules'
import { useAuthStore } from '@/stores/auth-store'

import { useSidebarData } from '../use-sidebar-data'

beforeEach(() => {
  vi.stubGlobal('localStorage', {
    getItem: () => null,
    setItem: () => undefined,
    removeItem: () => undefined,
  })
})

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  useAuthStore.getState().auth.reset()
})

function sidebarFor(
  admin?: object | string,
  role: number = ROLE.USER,
  legacyUserSidebar?: object,
  canReadPortrait = false
) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(['community-status'], { enabled: true, name: '' })
  client.setQueryData(['filter-exemption', 1, 'status'], {
    available: true,
    state: 'ready',
  })
  let rawAdmin = ''
  if (typeof admin === 'string') {
    rawAdmin = admin
  } else if (admin) {
    rawAdmin = JSON.stringify(admin)
  }
  client.setQueryData(['status'], {
    SidebarModulesAdmin: rawAdmin,
  })
  useAuthStore.getState().auth.setUser({
    id: 1,
    username: 'alice',
    role,
    permissions: {
      sidebar_settings: false,
      admin_permissions: { user_portrait: { read: canReadPortrait } },
    },
    sidebar_modules: legacyUserSidebar ? JSON.stringify(legacyUserSidebar) : '',
  })
  function Wrapper(props: { children: ReactNode }) {
    return (
      <QueryClientProvider client={client}>
        {props.children}
      </QueryClientProvider>
    )
  }
  return renderHook(() => useSidebarData().navGroups, { wrapper: Wrapper })
}

describe('permission group navigation', () => {
  it.each([
    [ROLE.SUPER_ADMIN, true, true],
    [ROLE.ADMIN, true, false],
    [ROLE.USER, true, false],
    [ROLE.SUPER_ADMIN, false, false],
  ] as const)(
    'role %s and user module %s: visible %s',
    (role, enabled, visible) => {
      const { result } = sidebarFor(
        { admin: { enabled: true, user: enabled } },
        role
      )
      const parent = result.current
        .find((group) => group.id === 'admin')
        ?.items.find((item) => item.title === 'User management')
      if (visible) {
        expect(parent?.items).toEqual([
          { title: 'All users', url: '/users' },
          { title: 'User portrait', url: '/users/portrait' },
          { title: 'Permission groups', url: '/users/permission-groups' },
        ])
      } else {
        expect(parent).toBeUndefined()
      }
    }
  )
})

describe('user portrait navigation', () => {
  it.each([
    [ROLE.SUPER_ADMIN, false, true],
    [ROLE.ADMIN, true, true],
    [ROLE.ADMIN, false, false],
    [ROLE.USER, true, false],
  ] as const)(
    'role %s with assignment %s exposes the portrait link %s',
    (role, granted, expected) => {
      const { result } = sidebarFor(
        { admin: { enabled: true, user: true } },
        role,
        undefined,
        granted
      )

      expect(
        result.current
          .flatMap((group) => group.items)
          .some((item) =>
            item.items?.some((child) => child.url === '/users/portrait')
          )
      ).toBe(expected)
    }
  )
})

describe('legacy v1 configuration compatibility and single-layer admin authority', () => {
  it('shows Security & Access after Profile and ignores legacy user sidebar_modules overrides', () => {
    const { result } = sidebarFor(
      { personal: { enabled: true, personal: true, topup: true } },
      ROLE.USER,
      { personal: { enabled: true, security: false } }
    )
    expect(
      result.current
        .find((group) => group.id === 'personal')
        ?.items.map((item) => item.title)
    ).toEqual([
      'Wallet',
      'Profile',
      'Security & Access',
      'Check-in leaderboard',
    ])
    expect(
      result.current
        .flatMap((group) => group.items)
        .some((item) => item.title === 'API Keys')
    ).toBe(true)
  })

  it.each([
    [{ personal: { enabled: true, security: false } }],
    [{ personal: { enabled: false } }],
  ])('admin disablement hides Security & Access (%j)', (admin) => {
    const { result } = sidebarFor(admin)
    expect(
      result.current
        .flatMap((group) => group.items)
        .some((item) => item.title === 'Security & Access')
    ).toBe(false)
  })

  it('respects admin switch for temporary filter exemption', () => {
    const enabled = sidebarFor({
      personal: { enabled: true, filter_exemption: true },
    })
    expect(
      enabled.result.current
        .flatMap((group) => group.items)
        .some((item) => item.title === 'Temporary filter exemption')
    ).toBe(true)
    enabled.unmount()

    const disabled = sidebarFor({
      personal: { enabled: true, filter_exemption: false },
    })
    expect(
      disabled.result.current
        .flatMap((group) => group.items)
        .some((item) => item.title === 'Temporary filter exemption')
    ).toBe(false)
  })

  it('keeps Audit Logs after Usage Logs in legacy configs and preserves independent toggle in V2', () => {
    const legacy = sidebarFor({ console: { enabled: true, log: true } })
    const items =
      legacy.result.current.find((group) => group.id === 'console')?.items ?? []
    const usageIndex = items.findIndex((item) => item.title === 'Usage Logs')
    expect(items[usageIndex + 1]).toMatchObject({
      title: 'Audit Logs',
      url: '/usage-logs/audit',
    })
    const selected = items.filter((item) =>
      checkIsActive('/usage-logs/audit', item)
    )
    expect(selected.map((item) => item.title)).toEqual(['Audit Logs'])
    legacy.unmount()

    const parsed = parseSidebarLayout('{"console":{"enabled":true,"log":true}}')
    const updated = toggleSidebarItem(parsed, 'audit_logs', false)
    const { result } = sidebarFor(serializeSidebarLayout(updated))
    const titles = result.current
      .flatMap((group) => group.items)
      .map((item) => item.title)
    expect(titles).not.toContain('Audit Logs')
    expect(titles).toContain('Usage Logs')
  })

  it('shows channel status, user activity, community, and check-in leaderboard in default layout', () => {
    const { result } = sidebarFor('{}', ROLE.ADMIN)
    const allItems = result.current.flatMap((group) => group.items)
    expect(
      allItems.some((item) => 'url' in item && item.url === '/channel-status')
    ).toBe(true)
    expect(
      allItems.some((item) => 'url' in item && item.url === '/community')
    ).toBe(true)
    expect(
      allItems.some(
        (item) => 'url' in item && item.url === '/checkin-leaderboard'
      )
    ).toBe(true)

    const adminItems =
      result.current.find((group) => group.id === 'admin')?.items ?? []
    const usersIndex = adminItems.findIndex((item) => item.title === 'Users')
    expect(adminItems[usersIndex + 1]).toMatchObject({
      title: 'User activity',
      url: '/checkin',
    })
    expect(resolveSidebarView('/checkin')).toBeNull()
  })
})

describe('v2 low-code layout ordering, cross-group moves, and aliases', () => {
  it('keeps hidden admin entries hidden when publishing a legacy layout', () => {
    const layout = parseSidebarLayout('{"admin":{"enabled":false}}')
    const published = serializeSidebarLayout(
      updateSidebarItemAlias(layout, 'profile', 'Account')
    )
    const { result } = sidebarFor(published, ROLE.SUPER_ADMIN)
    expect(
      result.current
        .find((group) => group.id === 'admin')
        ?.items.map((item) => item.id)
    ).toEqual(['system_settings'])
  })

  it('treats prototype names as ordinary custom group IDs, never as built-in item IDs', () => {
    const parsed = parseSidebarLayout(
      JSON.stringify({
        version: 2,
        groups: [
          {
            id: 'constructor',
            alias: 'Tools',
            enabled: true,
            items: [
              { id: 'toString', enabled: true },
              { id: 'keys', enabled: true },
            ],
          },
        ],
      })
    )
    expect(parsed.groups[0]).toEqual({
      id: 'constructor',
      alias: 'Tools',
      enabled: true,
      items: [{ id: 'keys', enabled: true }],
    })
  })

  it('applies custom group order, cross-group moves, display aliases, and role filtering', () => {
    let layout = createDefaultSidebarLayout()
    const created = addCustomSidebarGroup(layout, 'AI Workspace')
    layout = created.layout
    const customGroupId = created.groupId
    expect(customGroupId).toBeTruthy()
    if (!customGroupId) throw new Error('Expected custom group id')

    // Move a regular user item and a super-admin item into the custom group
    layout = moveSidebarItem(layout, 'playground', customGroupId)
    layout = moveSidebarItem(layout, 'system_info', customGroupId)
    // Put custom group first
    layout = reorderSidebarGroups(layout, layout.groups.length - 1, 0)
    // Define aliases for both group and items
    layout = updateSidebarItemAlias(layout, 'playground', 'Model Lab')
    layout = updateSidebarGroupAlias(layout, 'console', 'Operations')

    const serialized = serializeSidebarLayout(layout)

    // Regular user sees custom group first with aliased Playground, but NOT Super Admin's System Info
    const userView = sidebarFor(serialized, ROLE.USER)
    expect(userView.result.current[0]).toMatchObject({
      id: customGroupId,
      title: 'AI Workspace',
    })
    expect(userView.result.current[0].items.map((i) => i.title)).toEqual([
      'Model Lab',
    ])
    expect(
      userView.result.current.find((g) => g.id === 'console')?.title
    ).toBe('Operations')
    userView.unmount()

    // Super Admin sees both Model Lab and System Info in the custom group
    const rootView = sidebarFor(serialized, ROLE.SUPER_ADMIN)
    expect(rootView.result.current[0].items.map((i) => i.title)).toEqual([
      'Model Lab',
      'System Info',
    ])
  })

  it('hides custom groups containing only admin items when viewed by regular users', () => {
    let layout = createDefaultSidebarLayout()
    const created = addCustomSidebarGroup(layout, 'Ops Only')
    layout = created.layout
    const customGroupId = created.groupId
    expect(customGroupId).toBeTruthy()
    if (!customGroupId) throw new Error('Expected custom group id')
    layout = moveSidebarItem(layout, 'channels', customGroupId)

    const serialized = serializeSidebarLayout(layout)
    const userView = sidebarFor(serialized, ROLE.USER)
    expect(
      userView.result.current.some((g) => g.id === created.groupId)
    ).toBe(false)
    userView.unmount()

    const adminView = sidebarFor(serialized, ROLE.ADMIN)
    expect(
      adminView.result.current.find((g) => g.id === created.groupId)?.items.map(
        (i) => i.title
      )
    ).toEqual(['Channels'])
  })

  it('reconciles newly added built-in entries missing from an older V2 payload', () => {
    const partialV2 = JSON.stringify({
      version: 2,
      default_page: '/dashboard/overview',
      groups: [
        {
          id: 'chat',
          enabled: true,
          items: [{ id: 'playground', enabled: true }],
        },
      ],
    })
    const parsed = parseSidebarLayout(partialV2)
    const allIds = parsed.groups.flatMap((g) => g.items.map((i) => i.id))
    expect(allIds).toContain('playground')
    expect(allIds).toContain('overview')
    expect(allIds).toContain('system_settings')
  })

  it('keeps all configured groups publishable when reconciling a full layout', () => {
    const groups = Array.from({ length: 20 }, (_, index) => ({
      id: `custom_${index}`,
      alias: `Group ${index}`,
      enabled: true,
      items: [],
    }))
    const parsed = parseSidebarLayout(JSON.stringify({ version: 2, groups }))
    expect(parsed.groups.map((group) => group.id)).toEqual(
      groups.map((group) => group.id)
    )
    expect(
      parsed.groups.flatMap((group) => group.items.map((item) => item.id))
    ).toContain('system_settings')
    expect(parseSidebarLayout(serializeSidebarLayout(parsed))).toEqual(parsed)
  })
})
