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
import { queryOptions } from '@tanstack/react-query'

import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import type {
  PortraitAnalytics,
  PortraitCandidate,
  PortraitRange,
  PortraitSummary,
} from './types'

type PortraitResponse<T> = { success: boolean; message?: string; data: T }

export type PortraitViewer = {
  id: number
  sessionId?: string
}

export function portraitCandidatesQuery(viewer: PortraitViewer) {
  return queryOptions({
    queryKey: ['user-portrait', viewer, 'candidates'] as const,
    staleTime: 60_000,
    queryFn: async ({ signal }) => {
      const response = await api.get<PortraitResponse<PortraitCandidate[]>>(
        '/api/user/portrait/candidates',
        { params: { days: 7, limit: 12 }, signal }
      )
      return requireServerSuccess(response.data).data
    },
  })
}

export function portraitSummaryQuery(viewer: PortraitViewer, userId: number) {
  return queryOptions({
    queryKey: ['user-portrait', viewer, userId, 'summary'] as const,
    staleTime: 30_000,
    queryFn: async ({ signal }) => {
      const response = await api.get<PortraitResponse<PortraitSummary>>(
        `/api/user/${userId}/portrait/summary`,
        { signal }
      )
      return requireServerSuccess(response.data).data
    },
  })
}

export function portraitAnalyticsQuery(
  viewer: PortraitViewer,
  userId: number,
  range: PortraitRange | null
) {
  return queryOptions<PortraitAnalytics>({
    queryKey: ['user-portrait', viewer, userId, 'analytics', range] as const,
    enabled: range != null,
    staleTime: 30_000,
    placeholderData: (previousData, previousQuery) =>
      range && previousQuery?.queryKey[2] === userId ? previousData : undefined,
    queryFn: async ({ signal }) => {
      const response = await api.get<PortraitResponse<PortraitAnalytics>>(
        `/api/user/${userId}/portrait/analytics`,
        { params: range, signal }
      )
      return requireServerSuccess(response.data).data
    },
  })
}
