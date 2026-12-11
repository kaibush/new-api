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

import { getPortraitRange, MAX_PORTRAIT_RANGE } from '../lib/time-range'

const seconds = (date: Date) => Math.floor(date.getTime() / 1000)

describe('portrait date ranges', () => {
  it('uses local Mondays and compares the same local point in the previous week', () => {
    const now = new Date(2026, 6, 8, 13, 37)
    const range = getPortraitRange({ preset: 'this_week' }, now)

    expect(range).toMatchObject({
      start_timestamp: seconds(new Date(2026, 6, 6)),
      end_timestamp: seconds(now) + 1,
      prev_start_timestamp: seconds(new Date(2026, 5, 29)),
      prev_end_timestamp: seconds(new Date(2026, 6, 1, 13, 37)) + 1,
      granularity: 'day',
    })
  })

  it('keeps the rolling 24-hour ranges adjacent and equal at non-hour boundaries', () => {
    const now = new Date('2026-03-08T14:37:05.000Z')
    const range = getPortraitRange({ preset: '24h' }, now)

    expect(range).toMatchObject({
      start_timestamp: seconds(now) + 1 - 86_400,
      end_timestamp: seconds(now) + 1,
      prev_start_timestamp: seconds(now) + 1 - 172_800,
      prev_end_timestamp: seconds(now) + 1 - 86_400,
      granularity: 'hour',
    })
  })

  it('preserves non-hour custom edges and refuses reversed or oversized ranges', () => {
    const start = 1_780_000_123
    const end = start + 7200
    const now = new Date((end + 3600) * 1000)
    expect(
      getPortraitRange({ preset: 'custom', start, end }, now)
    ).toMatchObject({
      start_timestamp: start,
      end_timestamp: end,
      prev_start_timestamp: start - 7200,
      prev_end_timestamp: start,
      granularity: 'hour',
    })
    expect(
      getPortraitRange({ preset: 'custom', start: end, end: start }, now)
    ).toBeNull()
    expect(
      getPortraitRange(
        { preset: 'custom', start: start - MAX_PORTRAIT_RANGE, end },
        now
      )
    ).toBeNull()
    expect(
      getPortraitRange({ preset: 'custom', start, end: end + 7200 }, now)
    ).toBeNull()
  })

  it('uses all of the previous month when the prior month is shorter', () => {
    const now = new Date(2026, 2, 31, 12)
    const range = getPortraitRange({ preset: 'this_month' }, now)
    expect(range).toMatchObject({
      start_timestamp: seconds(new Date(2026, 2, 1)),
      prev_start_timestamp: seconds(new Date(2026, 1, 1)),
      prev_end_timestamp: seconds(new Date(2026, 2, 1)),
    })
  })
})
