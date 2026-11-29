import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'

import { useIsSidebarModuleVisible } from '@/hooks/use-sidebar-config'
import { api } from '@/lib/api'

import { FilterExemptionPage } from '..'

vi.mock('@/hooks/use-sidebar-config', () => ({
  useIsSidebarModuleVisible: vi.fn(),
}))
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

function renderApplication() {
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
  expect(screen.queryByRole('button', { name: 'Apply' })).toBeNull()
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
  const apply = await screen.findByRole('button', { name: 'Apply' })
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
  expect(screen.getByText(/Minutes remaining: 20 \/ 30/)).toBeInTheDocument()
  expect(
    request.mock.calls.every(([config]) =>
      config.url?.startsWith('/api/filter-exemption/')
    )
  ).toBe(true)
})
