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
import { describe, expect, it } from 'vitest'

import {
  USER_FORM_DEFAULT_VALUES,
  transformFormDataToPayload,
  transformUserToFormDefaults,
  userFormSchema,
} from '../../lib/user-form'
import type { User } from '../../types'

describe('user concurrency form helpers', () => {
  it('defaults new users to inherit concurrency limit (0)', () => {
    expect(USER_FORM_DEFAULT_VALUES.max_concurrency).toBe(0)
    const payload = transformFormDataToPayload({
      ...USER_FORM_DEFAULT_VALUES,
      username: 'alice',
      password: 'password123',
    })
    expect(payload.max_concurrency).toBe(0)
  })

  it('preserves custom and unlimited concurrency overrides on create and update', () => {
    const createCustom = transformFormDataToPayload({
      ...USER_FORM_DEFAULT_VALUES,
      username: 'bob',
      password: 'password123',
      max_concurrency: 12,
    })
    expect(createCustom.max_concurrency).toBe(12)

    const updateUnlimited = transformFormDataToPayload(
      {
        ...USER_FORM_DEFAULT_VALUES,
        username: 'bob',
        max_concurrency: -1,
      },
      7
    )
    expect(updateUnlimited.id).toBe(7)
    expect(updateUnlimited.max_concurrency).toBe(-1)
  })

  it('maps user max_concurrency into form defaults with 0 fallback', () => {
    const baseUser: User = {
      id: 3,
      username: 'carol',
      display_name: 'Carol',
      quota: 0,
      used_quota: 0,
      request_count: 0,
      group: 'default',
      status: 1,
      role: 1,
    }

    expect(transformUserToFormDefaults(baseUser).max_concurrency).toBe(0)
    expect(
      transformUserToFormDefaults({ ...baseUser, max_concurrency: 8 })
        .max_concurrency
    ).toBe(8)
    expect(
      transformUserToFormDefaults({ ...baseUser, max_concurrency: -1 })
        .max_concurrency
    ).toBe(-1)
  })

  it('rejects out-of-range concurrency values in schema validation', () => {
    expect(
      userFormSchema.safeParse({
        ...USER_FORM_DEFAULT_VALUES,
        username: 'dave',
        max_concurrency: -2,
      }).success
    ).toBe(false)

    expect(
      userFormSchema.safeParse({
        ...USER_FORM_DEFAULT_VALUES,
        username: 'dave',
        max_concurrency: 100001,
      }).success
    ).toBe(false)

    expect(
      userFormSchema.safeParse({
        ...USER_FORM_DEFAULT_VALUES,
        username: 'dave',
        max_concurrency: 5,
      }).success
    ).toBe(true)
  })
})
