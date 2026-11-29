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
import {
  parseSidebarModulesAdmin,
  serializeSidebarModulesAdmin,
} from '@/features/system-settings/maintenance/config'
import { useAuthStore } from '@/stores/auth-store'

import { useSidebarConfig } from '../use-sidebar-config'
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
  admin?: object,
  user?: object,
  canConfigure = true,
  role = 1
) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(['community-status'], { enabled: true, name: '' })
  client.setQueryData(['filter-exemption', 1, 'status'], {
    available: true,
    state: 'ready',
  })
  client.setQueryData(['status'], {
    SidebarModulesAdmin: admin ? JSON.stringify(admin) : '',
  })
  useAuthStore.getState().auth.setUser({
    id: 1,
    username: 'alice',
    role,
    permissions: { sidebar_settings: canConfigure },
    sidebar_modules: user ? JSON.stringify(user) : '',
  })
  function Wrapper(props: { children: ReactNode }) {
    return (
      <QueryClientProvider client={client}>
        {props.children}
      </QueryClientProvider>
    )
  }
  const result = renderHook(
    () => useSidebarConfig(useSidebarData().navGroups),
    { wrapper: Wrapper }
  )
  return result
}

describe('permission group navigation', () => {
  it.each([
    [100, true, true],
    [10, true, false],
    [1, true, false],
    [100, false, false],
  ] as const)(
    'role %s and user module %s: visible %s',
    (role, enabled, visible) => {
      const { result } = sidebarFor(
        { admin: { enabled: true, user: enabled } },
        undefined,
        true,
        role
      )
      const parent = result.current
        .find((group) => group.id === 'admin')
        ?.items.find((item) => item.title === 'User management')
      if (visible) {
        expect(parent?.items).toEqual([
          { title: 'All users', url: '/users' },
          { title: 'Permission groups', url: '/users/permission-groups' },
        ])
      } else expect(parent).toBeUndefined()
    }
  )
})

describe('security sidebar visibility', () => {
  it.each([
    [true, true, true],
    [false, true, false],
    [true, false, false],
  ] as const)(
    'uses the site and personal switches for the exemption menu (%s, %s)',
    (site, personal, visible) => {
      const { result } = sidebarFor(
        { personal: { enabled: true, filter_exemption: site } },
        { personal: { enabled: true, filter_exemption: personal } }
      )
      expect(
        result.current
          .flatMap((group) => group.items)
          .some((item) => item.title === 'Temporary filter exemption')
      ).toBe(visible)
    }
  )
  it('old configurations show Security & Access immediately after Profile and keep API Keys', () => {
    const { result } = sidebarFor(
      { personal: { enabled: true, personal: true, topup: true } },
      { personal: { enabled: true, personal: true } }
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
    [{ personal: { enabled: true, security: false } }, undefined],
    [{ personal: { enabled: false } }, { personal: { security: true } }],
    [undefined, { personal: { enabled: true, security: false } }],
    [undefined, { personal: { enabled: false } }],
  ])(
    'admin or user disablement hides Security & Access (%j, %j)',
    (admin, user) => {
      const { result } = sidebarFor(admin, user)
      expect(
        result.current
          .flatMap((group) => group.items)
          .some((item) => item.title === 'Security & Access')
      ).toBe(false)
    }
  )
  it('users without sidebar configuration permission retain the admin view', () => {
    const { result } = sidebarFor(
      undefined,
      { personal: { security: false } },
      false
    )
    expect(
      result.current
        .flatMap((group) => group.items)
        .some((item) => item.title === 'Security & Access')
    ).toBe(true)
  })
})

describe('audit log sidebar entry', () => {
  it('admin settings default Audit Logs to visible and preserve its independent toggle when saved', () => {
    const config = parseSidebarModulesAdmin(
      '{"console":{"enabled":true,"log":true}}'
    )
    expect(config.console.audit).toBe(true)
    config.console.audit = false
    const saved = parseSidebarModulesAdmin(serializeSidebarModulesAdmin(config))
    const { result } = sidebarFor(saved)
    const titles = result.current
      .flatMap((group) => group.items)
      .map((item) => item.title)
    expect(titles).not.toContain('Audit Logs')
    expect(titles).toContain('Usage Logs')
  })

  it('legacy configurations show a separate Audit Logs link immediately after Usage Logs', () => {
    const { result } = sidebarFor(
      { console: { enabled: true, log: true } },
      { console: { enabled: true, log: true } }
    )
    const items =
      result.current.find((group) => group.id === 'general')?.items ?? []
    const usageIndex = items.findIndex((item) => item.title === 'Usage Logs')
    expect(items[usageIndex + 1]).toMatchObject({
      title: 'Audit Logs',
      url: '/usage-logs/audit',
    })
    const selected = items.filter((item) =>
      checkIsActive('/usage-logs/audit', item)
    )
    expect(selected.map((item) => item.title)).toEqual(['Audit Logs'])
  })

  it.each([
    [{ console: { enabled: true, audit: false } }, undefined],
    [{ console: { enabled: false } }, { console: { audit: true } }],
    [undefined, { console: { enabled: true, audit: false } }],
    [undefined, { console: { enabled: false } }],
  ])(
    'admin and personal visibility rules can hide Audit Logs (%j, %j)',
    (admin, user) => {
      const { result } = sidebarFor(admin, user)
      expect(
        result.current
          .flatMap((group) => group.items)
          .some((item) => item.title === 'Audit Logs')
      ).toBe(false)
    }
  )

  it('hiding Usage Logs does not hide the independently configured Audit Logs entry', () => {
    const { result } = sidebarFor({ console: { enabled: true, log: false } })
    const titles = result.current
      .flatMap((group) => group.items)
      .map((item) => item.title)
    expect(titles).not.toContain('Usage Logs')
    expect(titles).toContain('Audit Logs')
  })
})

describe('channel status sidebar visibility', () => {
  it('shows the new page for legacy configurations by default', () => {
    const { result } = sidebarFor({ console: { enabled: true, detail: true } })
    expect(
      result.current
        .flatMap((group) => group.items)
        .some((item) => 'url' in item && item.url === '/channel-status')
    ).toBe(true)
  })
  it('hides the page when the administrator disables the module', () => {
    const { result } = sidebarFor({
      console: { enabled: true, channel_status: false },
    })
    expect(
      result.current
        .flatMap((group) => group.items)
        .some((item) => 'url' in item && item.url === '/channel-status')
    ).toBe(false)
  })
})

describe('user activity sidebar entry', () => {
  it('legacy settings show User activity beside Users in the root admin menu', () => {
    const { result } = sidebarFor({
      admin: { enabled: true, user: true, setting: false },
    })
    const items =
      result.current.find((group) => group.id === 'admin')?.items ?? []
    const usersIndex = items.findIndex((item) => item.title === 'Users')
    expect(items[usersIndex + 1]).toMatchObject({
      title: 'User activity',
      url: '/checkin',
    })
    expect(resolveSidebarView('/checkin')).toBeNull()
    expect(
      items
        .filter((item) => checkIsActive('/checkin', item))
        .map((item) => item.title)
    ).toEqual(['User activity'])
  })

  it('saving the independent activity toggle hides its entry while keeping Users', () => {
    const config = parseSidebarModulesAdmin(
      '{"admin":{"enabled":true,"user":true}}'
    )
    expect(config.admin.checkin).toBe(true)
    config.admin.checkin = false
    const saved = parseSidebarModulesAdmin(serializeSidebarModulesAdmin(config))
    const { result } = sidebarFor(saved)
    const titles = result.current
      .find((group) => group.id === 'admin')
      ?.items.map((item) => item.title)
    expect(titles).not.toContain('User activity')
    expect(titles).toContain('Users')
  })
})

describe('community sidebar visibility', () => {
  it('shows community for legacy configurations and preserves its display toggle when saving', () => {
    const config = parseSidebarModulesAdmin('{}')
    const { result, unmount } = sidebarFor(config)
    expect(
      result.current
        .flatMap((group) => group.items)
        .some((item) => 'url' in item && item.url === '/community')
    ).toBe(true)
    unmount()
    config.chat.community = false
    const saved = parseSidebarModulesAdmin(
      serializeSidebarModulesAdmin(config, '/community')
    )
    const hidden = sidebarFor(saved)
    expect(
      hidden.result.current
        .flatMap((group) => group.items)
        .some((item) => 'url' in item && item.url === '/community')
    ).toBe(false)
    expect(
      hidden.result.current
        .flatMap((group) => group.items)
        .some((item) => 'url' in item && item.url === '/playground')
    ).toBe(true)
  })
  it('honors the chat section and personal community switches', () => {
    const { result, unmount } = sidebarFor({ chat: { enabled: false } })
    expect(result.current.some((group) => group.id === 'chat')).toBe(false)
    unmount()
    const narrowed = sidebarFor(undefined, { chat: { community: false } })
    expect(
      narrowed.result.current
        .flatMap((group) => group.items)
        .some((item) => 'url' in item && item.url === '/community')
    ).toBe(false)
  })
})

describe('check-in leaderboard sidebar entry', () => {
  it('shows the leaderboard to regular users and saves its independent visibility setting', () => {
    const config = parseSidebarModulesAdmin('{}')
    const { result, unmount } = sidebarFor(config)
    expect(
      result.current.find((group) => group.id === 'personal')?.items
    ).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          title: 'Check-in leaderboard',
          url: '/checkin-leaderboard',
        }),
      ])
    )
    unmount()
    config.personal.checkin_leaderboard = false
    const saved = parseSidebarModulesAdmin(serializeSidebarModulesAdmin(config))
    const hidden = sidebarFor(saved, {
      personal: { checkin_leaderboard: true },
    })
    expect(
      hidden.result.current
        .flatMap((group) => group.items)
        .map((item) => item.title)
    ).not.toContain('Check-in leaderboard')
    expect(
      hidden.result.current
        .flatMap((group) => group.items)
        .map((item) => item.title)
    ).toContain('Wallet')
  })
})
