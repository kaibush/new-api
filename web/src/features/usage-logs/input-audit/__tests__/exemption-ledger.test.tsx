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

import { api } from '@/lib/api'

import { ExemptionLedger } from '../self-exemption'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

function renderLedger(bans = false) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <ExemptionLedger bans={bans} />
    </QueryClientProvider>
  )
}

it('requires confirmation to remove a completed record and never offers deletion for an active grant', async () => {
  const grant = {
    id: 9,
    user_id: 23,
    reason: 'Maintenance window',
    state: 'expired',
    minutes: 10,
    starts_at: 100,
    expires_at: 700,
    ended_at: 0,
    template_name: 'Maintenance',
    instances: ['internal-filter'],
    end_reason: '',
  }
  const active = { ...grant, id: 10, state: 'active', user_id: 24 }
  let items = [grant, active]
  const request = vi
    .spyOn(api, 'request')
    .mockImplementation(async ({ method, url }) => {
      if (method === 'delete' && url?.endsWith('/records/9')) items = [active]
      return { data: { success: true, data: { items, total: items.length } } }
    })
  renderLedger()
  const table = await screen.findByRole('table', {
    name: 'Application history',
  })
  expect(within(table).queryByText('internal-filter')).toBeNull()
  fireEvent.click(
    within(table).getAllByRole('button', { name: 'View details' })[0]
  )
  const details = await screen.findByRole('dialog', {
    name: 'Application details',
  })
  expect(within(details).getByText('internal-filter')).toBeInTheDocument()
  fireEvent.click(
    within(details).getByRole('button', { name: 'Delete application record' })
  )
  let confirmation = await screen.findByRole('alertdialog')
  fireEvent.click(within(confirmation).getByRole('button', { name: 'Cancel' }))
  expect(
    request.mock.calls.some(([config]) => config.method === 'delete')
  ).toBe(false)
  fireEvent.click(
    within(
      await screen.findByRole('dialog', { name: 'Application details' })
    ).getByRole('button', { name: 'Delete application record' })
  )
  confirmation = await screen.findByRole('alertdialog')
  fireEvent.click(
    within(confirmation).getByRole('button', {
      name: 'Delete application record',
    })
  )
  await waitFor(() => expect(within(table).getAllByRole('row')).toHaveLength(2))
  fireEvent.click(within(table).getByRole('button', { name: 'View details' }))
  const activeDetails = await screen.findByRole('dialog', {
    name: 'Application details',
  })
  expect(
    within(activeDetails).getByRole('button', { name: 'Revoke' })
  ).toBeInTheDocument()
  expect(
    within(activeDetails).queryByRole('button', {
      name: 'Delete application record',
    })
  ).toBeNull()
})

it('shows suspension reasons in a detail dialog and removes the suspension only after confirmation', async () => {
  const ban = {
    user_id: 45,
    created_by: 10,
    reason: 'Pending review',
    expires_at: 0,
  }
  let suspended = true
  vi.spyOn(api, 'request').mockImplementation(async ({ method, url }) => {
    if (method === 'delete' && url?.endsWith('/bans/45')) suspended = false
    return {
      data: {
        success: true,
        data: { items: suspended ? [ban] : [], total: Number(suspended) },
      },
    }
  })
  renderLedger(true)
  const table = await screen.findByRole('table', {
    name: 'Applications suspended',
  })
  expect(within(table).queryByText(ban.reason)).toBeNull()
  fireEvent.click(within(table).getByRole('button', { name: 'View details' }))
  const details = await screen.findByRole('dialog', {
    name: 'Suspension details',
  })
  expect(within(details).getByText(ban.reason)).toBeInTheDocument()
  expect(within(details).getByText('Never expires')).toBeInTheDocument()
  fireEvent.click(
    within(details).getByRole('button', { name: 'Resume applications' })
  )
  const confirmation = await screen.findByRole('alertdialog')
  expect(suspended).toBe(true)
  fireEvent.click(
    within(confirmation).getByRole('button', { name: 'Resume applications' })
  )
  await waitFor(() =>
    expect(within(table).getByText('No records')).toBeInTheDocument()
  )
})
