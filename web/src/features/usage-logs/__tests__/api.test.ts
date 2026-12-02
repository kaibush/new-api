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
import { describe, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import {
  getAllLogs,
  getAllMidjourneyLogs,
  getAllTaskLogs,
  getLogStats,
  getUserLogs,
  getUserLogStats,
  getUserMidjourneyLogs,
  getUserTaskLogs,
} from '../api'

describe('usage logs API endpoint paths', () => {
  test.each([
    ['getAllLogs', () => getAllLogs({ p: 1, page_size: 100 }), '/api/log/?'],
    [
      'getUserLogs',
      () => getUserLogs({ p: 1, page_size: 100 }),
      '/api/log/self?',
    ],
    [
      'getLogStats',
      () => getLogStats({ start_timestamp: 100 }),
      '/api/log/stat?',
    ],
    [
      'getUserLogStats',
      () => getUserLogStats({ start_timestamp: 100 }),
      '/api/log/self/stat?',
    ],
    [
      'getAllMidjourneyLogs',
      () => getAllMidjourneyLogs({ p: 1, page_size: 20 }),
      '/api/mj/?',
    ],
    [
      'getUserMidjourneyLogs',
      () => getUserMidjourneyLogs({ p: 1, page_size: 20 }),
      '/api/mj/self?',
    ],
    [
      'getAllTaskLogs',
      () => getAllTaskLogs({ p: 1, page_size: 20 }),
      '/api/task?',
    ],
    [
      'getUserTaskLogs',
      () => getUserTaskLogs({ p: 1, page_size: 20 }),
      '/api/task/self?',
    ],
  ])(
    '%s requests exact Gin route prefix %s without triggering a 301 redirect',
    async (_name, call, expectedPrefix) => {
      const getSpy = vi
        .spyOn(api, 'get')
        .mockResolvedValueOnce({ data: { success: true, data: {} } })
      await call()
      expect(getSpy).toHaveBeenCalledTimes(1)
      expect(String(getSpy.mock.calls[0][0]).startsWith(expectedPrefix)).toBe(
        true
      )
    }
  )
})
