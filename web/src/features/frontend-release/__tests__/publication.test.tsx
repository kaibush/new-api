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
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'

import { SettingsPageFrame } from '@/features/system-settings/components/settings-page'
import {
  getOperationsSectionNavItems,
  OPERATIONS_SECTION_IDS,
} from '@/features/system-settings/operations/section-registry'
import { api } from '@/lib/api'

import { FrontendReleaseManagement } from '../release-management'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

function renderManagementPage() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <SettingsPageFrame title='Version releases'>
        <FrontendReleaseManagement />
      </SettingsPageFrame>
    </QueryClientProvider>
  )
}

test('registers Version releases as a dedicated Operations submenu route', () => {
  expect(OPERATIONS_SECTION_IDS).toContain('releases')
  const items = getOperationsSectionNavItems(((key: string) => key) as never)
  expect(items).toContainEqual({
    title: 'Version releases',
    url: '/system-settings/operations/releases',
  })
})

test('publishing requires a version and confirmation, and preserves input after a failed request', async () => {
  let listState = {
    current: { revision: 0, version: '', notes: '', published_at: 0 },
    last_revision: 0,
    items: [] as Array<{
      revision: number
      version: string
      notes: string
      published_at: number
    }>,
  }
  vi.spyOn(api, 'get').mockImplementation(async () => ({
    data: { success: true, data: listState },
  }))
  const post = vi
    .spyOn(api, 'post')
    .mockRejectedValueOnce(new Error('offline'))
    .mockImplementationOnce(async () => {
      const created = {
        revision: 1,
        version: 'v2',
        notes: 'Changes',
        published_at: 1700000000,
      }
      listState = {
        current: created,
        last_revision: 1,
        items: [created],
      }
      return {
        data: { success: true, data: created },
      }
    })

  renderManagementPage()

  await screen.findByText('No version releases yet')
  const publishTriggers = screen.getAllByRole('button', {
    name: 'Publish version notification',
  })
  fireEvent.click(publishTriggers[0])

  const dialog = await screen.findByRole('dialog')
  fireEvent.click(
    within(dialog).getByRole('button', {
      name: 'Publish version notification',
    })
  )
  await waitFor(() =>
    expect(
      within(dialog).getByRole('textbox', { name: 'Version' })
    ).toHaveAttribute('aria-invalid', 'true')
  )
  expect(post).not.toHaveBeenCalled()

  fireEvent.change(within(dialog).getByRole('textbox', { name: 'Version' }), {
    target: { value: 'v2' },
  })
  fireEvent.change(
    within(dialog).getByRole('textbox', { name: 'Release notes' }),
    {
      target: { value: 'Changes' },
    }
  )
  fireEvent.click(
    within(dialog).getByRole('button', {
      name: 'Publish version notification',
    })
  )

  const confirm = await screen.findByRole('alertdialog')
  expect(post).not.toHaveBeenCalled()
  fireEvent.click(
    within(confirm).getByRole('button', {
      name: 'Publish version notification',
    })
  )
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  await waitFor(() =>
    expect(
      within(confirm).getByRole('button', {
        name: 'Publish version notification',
      })
    ).toBeEnabled()
  )
  expect(
    within(dialog).getByRole('textbox', { name: 'Version', hidden: true })
  ).toHaveValue('v2')

  fireEvent.click(
    within(confirm).getByRole('button', {
      name: 'Publish version notification',
    })
  )
  await waitFor(() => expect(post).toHaveBeenCalledTimes(2))
  expect(post).toHaveBeenLastCalledWith('/api/option/frontend-release', {
    version: 'v2',
    notes: 'Changes',
  })
  await waitFor(() =>
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  )
  await waitFor(() =>
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  )
  expect(screen.getAllByText('v2').length).toBeGreaterThan(0)
})

test('supports searching history, viewing details, using template, and deleting historical or active releases', async () => {
  const rev2 = {
    revision: 2,
    version: 'Gateway upgrade',
    notes: 'Full release notes for gateway upgrade.',
    published_at: 1700001000,
  }
  const rev1 = {
    revision: 1,
    version: 'v1.0.0',
    notes: 'Initial launch notes.',
    published_at: 1700000000,
  }
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        current: rev2,
        last_revision: 2,
        items: [rev2, rev1],
      },
    },
  })
  const del = vi.spyOn(api, 'delete').mockResolvedValueOnce({
    data: {
      success: true,
      deleted_count: 1,
      data: {
        current: rev1,
        last_revision: 2,
        items: [rev1],
      },
    },
  })

  renderManagementPage()

  await screen.findByText('Version history')

  // Filter by search query and clear
  const searchInput = screen.getByRole('textbox', {
    name: 'Search version or notes...',
  })
  fireEvent.change(searchInput, { target: { value: 'v1.0.0' } })
  expect(screen.getAllByText('v1.0.0').length).toBeGreaterThan(0)
  fireEvent.click(screen.getByRole('button', { name: 'Clear search' }))

  // View release details & open publish dialog prefilled via Use as template
  fireEvent.click(screen.getByRole('button', { name: 'View details' }))
  const detailDialog = await screen.findByRole('dialog')
  expect(detailDialog).toHaveTextContent(
    'Full release notes for gateway upgrade.'
  )
  fireEvent.click(
    within(detailDialog).getByRole('button', { name: 'Use as template' })
  )
  const publishDialog = await screen.findByRole('dialog')
  expect(
    within(publishDialog).getByRole('textbox', { name: 'Version' })
  ).toHaveValue('Gateway upgrade')
  expect(
    within(publishDialog).getByRole('textbox', { name: 'Release notes' })
  ).toHaveValue('Full release notes for gateway upgrade.')
  fireEvent.click(within(publishDialog).getByRole('button', { name: 'Cancel' }))
  await waitFor(() =>
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  )

  // Delete the active release and verify fallback warning + API call
  const deleteButtons = screen.getAllByRole('button', { name: 'Delete' })
  fireEvent.click(deleteButtons[0])
  const confirm = await screen.findByRole('alertdialog')
  expect(confirm).toHaveTextContent('v1.0.0')
  fireEvent.click(within(confirm).getByRole('button', { name: 'Delete' }))

  await waitFor(() =>
    expect(del).toHaveBeenCalledWith('/api/option/frontend-release/2')
  )
  await waitFor(() =>
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  )
  expect(screen.queryByText('Gateway upgrade')).not.toBeInTheDocument()
})

test('supports batch deleting selected release records', async () => {
  const rev2 = {
    revision: 2,
    version: 'v2.0',
    notes: 'Second',
    published_at: 1700001000,
  }
  const rev1 = {
    revision: 1,
    version: 'v1.0',
    notes: 'First',
    published_at: 1700000000,
  }
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        current: rev2,
        last_revision: 2,
        items: [rev2, rev1],
      },
    },
  })
  const post = vi.spyOn(api, 'post').mockResolvedValueOnce({
    data: {
      success: true,
      deleted_count: 2,
      data: {
        current: { revision: 0, version: '', notes: '', published_at: 0 },
        last_revision: 2,
        items: [],
      },
    },
  })

  renderManagementPage()

  await screen.findByText('Version history')
  fireEvent.click(screen.getByRole('checkbox', { name: 'Select all' }))
  fireEvent.click(screen.getByRole('button', { name: 'Delete selected' }))

  const confirm = await screen.findByRole('alertdialog')
  fireEvent.click(within(confirm).getByRole('button', { name: 'Delete' }))

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith('/api/option/frontend-release/delete', {
      revisions: [2, 1],
    })
  )
  await screen.findByText('No version releases yet')
})
