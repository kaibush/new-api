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
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import {
  act,
  cleanup,
  render,
  screen,
  within,
  waitFor,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18next from 'i18next'
import { useState } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { ThemeProvider } from '@/context/theme-provider'
import { ModelsQuickFilter } from '@/features/dashboard/components/models/models-filter-dialog'
import { getDashboardPresetRange } from '@/features/dashboard/lib/filters'
import type { UserChartsFilters } from '@/features/dashboard/types'
import { api } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { UserCharts } from '../user-charts'

// VChart's canvas renderer is a browser boundary; preserve the generated labels.
vi.mock('@visactor/react-vchart', () => ({
  VChart: (props: { spec: { data: { values: { User: string }[] }[] } }) => (
    <div role='img' aria-label='User trend'>
      {[...new Set(props.spec.data[0].values.map((row) => row.User))].join(
        ', '
      )}
    </div>
  ),
}))

vi.mock('@visactor/vchart', () => ({
  ThemeManager: { setCurrentTheme: vi.fn() },
}))

const client = new QueryClient({
  defaultOptions: { queries: { retry: false } },
})
function Fixture() {
  const [dateRange, setDateRange] = useState(() => getDashboardPresetRange('7'))
  const [filters, setFilters] = useState<UserChartsFilters>({
    timeGranularity: 'day',
    topUserLimit: 10,
  })
  return (
    <QueryClientProvider client={client}>
      <ThemeProvider>
        <ModelsQuickFilter
          filters={dateRange}
          onFiltersChange={setDateRange}
          showUsername={false}
        />
        <UserCharts
          filters={filters}
          dateRange={dateRange}
          onFiltersChange={setFilters}
        />
      </ThemeProvider>
    </QueryClientProvider>
  )
}

beforeEach(() => {
  i18next.options.nsSeparator = false
})

afterEach(async () => {
  i18next.options.nsSeparator = ':'
  cleanup()
  client.clear()
  useAuthStore.getState().auth.reset()
  localStorage.clear()
  await i18next.changeLanguage('en')
})

it('switches metrics and responds to locale changes without fetching the same period again', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: [
        {
          username: 'bob',
          created_at: 1767225600,
          quota: 500000,
          token_used: 1500,
        },
      ],
    },
  })
  const user = userEvent.setup()
  render(<Fixture />)
  expect(
    await screen.findByRole('table', { name: 'User Consumption Ranking' })
  ).toBeVisible()
  await user.selectOptions(
    screen.getByRole('combobox', { name: 'Usage Metric' }),
    'tokens'
  )
  const table = screen.getByRole('table', { name: 'User Token Ranking' })
  expect(within(table).getByText('1,500')).toBeVisible()
  expect(api.get).toHaveBeenCalledTimes(1)
  await act(async () => {
    await i18next.changeLanguage('vi')
  })
  expect(within(table).getByText('1.500')).toBeVisible()
  screen.getByRole('combobox', { name: 'Usage Metric' }).focus()
  await user.keyboard('{Tab}')
  expect(
    screen.getByRole('combobox', { name: 'Time Granularity' })
  ).toHaveFocus()
})

it('shows the empty state when the selected period has no users', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({ data: { success: true, data: [] } })
  render(<Fixture />)
  expect(await screen.findByText('No data available')).toBeVisible()
  expect(screen.queryByRole('table')).not.toBeInTheDocument()
})

it('changes the trend granularity without changing the selected date range', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({ data: { success: true, data: [] } })
  const user = userEvent.setup()
  render(<Fixture />)
  await screen.findByText('No data available')
  await user.selectOptions(
    screen.getByRole('combobox', { name: 'Time Granularity' }),
    'week'
  )
  expect(screen.getByRole('tab', { name: '7 Days' })).toHaveAttribute(
    'aria-selected',
    'true'
  )
  expect(
    screen.getByRole('combobox', { name: 'Time Granularity' })
  ).toHaveValue('week')
  expect(api.get).toHaveBeenCalledTimes(1)
  await user.click(screen.getByRole('tab', { name: '14 Days' }))
  await waitFor(() => expect(api.get).toHaveBeenCalledTimes(2))
  const request = vi.mocked(api.get).mock.calls[1][1]?.params
  expect(request.end_timestamp - request.start_timestamp).toBe(14 * 86400)
  expect(
    screen.getByRole('combobox', { name: 'Time Granularity' })
  ).toHaveValue('week')
})

it('shows exactly the selected top users in both ranking and trend and reports fewer available users', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: [
        {
          username: 'alice',
          created_at: 1767225600,
          token_used: 600,
          quota: 0,
        },
        { username: 'bob', created_at: 1767225600, token_used: 500, quota: 0 },
        {
          username: 'carol',
          created_at: 1767225600,
          token_used: 400,
          quota: 0,
        },
        { username: 'dave', created_at: 1767225600, token_used: 300, quota: 0 },
        { username: 'eve', created_at: 1767225600, token_used: 200, quota: 0 },
        {
          username: 'frank',
          created_at: 1767225600,
          token_used: 100,
          quota: 500000,
        },
        {
          username: 'alice',
          created_at: 1767312000,
          token_used: 100,
          quota: 0,
        },
      ],
    },
  })
  const user = userEvent.setup()
  render(<Fixture />)
  await screen.findByRole('table')
  await user.selectOptions(
    screen.getByRole('combobox', { name: 'Usage Metric' }),
    'tokens'
  )
  await user.selectOptions(
    screen.getByRole('combobox', { name: 'Users to display' }),
    '5'
  )
  const table = screen.getByRole('table')
  expect(within(table).getAllByRole('row')).toHaveLength(6)
  expect(within(table).queryByText('frank')).not.toBeInTheDocument()
  expect(screen.getByRole('img', { name: 'User trend' })).toHaveTextContent(
    /^alice, bob, carol, dave, eve$/
  )
  expect(screen.getByRole('status')).toHaveTextContent('Showing 5 of 6 users')
  expect(screen.getByText('2,200')).toBeVisible()
  expect(screen.getByText('2,100')).toBeVisible()
  await user.selectOptions(
    screen.getByRole('combobox', { name: 'Users to display' }),
    '20'
  )
  expect(within(table).getAllByRole('row')).toHaveLength(7)
  expect(screen.getByRole('status')).toHaveTextContent('Showing 6 of 6 users')
  await user.selectOptions(
    screen.getByRole('combobox', { name: 'Users to display' }),
    '5'
  )
  await user.selectOptions(
    screen.getByRole('combobox', { name: 'Usage Metric' }),
    'quota'
  )
  expect(within(table).getAllByRole('row')[1]).toHaveTextContent('frank')
  expect(screen.getByRole('img', { name: 'User trend' })).toHaveTextContent(
    /^frank, alice, bob, carol, dave$/
  )
  expect(api.get).toHaveBeenCalledTimes(1)
})

it('preserves long usernames and places filters in a responsive grid without horizontal scrolling', async () => {
  const username = 'a-very-long-user-name-that-must-remain-readable-on-mobile'
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: [{ username, created_at: 1767225600, token_used: 807902277 }],
    },
  })
  const user = userEvent.setup()
  render(<Fixture />)
  const table = await screen.findByRole('table')
  await user.selectOptions(
    screen.getByRole('combobox', { name: 'Usage Metric' }),
    'tokens'
  )
  expect(within(table).getByText(username)).toHaveClass(
    'break-all',
    'whitespace-normal'
  )
  const value = within(table).getByText('807,902,277')
  expect(value.closest('.truncate')).toBeNull()
  expect(value.closest('td')).toHaveClass('whitespace-normal', 'break-all')
  expect(screen.getByText('All users total').closest('dl')).toHaveClass(
    'grid-cols-1',
    'sm:grid-cols-2'
  )
  const ranking = screen.getByRole('region', { name: 'User Token Ranking' })
  expect(ranking).toHaveClass('overflow-y-auto', 'max-h-[32rem]')
  ranking.focus()
  expect(ranking).toHaveFocus()
  expect(screen.getByRole('list', { name: 'Displayed users' })).toHaveAttribute(
    'tabindex',
    '0'
  )
  const filters = screen
    .getByRole('combobox', { name: 'Usage Metric' })
    .closest('[data-slot="field-group"]')
  expect(filters).toHaveClass(
    'grid',
    'grid-cols-1',
    'min-[360px]:grid-cols-2',
    'lg:grid-cols-3'
  )
  expect(filters).not.toHaveClass('overflow-x-auto')
})

it('opens the ranked user portrait with the keyboard and keeps the dashboard filters in place', async () => {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  useAuthStore.getState().auth.setUser({
    id: 1,
    username: 'staff',
    role: ROLE.ADMIN,
    permissions: { admin_permissions: { user_portrait: { read: true } } },
  })
  const get = vi.spyOn(api, 'get').mockImplementation(async (url, config) => {
    const start = config?.params?.start_timestamp
    switch (url) {
      case '/api/data/users':
        return {
          data: {
            success: true,
            data: [
              {
                username: 'alice',
                user_id: 42,
                created_at: start,
                token_used: 400,
              },
              {
                username: 'alice',
                user_id: 42,
                created_at: start + 3600,
                token_used: 200,
              },
              {
                username: 'reused',
                user_id: 43,
                created_at: start,
                token_used: 300,
              },
              {
                username: 'reused',
                user_id: 44,
                created_at: start + 3600,
                token_used: 100,
              },
              {
                username: 'unattributed',
                user_id: 0,
                created_at: start,
                token_used: 100,
              },
            ],
          },
        }
      case '/api/user/42/portrait/summary':
        return {
          data: {
            success: true,
            data: {
              user: {
                id: 42,
                username: 'alice',
                display_name: 'Alice Example',
                status: 1,
                role: ROLE.USER,
                group: 'default',
              },
              balance: {
                total_available_quota: 500000,
                wallet_quota: 500000,
                subscription_quota: 0,
                unlimited_subscription: false,
                active_subscriptions: 0,
                checkin_quota: 0,
                aff_quota: 0,
                lifetime_used_quota: 100,
                lifetime_request_count: 10,
                avg_daily_quota_7d: 0,
              },
            },
          },
        }
      case '/api/user/42/portrait/analytics':
        return {
          data: {
            success: true,
            data: {
              meta: { ...config?.params, timezone: 'UTC' },
              kpis: {
                quota: 0,
                refund_quota: 0,
                total_tokens: 0,
                prompt_tokens: 0,
                completion_tokens: 0,
                unsplit_tokens: 0,
                request_count: 0,
                distinct_models: 0,
                active_buckets: 0,
                total_buckets: 1,
              },
              models: [],
              tags: [],
            },
          },
        }
      default:
        throw new Error(`Unexpected request: ${url}`)
    }
  })
  const root = createRootRoute()
  const dashboard = createRoute({
    getParentRoute: () => root,
    path: '/dashboard/users',
    component: Fixture,
  })
  const logs = createRoute({
    getParentRoute: () => root,
    path: '/usage-logs/$section',
  })
  const history = createMemoryHistory({ initialEntries: ['/dashboard/users'] })
  const router = createRouter({
    routeTree: root.addChildren([dashboard, logs]),
    history,
  })
  await router.load()

  const user = userEvent.setup()
  render(<RouterProvider router={router} />)
  await screen.findByRole('table')
  await user.selectOptions(
    screen.getByRole('combobox', { name: 'Usage Metric' }),
    'tokens'
  )
  await user.selectOptions(
    screen.getByRole('combobox', { name: 'Time Granularity' }),
    'week'
  )
  const ranking = within(
    screen.getByRole('table', { name: 'User Token Ranking' })
  )
  const trigger = ranking.getByRole('button', { name: 'alice' })
  expect(ranking.getByText('reused')).toBeVisible()
  expect(ranking.getByText('unattributed')).toBeVisible()
  expect(ranking.getAllByRole('button')).toEqual([trigger])
  expect(get).toHaveBeenCalledTimes(1)
  const { start_timestamp, end_timestamp } = get.mock.calls[0][1]?.params ?? {}

  trigger.focus()
  await user.keyboard('{Enter}')
  const portrait = within(
    await screen.findByRole('dialog', { name: 'User portrait' })
  )
  expect(history.location.href).toBe('/dashboard/users')
  expect(await portrait.findByText('Alice Example')).toBeVisible()
  expect(
    await portrait.findByText('No usage for this time range')
  ).toBeVisible()
  expect(get).toHaveBeenCalledWith(
    '/api/user/42/portrait/analytics',
    expect.objectContaining({
      params: expect.objectContaining({
        start_timestamp,
        end_timestamp: end_timestamp + 1,
        granularity: 'week',
      }),
    })
  )

  await user.click(portrait.getByRole('button', { name: 'Yesterday' }))
  await waitFor(() => {
    expect(get).toHaveBeenCalledWith(
      '/api/user/42/portrait/analytics',
      expect.objectContaining({
        params: expect.objectContaining({
          preset: 'yesterday',
          granularity: 'hour',
        }),
      })
    )
  })
  await user.keyboard('{Escape}')
  await waitFor(() => expect(trigger).toHaveFocus())
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(history.location.href).toBe('/dashboard/users')
  expect(history.canGoBack()).toBe(false)
  expect(screen.getByRole('tab', { name: '7 Days' })).toHaveAttribute(
    'aria-selected',
    'true'
  )
  expect(
    screen.getByRole('combobox', { name: 'Time Granularity' })
  ).toHaveValue('week')
  expect(screen.getByRole('combobox', { name: 'Usage Metric' })).toHaveValue(
    'tokens'
  )
  expect(
    get.mock.calls.filter(([url]) => url === '/api/data/users')
  ).toHaveLength(1)
})

it.each([ROLE.USER, ROLE.ADMIN])(
  'shows the username as plain text without portrait permission (role %s)',
  async (role) => {
    useAuthStore.getState().auth.setUser({ id: 1, username: 'viewer', role })
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        success: true,
        data: [
          {
            username: 'alice',
            user_id: 42,
            created_at: 1767225600,
            quota: 500000,
          },
        ],
      },
    })
    render(<Fixture />)
    const ranking = within(await screen.findByRole('table'))
    expect(ranking.getByText('alice')).toBeVisible()
    expect(
      ranking.queryByRole('button', { name: 'alice' })
    ).not.toBeInTheDocument()
  }
)

it.each(['network', 'business'])(
  'shows a retry action after a %s failure and displays recovered data',
  async (failure) => {
    const request = vi.spyOn(api, 'get')
    if (failure === 'network') {
      request.mockRejectedValueOnce(new Error('offline'))
    } else {
      request.mockResolvedValueOnce({
        data: { success: false, message: 'Data unavailable', data: [] },
      })
    }
    request.mockResolvedValueOnce({
      data: {
        success: true,
        data: [{ username: 'alice', created_at: 1767225600, quota: 500000 }],
      },
    })
    const user = userEvent.setup()
    render(<Fixture />)
    expect(screen.getByRole('status', { name: 'Loading...' })).toBeVisible()
    await user.click(await screen.findByRole('button', { name: 'Retry' }))
    expect(await screen.findByRole('table')).toBeVisible()
    expect(
      screen.queryByRole('button', { name: 'Retry' })
    ).not.toBeInTheDocument()
  }
)
