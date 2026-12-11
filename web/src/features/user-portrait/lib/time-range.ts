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
import dayjs from '@/lib/dayjs'

import type {
  PortraitGranularity,
  PortraitRange,
  PortraitSearch,
} from '../types'

const DAY_SECONDS = 24 * 60 * 60
export const MAX_PORTRAIT_RANGE = 366 * DAY_SECONDS

export function validatePortraitRange(
  start?: number,
  end?: number,
  now = dayjs().unix()
): boolean {
  return (
    start !== undefined &&
    end !== undefined &&
    Number.isSafeInteger(start) &&
    Number.isSafeInteger(end) &&
    start > 0 &&
    start < now &&
    end > start &&
    end <= now + 1 &&
    end - start <= MAX_PORTRAIT_RANGE
  )
}

export function getPortraitRange(
  search: PortraitSearch,
  now = new Date(),
  tz = new Intl.DateTimeFormat().resolvedOptions().timeZone
): PortraitRange | null {
  const current = dayjs(now)
  const today = current.startOf('day')
  const month = current.startOf('month')
  const week = today.subtract((today.day() + 6) % 7, 'day')
  const preset = search.preset ?? '7d'
  let start: number
  let end = current.unix() + 1
  let previousStart: number
  let previousEnd: number
  let granularity: PortraitGranularity = 'day'

  switch (preset) {
    case 'today':
      start = today.unix()
      previousStart = today.subtract(1, 'day').unix()
      previousEnd = current.subtract(1, 'day').unix() + 1
      granularity = 'hour'
      break
    case '24h':
      start = end - DAY_SECONDS
      previousStart = start - DAY_SECONDS
      previousEnd = start
      granularity = 'hour'
      break
    case 'yesterday':
      end = today.unix()
      start = today.subtract(1, 'day').unix()
      previousStart = today.subtract(2, 'day').unix()
      previousEnd = start
      granularity = 'hour'
      break
    case 'this_week':
      start = week.unix()
      previousStart = week.subtract(7, 'day').unix()
      previousEnd = current.subtract(7, 'day').unix() + 1
      break
    case 'this_month':
      start = month.unix()
      previousStart = month.subtract(1, 'month').unix()
      previousEnd =
        current.date() > month.subtract(1, 'month').daysInMonth()
          ? start
          : current.subtract(1, 'month').unix() + 1
      break
    case 'last_month':
      end = month.unix()
      start = month.subtract(1, 'month').unix()
      previousStart = month.subtract(2, 'month').unix()
      previousEnd = start
      break
    case 'custom': {
      if (
        search.start == null ||
        search.end == null ||
        !validatePortraitRange(search.start, search.end, current.unix())
      ) {
        return null
      }
      start = search.start
      end = search.end
      const length = end - start
      previousStart = Math.max(1, start - length)
      previousEnd = start
      if (length <= 2 * DAY_SECONDS) granularity = 'hour'
      else if (length > 90 * DAY_SECONDS) granularity = 'week'
      break
    }
    default: {
      const days = preset === '30d' ? 30 : 7
      start = today.subtract(days - 1, 'day').unix()
      previousStart = today.subtract(days * 2 - 1, 'day').unix()
      previousEnd = current.subtract(days, 'day').unix() + 1
    }
  }

  const previousExclusive = Math.min(start, previousEnd)
  const compare = previousExclusive > previousStart
  return {
    start_timestamp: start,
    end_timestamp: end,
    ...(compare && {
      prev_start_timestamp: previousStart,
      prev_end_timestamp: previousExclusive,
    }),
    granularity: search.granularity ?? granularity,
    preset,
    tz,
    compare,
  }
}
