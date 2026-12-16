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
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { LogSettingsSection } from '../log-settings-section'

let client: QueryClient
let actionsContainer: HTMLDivElement

beforeEach(() => {
  client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  actionsContainer = document.createElement('div')
  document.body.appendChild(actionsContainer)
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: null },
  })
})

afterEach(() => {
  cleanup()
  actionsContainer.remove()
  vi.restoreAllMocks()
})

it('saves LogRequestIpEnabled without rewriting unchanged LogConsumeEnabled', async () => {
  const user = userEvent.setup()
  const putSpy = vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, message: '' },
  })

  render(
    <QueryClientProvider client={client}>
      <SettingsPageProvider
        actionsContainer={actionsContainer}
        titleStatusContainer={null}
      >
        <LogSettingsSection
          defaultEnabled
          defaultRecordIpEnabled={false}
        />
      </SettingsPageProvider>
    </QueryClientProvider>
  )

  const ipSwitch = screen.getByRole('switch', {
    name: 'Record request IP address',
  })
  expect(ipSwitch).toHaveAttribute('aria-checked', 'false')

  await user.click(ipSwitch)
  expect(ipSwitch).toHaveAttribute('aria-checked', 'true')

  await user.click(screen.getByRole('button', { name: 'Save log settings' }))

  await waitFor(() => {
    expect(putSpy).toHaveBeenCalledTimes(1)
  })
  expect(putSpy).toHaveBeenCalledWith('/api/option/', {
    key: 'LogRequestIpEnabled',
    value: true,
  })
})
