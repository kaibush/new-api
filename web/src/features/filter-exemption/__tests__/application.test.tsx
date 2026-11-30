import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'

import { useIsSidebarModuleVisible } from '@/hooks/use-sidebar-config'
import { api } from '@/lib/api'
import { ROLE, type RoleValue } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { FilterExemptionPage } from '..'
import { adminPath, type AdminGrant } from '../api'

vi.mock('@/hooks/use-sidebar-config', () => ({
  useIsSidebarModuleVisible: vi.fn(),
}))
afterEach(() => {
  cleanup()
  useAuthStore.getState().auth.reset()
  vi.restoreAllMocks()
})

function renderApplication(role: RoleValue = ROLE.USER) {
  useAuthStore.getState().auth.setUser({ id: 1, username: 'viewer', role })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <FilterExemptionPage />
    </QueryClientProvider>
  )
}

it('does not load personal records or render an application when the menu is closed', () => {
  vi.mocked(useIsSidebarModuleVisible).mockReturnValue(false)
  const request = vi.spyOn(api, 'request')
  renderApplication()
  expect(
    screen.queryByRole('button', { name: 'Request an exemption' })
  ).toBeNull()
  expect(request).not.toHaveBeenCalled()
})

it('submits only duration and a required reason and refreshes the remaining allowance', async () => {
  vi.mocked(useIsSidebarModuleVisible).mockReturnValue(true)
  let active = false
  const reason = 'Integration test maintenance'
  const request = vi
    .spyOn(api, 'request')
    .mockImplementation(async (config) => {
      if (config.url?.endsWith('/apply')) active = true
      const status = {
        available: true,
        state: active ? 'active' : 'ready',
        active_id: active ? 21 : 0,
        expires_at: active ? Math.floor(Date.now() / 1000) + 600 : 0,
        next_at: 0,
        reset_at: 0,
        remaining_count: active ? 1 : 2,
        remaining_minutes: active ? 20 : 30,
        max_count: 2,
        total_minutes: 30,
        min_minutes: 5,
        max_minutes: 15,
      }
      return {
        data: {
          success: true,
          data: config.url?.endsWith('/status')
            ? status
            : { items: [], total: 0 },
        },
      }
    })
  renderApplication()
  fireEvent.click(
    await screen.findByRole('button', { name: 'Request an exemption' })
  )
  const dialog = await screen.findByRole('dialog', {
    name: 'Request an exemption',
  })
  const apply = within(dialog).getByRole('button', { name: 'Submit' })
  expect(apply).toBeDisabled()
  fireEvent.change(screen.getByRole('spinbutton'), { target: { value: '10' } })
  fireEvent.change(
    screen.getByLabelText('Application reason (10–500 characters)'),
    { target: { value: reason } }
  )
  fireEvent.click(apply)
  await waitFor(() =>
    expect(request).toHaveBeenCalledWith(
      expect.objectContaining({
        method: 'post',
        url: '/api/filter-exemption/apply',
        data: { duration_minutes: 10, reason },
      })
    )
  )
  expect(
    await screen.findByRole('button', { name: 'End exemption' })
  ).toBeInTheDocument()
  expect(
    screen.getByRole('progressbar', { name: 'Minutes remaining' })
  ).toHaveAttribute('aria-valuenow', '20')
  expect(
    request.mock.calls.every(([config]) =>
      config.url?.startsWith('/api/filter-exemption/')
    )
  ).toBe(true)
})

it('lets a suspended administrator read only their own history without super admin access', async () => {
  vi.mocked(useIsSidebarModuleVisible).mockReturnValue(true)
  const reason = 'Access needed for scheduled maintenance'
  const request = vi
    .spyOn(api, 'request')
    .mockImplementation(async ({ url }) => ({
      data: {
        success: true,
        data: url?.endsWith('/status')
          ? { available: false, state: 'banned', active_id: 0 }
          : {
              items: [
                {
                  id: 10,
                  reason,
                  state: 'expired',
                  starts_at: 100,
                  expires_at: 700,
                  ended_at: 0,
                  minutes: 10,
                },
              ],
              total: 1,
            },
      },
    }))
  renderApplication(ROLE.ADMIN)
  const table = await screen.findByRole('table', {
    name: 'Application history',
  })
  expect(
    screen.queryByRole('button', { name: 'Request an exemption' })
  ).toBeNull()
  expect(within(table).queryByText(reason)).toBeNull()
  fireEvent.click(within(table).getByRole('button', { name: 'View details' }))
  const details = await screen.findByRole('dialog', {
    name: 'Application details',
  })
  expect(within(details).getByText(reason)).toBeInTheDocument()
  expect(
    within(details).queryByRole('button', { name: /delete|revoke/i })
  ).toBeNull()
  expect(screen.queryByRole('tab', { name: 'All applications' })).toBeNull()
  expect(
    request.mock.calls.some(([config]) => config.url?.startsWith(adminPath))
  ).toBe(false)
})

it('lets a super admin manage other users’ exemptions from the same page', async () => {
  vi.mocked(useIsSidebarModuleVisible).mockReturnValue(true)
  const grant: AdminGrant = {
    id: 42,
    user_id: 2,
    state: 'active',
    reason: 'Scheduled maintenance',
    minutes: 10,
    starts_at: 100,
    expires_at: 700,
    ended_at: 0,
    end_reason: '',
    template_name: 'Maintenance',
    instances: ['maintenance-filter'],
  }
  const reason = 'Maintenance completed'
  const revokeUrl = `${adminPath}/records/${grant.id}/revoke`
  const request = vi
    .spyOn(api, 'request')
    .mockImplementation(async ({ url }) => {
      if (url === revokeUrl) grant.state = 'revoked'
      const data = {
        '/api/filter-exemption/status': {
          available: false,
          state: 'unavailable',
        },
        [`${adminPath}/records`]: { items: [{ ...grant }], total: 1 },
        [`${adminPath}/bans`]: { items: [], total: 0 },
      }[url ?? '']
      return { data: { success: true, data } }
    })
  renderApplication(ROLE.SUPER_ADMIN)
  expect(
    screen.getByRole('tab', { name: 'My exemptions', selected: true })
  ).toBeVisible()
  fireEvent.click(screen.getByRole('tab', { name: 'All applications' }))
  const table = await screen.findByRole('table', {
    name: 'Application history',
  })
  fireEvent.click(within(table).getByRole('button', { name: 'View details' }))
  const details = await screen.findByRole('dialog', {
    name: 'Application details',
  })
  fireEvent.click(within(details).getByRole('button', { name: 'Revoke' }))
  const confirmation = await screen.findByRole('alertdialog', {
    name: 'Revoke',
  })
  const revoke = within(confirmation).getByRole('button', { name: 'Revoke' })
  expect(revoke).toBeDisabled()
  fireEvent.change(within(confirmation).getByLabelText('Reason'), {
    target: { value: reason },
  })
  fireEvent.click(revoke)
  expect(await within(table).findByText('Revoked')).toBeVisible()
  expect(request).toHaveBeenCalledWith(
    expect.objectContaining({
      method: 'post',
      url: revokeUrl,
      data: { reason },
    })
  )

  fireEvent.click(screen.getByRole('tab', { name: 'Applications suspended' }))
  expect(
    await screen.findByRole('table', { name: 'Applications suspended' })
  ).toBeVisible()
  expect(
    screen.getByRole('button', { name: 'Suspend applications' })
  ).toBeVisible()
})
