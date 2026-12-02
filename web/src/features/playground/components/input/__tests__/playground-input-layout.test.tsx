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
import { afterEach, expect, test, vi } from 'vitest'

import { DEFAULT_CONFIG, DEFAULT_PARAMETER_ENABLED } from '../../../constants'
import { PlaygroundInput } from '../playground-input'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

test('playground input keeps full-width non-shrinking textarea, safe-area padding, and mobile full-width selector', () => {
  const { container } = render(
    <PlaygroundInput
      config={DEFAULT_CONFIG}
      groups={[
        { label: 'auto', value: 'auto', ratio: 1 },
        { label: '国模-Pro', value: '国模-Pro', ratio: 1 },
      ]}
      groupValue='auto'
      models={[{ label: 'grok-4.7', value: 'grok-4.7' }]}
      modelValue='grok-4.7'
      onConfigChange={vi.fn()}
      onGroupChange={vi.fn()}
      onModelChange={vi.fn()}
      onParameterEnabledChange={vi.fn()}
      onSubmit={vi.fn()}
      parameterEnabled={DEFAULT_PARAMETER_ENABLED}
    />
  )

  const wrapper = container.firstElementChild
  expect(wrapper).toHaveClass('flex', 'w-full', 'min-w-0', 'flex-col')
  expect(wrapper?.className).toContain('safe-area-inset-bottom')

  const inputGroup = container.querySelector('[data-slot="input-group"]')
  expect(inputGroup?.className).toContain(
    'has-[>[data-align=block-end]]:items-stretch'
  )

  const textarea = screen.getByRole('textbox')
  expect(textarea).toHaveClass('w-full', 'flex-none', 'text-base')

  const selectors = screen.getAllByRole('combobox')
  expect(selectors[0]).toHaveClass('w-full', 'max-w-full')
  expect(selectors[0]).toHaveTextContent('grok-4.7')
  expect(selectors[0]).toHaveTextContent('auto')
})
