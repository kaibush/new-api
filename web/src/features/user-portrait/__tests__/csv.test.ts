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
import { expect, it } from 'vitest'

import { createPortraitModelCsv } from '../lib/csv'

it('exports quoted model names without activating spreadsheet formulas', () => {
  const csv = createPortraitModelCsv([
    {
      model_name: '=HYPERLINK("https://example.com","test")',
      count: 2,
      prompt_tokens: 30,
      completion_tokens: 40,
      unsplit_tokens: 15,
      token_used: 85,
      quota: -5,
      gross_quota: 10,
      refund_quota: 15,
      quota_share: 0.5,
      token_share: 1,
    },
  ])

  expect(csv.split('\r\n')[1]).toBe(
    '"\'=HYPERLINK(""https://example.com"",""test"")",2,30,40,15,85,-5,10,15,0.5'
  )
})
