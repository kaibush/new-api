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
import { cleanup, render, screen } from '@testing-library/react'
import { createInstance } from 'i18next'
import { I18nextProvider } from 'react-i18next'
import { afterEach, describe, expect, it } from 'vitest'

import { TooltipProvider } from '@/components/ui/tooltip'
import { UserConcurrencyBadge } from '@/components/user-concurrency-badge'
import zh from '@/i18n/locales/zh.json'

const i18n = createInstance()
await i18n.init({
  lng: 'zh',
  resources: {
    zh: { translation: zh.translation },
  },
  initAsync: false,
})

afterEach(() => {
  cleanup()
})

function renderBadge(props: {
  enabled?: boolean
  effective?: number
  active?: number
}) {
  return render(
    <I18nextProvider i18n={i18n}>
      <TooltipProvider>
        <UserConcurrencyBadge {...props} />
      </TooltipProvider>
    </I18nextProvider>
  )
}

describe('UserConcurrencyBadge', () => {
  it('renders nothing when concurrency limit is disabled', () => {
    const { container } = renderBadge({
      enabled: false,
      effective: 5,
      active: 1,
    })
    expect(container.firstChild).toBeNull()
  })

  it('shows effective concurrency limit when idle', () => {
    renderBadge({ enabled: true, effective: 5, active: 0 })
    expect(screen.getByText('并发上限: 5')).toBeTruthy()
  })

  it('shows active over effective concurrency when requests are in flight', () => {
    renderBadge({ enabled: true, effective: 5, active: 2 })
    expect(screen.getByText('并发: 2 / 5')).toBeTruthy()
  })

  it('shows unlimited concurrency when enabled with 0 effective limit', () => {
    renderBadge({ enabled: true, effective: 0, active: 0 })
    expect(screen.getByText('并发: 不限制')).toBeTruthy()
  })
})
