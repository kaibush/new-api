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

import { portraitLogSearch } from '@/features/user-portrait/lib/drilldown'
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
import { buildApiParams } from '../lib/utils'

test('keeps portrait log drilldown exact and forwards user IDs only in the admin view', () => {
  const searchParams = portraitLogSearch(
    29,
    { start_timestamp: 100, end_timestamp: 200 },
    'internal%model'
  )
  const common = {
    page: 1,
    pageSize: 20,
    searchParams,
    columnFilters: [{ id: 'model_name', value: 'internal%model' }],
  }
  expect(buildApiParams({ ...common, isAdmin: true })).toMatchObject({
    user_id: 29,
    model_name: 'internal%model',
    model_name_exact: true,
    start_timestamp: 100,
    end_timestamp: 199,
  })
  const self = buildApiParams({ ...common, isAdmin: false })
  expect(self).not.toHaveProperty('user_id')
  expect(self).not.toHaveProperty('model_name_exact')

  const manualModel = buildApiParams({
    ...common,
    isAdmin: true,
    columnFilters: [{ id: 'model_name', value: '%internal%' }],
  })
  expect(manualModel.model_name).toBe('%internal%')
  expect(manualModel).not.toHaveProperty('model_name_exact')

  expect(
    buildApiParams({
      page: 1,
      pageSize: 20,
      searchParams: { ip: '203.0.113.10' },
      isAdmin: true,
    })
  ).toMatchObject({ ip: '203.0.113.10' })
  expect(
    buildApiParams({
      page: 1,
      pageSize: 20,
      searchParams: { ip: '203.0.113.10' },
      columnFilters: [{ id: 'ip', value: '203.0.113.20' }],
      isAdmin: false,
    })
  ).not.toHaveProperty('ip')
})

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
