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
import {
  createMemoryHistory,
  createRootRouteWithContext,
  createRoute,
  createRouter,
} from '@tanstack/react-router'
import {
  act,
  cleanup,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import {
  getAvailableConsolePages,
  getConsoleLandingForGuard,
  parseConsoleDefaultPage,
  resolveConsoleLanding,
} from '@/lib/console-landing'
import { ROLE } from '@/lib/roles'
import { updateSidebarItemAlias } from '@/lib/sidebar-modules'
import { Route as ConsoleRoute } from '@/routes/_authenticated/dashboard/index'
import { useAuthStore } from '@/stores/auth-store'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { parseSidebarLayout, serializeSidebarLayout } from '../config'
import { useSidebarEditorHistory } from '../sidebar-editor/use-sidebar-editor-history'
import { SidebarModulesSection } from '../sidebar-modules-section'

let client: QueryClient
let actions: HTMLDivElement
beforeEach(() => {
  client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  actions = document.createElement('div')
  document.body.append(actions)
  useAuthStore.getState().auth.setUser({
    id: 1,
    username: 'root',
    role: ROLE.SUPER_ADMIN,
    permissions: { sidebar_settings: false },
  })
})
afterEach(() => {
  cleanup()
  client.clear()
  actions.remove()
  useAuthStore.getState().auth.reset()
  window.localStorage.clear()
  vi.restoreAllMocks()
})

function renderSettings(communityEnabled: boolean, raw = '') {
  client.setQueryData(['status'], { SidebarModulesAdmin: raw || '{}' })
  client.setQueryData(['community-status'], {
    enabled: communityEnabled,
    name: '',
  })
  const layout = parseSidebarLayout(raw)
  render(
    <QueryClientProvider client={client}>
      <SettingsPageProvider actionsContainer={actions}>
        <SidebarModulesSection
          layout={layout}
          initialSerialized={serializeSidebarLayout(layout)}
        />
      </SettingsPageProvider>
    </QueryClientProvider>
  )
}

it('saves community as the default console destination together with v2 layout', async () => {
  const invalidateSpy = vi.spyOn(client, 'invalidateQueries')
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  const user = userEvent.setup()
  renderSettings(true)
  const select = screen.getByRole('combobox', { name: 'Default console page' })
  await user.selectOptions(select, '/community')
  expect(
    screen.getByRole('button', { name: 'Community chat', current: 'page' })
  ).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Save sidebar modules' }))
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  const request = put.mock.calls[0][1] as { key: string; value: string }
  expect(request.key).toBe('SidebarModulesAdmin')
  const saved = JSON.parse(request.value)
  expect(saved).toMatchObject({
    version: 2,
    default_page: '/community',
  })
  expect(resolveConsoleLanding(request.value, { role: ROLE.USER }, true)).toBe(
    '/community'
  )
  await waitFor(() =>
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['status'] })
  )
})

it('disables community as a destination when off and restores default layout via confirmation dialog', async () => {
  const user = userEvent.setup()
  renderSettings(false)
  expect(screen.getByRole('option', { name: 'Community chat' })).toBeDisabled()
  client.setQueryData(['community-status'], { enabled: true })
  await waitFor(() =>
    expect(screen.getByRole('option', { name: 'Community chat' })).toBeEnabled()
  )
  await user.click(screen.getByRole('switch', { name: 'Community chat' }))
  expect(screen.getByRole('option', { name: 'Community chat' })).toBeDisabled()

  await user.click(screen.getByRole('button', { name: 'Reset to default' }))
  const dialog = await screen.findByRole('alertdialog')
  await user.click(
    within(dialog).getByRole('button', { name: 'Reset to default' })
  )
  expect(screen.getByRole('switch', { name: 'Community chat' })).toBeChecked()
  expect(
    screen.getByRole('combobox', { name: 'Default console page' })
  ).toHaveValue('/dashboard/overview')
})

it('supports custom group creation, cross-group item move, menu alias live preview, and undo/redo', async () => {
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  const user = userEvent.setup()
  renderSettings(true)

  // Add a custom group
  const newGroupInput = screen.getByLabelText('Add custom group')
  await user.click(screen.getByRole('switch', { name: 'API Keys' }))
  await user.type(newGroupInput, 'AI Studio')
  await user.click(screen.getByRole('button', { name: 'Add group' }))
  expect(screen.getByTestId('sidebar-group-card-custom_1')).toBeInTheDocument()
  expect(newGroupInput).toHaveValue('')
  expect(screen.getByLabelText('Display alias')).toHaveValue('AI Studio')

  // Select Playground item and set alias + move to custom group
  await user.click(
    within(screen.getByTestId('sidebar-item-row-playground')).getByRole(
      'button',
      { name: 'Edit Playground' }
    )
  )
  const aliasInput = screen.getByLabelText('Menu display alias')
  await user.clear(aliasInput)
  await user.type(aliasInput, 'Model Lab')

  const targetGroupSelect = screen.getByLabelText('Target group')
  await user.selectOptions(targetGroupSelect, 'custom_1')

  // Verify item moved to custom group and live preview shows the alias
  expect(
    within(screen.getByTestId('sidebar-group-card-custom_1')).getByTestId(
      'sidebar-item-row-playground'
    )
  ).toBeInTheDocument()
  expect(screen.getAllByText('Model Lab').length).toBeGreaterThanOrEqual(2)

  // Undo moves it back out of custom group; Redo restores it
  await user.click(screen.getByRole('button', { name: 'Undo' }))
  expect(
    within(screen.getByTestId('sidebar-group-card-custom_1')).queryByTestId(
      'sidebar-item-row-playground'
    )
  ).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Redo' }))
  expect(
    within(screen.getByTestId('sidebar-group-card-custom_1')).getByTestId(
      'sidebar-item-row-playground'
    )
  ).toBeInTheDocument()

  // System Settings remains locked on
  expect(
    screen.getByRole('switch', { name: 'System Settings' })
  ).toHaveAttribute('aria-disabled', 'true')

  // Save persists V2 JSON with custom group + moved item + alias
  await user.click(screen.getByRole('button', { name: 'Save sidebar modules' }))
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  const saved = JSON.parse(
    (put.mock.calls[0][1] as { value: string }).value
  ) as {
    version: number
    groups: {
      id: string
      alias?: string
      items: { id: string; alias?: string }[]
    }[]
  }
  const customGroup = saved.groups.find((g) => g.id === 'custom_1')
  expect(customGroup).toMatchObject({
    id: 'custom_1',
    alias: 'AI Studio',
    items: [{ id: 'playground', alias: 'Model Lab' }],
  })
})

it('retains the selected destination when saving fails', async () => {
  vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: false, message: 'storage unavailable' },
  })
  const user = userEvent.setup()
  renderSettings(true)
  await user.selectOptions(
    screen.getByRole('combobox', { name: 'Default console page' }),
    '/community'
  )
  await user.click(screen.getByRole('button', { name: 'Save sidebar modules' }))
  await waitFor(() =>
    expect(
      screen.getByRole('button', { name: 'Save sidebar modules' })
    ).toBeEnabled()
  )
  expect(
    screen.getByRole('combobox', { name: 'Default console page' })
  ).toHaveValue('/community')
})

it('keeps newer draft edits when the saved layout is refetched', () => {
  const original = parseSidebarLayout('')
  const saved = updateSidebarItemAlias(original, 'keys', 'Tokens')
  const { result, rerender } = renderHook(
    (layout) => useSidebarEditorHistory(layout, serializeSidebarLayout(layout)),
    { initialProps: original }
  )
  act(() => result.current.commit(() => saved))
  const edited = updateSidebarItemAlias(saved, 'keys', 'My tokens')
  act(() => result.current.commit(() => edited))
  rerender(saved)
  expect(result.current.layout).toEqual(edited)
  expect(result.current.isDirty).toBe(true)
  act(() => result.current.undo())
  expect(result.current.isDirty).toBe(false)
})

it('previews only configured chat presets and hides their otherwise empty group', async () => {
  const user = userEvent.setup()
  renderSettings(
    false,
    JSON.stringify({
      version: 2,
      groups: [
        {
          id: 'clients',
          alias: 'My clients',
          enabled: true,
          items: [{ id: 'chat_presets', alias: 'Chat apps', enabled: true }],
        },
      ],
    })
  )
  const preview = within(screen.getByRole('region', { name: 'Live preview' }))
  expect(preview.queryByText('My clients')).not.toBeInTheDocument()
  await user.click(
    preview.getByRole('switch', { name: 'Include dynamic modules' })
  )
  expect(preview.getByText('My clients')).toBeVisible()
  await user.click(
    preview.getByRole('switch', { name: 'Include dynamic modules' })
  )
  client.setQueryData<Record<string, unknown>>(['status'], (status) => ({
    ...status,
    chats: [{ WebApp: 'https://example.com' }, { OtherApp: 'fluent://' }],
  }))
  await user.click(await preview.findByRole('button', { name: 'Chat apps' }))
  expect(preview.getByText('WebApp')).toBeVisible()
  expect(preview.queryByText('OtherApp')).not.toBeInTheDocument()
})

it('moves an item only on a valid drop and leaves groups it passed over unchanged', async () => {
  const user = userEvent.setup()
  renderSettings(false, '{"console":{"enabled":false}}')
  const admin = screen.getByTestId('sidebar-group-card-admin')
  const consoleGroup = screen.getByTestId('sidebar-group-card-console')
  const personal = screen.getByTestId('sidebar-group-card-personal')
  const row = screen.getByTestId('sidebar-item-row-system_settings')
  const handle = within(row).getByRole('button', {
    name: 'Drag System Settings',
  })
  vi.spyOn(row, 'getBoundingClientRect').mockReturnValue(
    new DOMRect(0, 0, 90, 20)
  )
  vi.spyOn(consoleGroup, 'getBoundingClientRect').mockReturnValue(
    new DOMRect(0, 50, 90, 20)
  )
  vi.spyOn(personal, 'getBoundingClientRect').mockReturnValue(
    new DOMRect(0, 100, 90, 20)
  )
  for (const dropY of [200, 110]) {
    fireEvent.pointerDown(handle, {
      isPrimary: true,
      button: 0,
      clientX: 10,
      clientY: 10,
    })
    fireEvent.pointerMove(document, { clientX: 10, clientY: 20 })
    fireEvent.pointerMove(document, { clientX: 10, clientY: 60 })
    fireEvent.pointerMove(document, { clientX: 10, clientY: dropY })
    fireEvent.pointerUp(document, { clientX: 10, clientY: dropY })
    expect(
      within(consoleGroup).getByRole('switch', { name: 'Toggle group General' })
    ).not.toBeChecked()
    expect(
      within(dropY === 200 ? admin : personal).getByTestId(
        'sidebar-item-row-system_settings'
      )
    ).toBeInTheDocument()
  }
  await user.click(screen.getByRole('button', { name: 'Undo' }))
  expect(
    within(admin).getByTestId('sidebar-item-row-system_settings')
  ).toBeInTheDocument()
  expect(
    screen.getByRole('button', { name: 'Save sidebar modules' })
  ).toBeDisabled()
})

it('applies the same Unicode alias limit when editing and saving', async () => {
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  const user = userEvent.setup()
  renderSettings(false)
  const alias = screen.getByLabelText('Menu display alias')
  await user.click(alias)
  await user.paste(`\u0080${'🌟'.repeat(33)}`)
  expect(alias).toHaveValue('🌟'.repeat(32))
  await user.click(screen.getByRole('button', { name: 'Save sidebar modules' }))
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  const saved = (put.mock.calls[0][1] as { value: string }).value
  expect(saved).toContain('🌟'.repeat(32))
  expect(saved).not.toContain('\u0080')
})

it.each([
  '',
  'null',
  'invalid',
  '{"default_page":"https://example.com"}',
  '{"default_page":"//example.com"}',
  '{"default_page":"/dashboard"}',
  '{"default_page":"/sign-in"}',
])(
  'falls back to overview for a legacy or invalid default setting: %s',
  (raw) => {
    expect(parseConsoleDefaultPage(raw)).toBe('/dashboard/overview')
    expect(resolveConsoleLanding(raw, { role: ROLE.USER }, true)).toBe(
      '/dashboard/overview'
    )
  }
)

it('falls back when community is disabled or hidden by admin', () => {
  const enabled = JSON.stringify({
    default_page: '/community',
    chat: { enabled: true, community: true },
  })
  expect(resolveConsoleLanding(enabled, { role: ROLE.USER }, false)).toBe(
    '/dashboard/overview'
  )
  expect(resolveConsoleLanding(enabled, { role: ROLE.USER }, true)).toBe(
    '/community'
  )
  expect(
    resolveConsoleLanding(
      '{"default_page":"/community","chat":{"enabled":false}}',
      {},
      true
    )
  ).toBe('/dashboard/overview')
})

it('limits administrative destinations by role and uses a reachable fallback if overview is hidden', () => {
  const config = JSON.stringify({ default_page: '/system-info' })
  expect(resolveConsoleLanding(config, { role: ROLE.USER }, false)).toBe(
    '/dashboard/overview'
  )
  expect(resolveConsoleLanding(config, { role: ROLE.ADMIN }, false)).toBe(
    '/dashboard/overview'
  )
  expect(resolveConsoleLanding(config, { role: ROLE.SUPER_ADMIN }, false)).toBe(
    '/system-info'
  )
  expect(
    getAvailableConsolePages('{}', { role: ROLE.USER }, true).some(
      (page) => page.url === '/users'
    )
  ).toBe(false)
  expect(
    resolveConsoleLanding(
      '{"console":{"enabled":false},"chat":{"enabled":false}}',
      { role: ROLE.USER },
      false
    )
  ).toBe('/wallet')
  expect(
    resolveConsoleLanding(
      '{"console":{"enabled":false},"chat":{"enabled":false},"personal":{"enabled":false},"admin":{"enabled":false}}',
      { role: ROLE.SUPER_ADMIN },
      false
    )
  ).toBe('/profile')
})

it('allows the combined task logs destination while either legacy task flag is enabled', () => {
  expect(
    resolveConsoleLanding(
      '{"default_page":"/usage-logs/task","console":{"task":false}}',
      { role: ROLE.USER },
      false
    )
  ).toBe('/usage-logs/task')
  const config = JSON.stringify({
    default_page: '/usage-logs/task',
    console: { enabled: true, task: false, midjourney: true },
  })
  expect(resolveConsoleLanding(config, { role: ROLE.USER }, false)).toBe(
    '/usage-logs/task'
  )
  const bothOff = JSON.stringify({
    default_page: '/usage-logs/task',
    console: { enabled: true, task: false, midjourney: false },
  })
  expect(resolveConsoleLanding(bothOff, { role: ROLE.USER }, false)).toBe(
    '/dashboard/overview'
  )
})

it('refreshes invalidated settings before resolving console entry and reuses fresh status queries', async () => {
  client.setQueryData(['status'], { SidebarModulesAdmin: '{}' })
  await client.invalidateQueries({ queryKey: ['status'] })
  const get = vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: {
      success: true,
      data:
        url === '/api/status'
          ? { SidebarModulesAdmin: '{"default_page":"/community"}' }
          : { enabled: true },
    },
  }))
  expect(await getConsoleLandingForGuard(client, { role: ROLE.USER })).toBe(
    '/community'
  )
  expect(await getConsoleLandingForGuard(client, { role: ROLE.USER })).toBe(
    '/community'
  )
  expect(get).toHaveBeenCalledTimes(2)
  await client.invalidateQueries({ queryKey: ['community-status'] })
  get.mockRejectedValueOnce(new Error('chat unavailable'))
  expect(await getConsoleLandingForGuard(client, { role: ROLE.USER })).toBe(
    '/dashboard/overview'
  )
})

it('checks community availability when it is the first visible fallback', async () => {
  client.setQueryData(['status'], {
    SidebarModulesAdmin: '{"console":{"detail":false}}',
  })
  client.setQueryData(['community-status'], { enabled: true })
  expect(await getConsoleLandingForGuard(client, { role: ROLE.USER })).toBe(
    '/community'
  )
  client.setQueryData(['community-status'], { enabled: false })
  expect(await getConsoleLandingForGuard(client, { role: ROLE.USER })).toBe(
    '/playground'
  )
})

it.each([
  ['/dashboard/overview', true, '/dashboard/overview'],
  ['/dashboard/models', true, '/dashboard/models'],
  ['/community', true, '/community'],
  ['/community', false, '/dashboard/overview'],
  ['/usage-logs/common', true, '/usage-logs/common'],
  ['/usage-logs/task', true, '/usage-logs/task'],
  ['/usage-logs/audit', true, '/usage-logs/audit'],
  ['/models/metadata', true, '/models/metadata'],
] as const)(
  'preloads default %s (community enabled: %s) and resolves %s without a redirect cycle',
  async (defaultPage, communityEnabled, destination) => {
    client.setQueryData(['status'], {
      SidebarModulesAdmin: JSON.stringify({ default_page: defaultPage }),
    })
    client.setQueryData(['community-status'], { enabled: communityEnabled })
    const visited = new Set<string>()
    const root = createRootRouteWithContext<{ queryClient: QueryClient }>()({
      beforeLoad: ({ location, preload }) => {
        if (!preload) return
        if (visited.has(location.pathname)) {
          throw new Error('Console preload redirected back to itself')
        }
        visited.add(location.pathname)
      },
    })
    const consoleRoute = createRoute({
      getParentRoute: () => root,
      path: '/dashboard',
      beforeLoad: ConsoleRoute.options.beforeLoad as (options: {
        context: { queryClient: QueryClient }
      }) => Promise<never>,
    })
    const overview = createRoute({
      getParentRoute: () => root,
      path: '/dashboard/$section',
    })
    const community = createRoute({
      getParentRoute: () => root,
      path: '/community',
    })
    const logs = createRoute({
      getParentRoute: () => root,
      path: '/usage-logs/$section',
    })
    const models = createRoute({
      getParentRoute: () => root,
      path: '/models/$section',
    })
    const router = createRouter({
      routeTree: root.addChildren([
        consoleRoute,
        overview,
        community,
        logs,
        models,
      ]),
      history: createMemoryHistory({ initialEntries: ['/'] }),
      context: { queryClient: client },
      defaultPreload: 'intent',
      defaultPreloadStaleTime: 0,
    })

    const matches = await router.preloadRoute({ to: '/dashboard' })
    expect(matches?.at(-1)?.pathname).toBe(destination)
    expect(matches?.at(-1)?.status).toBe('success')
    expect(router.state.location.pathname).toBe('/')
  }
)

it('saves the check-in leaderboard visibility switch in sidebar module settings', async () => {
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  const user = userEvent.setup()
  renderSettings(true)
  await user.click(screen.getByRole('switch', { name: 'Check-in leaderboard' }))
  await user.click(screen.getByRole('button', { name: 'Save sidebar modules' }))
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  const request = put.mock.calls[0][1] as { key: string; value: string }
  expect(request.key).toBe('SidebarModulesAdmin')
  const saved = JSON.parse(request.value) as {
    version: number
    groups: { id: string; items: { id: string; enabled: boolean }[] }[]
  }
  const personal = saved.groups.find((g) => g.id === 'personal')
  const leaderboard = personal?.items.find(
    (i) => i.id === 'checkin_leaderboard'
  )
  expect(leaderboard?.enabled).toBe(false)
})
