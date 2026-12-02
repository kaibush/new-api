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
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import type { FrontendRelease } from './store'

export type FrontendReleaseList = {
  current: FrontendRelease
  last_revision: number
  items: FrontendRelease[]
}

export type PublishFrontendReleaseInput = {
  version: string
  notes: string
}

export type DeleteFrontendReleasesResult = {
  data: FrontendReleaseList
  deleted_count: number
}

export const FRONTEND_RELEASES_QUERY_KEY = ['frontend-releases-admin'] as const

export async function listFrontendReleases(): Promise<FrontendReleaseList> {
  const response = await api.get<{
    success: boolean
    data: FrontendReleaseList
  }>('/api/option/frontend-releases')
  return requireServerSuccess(response.data).data
}

export async function publishFrontendRelease(
  input: PublishFrontendReleaseInput
): Promise<FrontendRelease> {
  const response = await api.post<{
    success: boolean
    data: FrontendRelease
  }>('/api/option/frontend-release', input)
  return requireServerSuccess(response.data).data
}

export async function deleteFrontendRelease(
  revision: number
): Promise<DeleteFrontendReleasesResult> {
  const response = await api.delete<{
    success: boolean
    data: FrontendReleaseList
    deleted_count: number
  }>(`/api/option/frontend-release/${revision}`)
  const payload = requireServerSuccess(response.data)
  return {
    data: payload.data,
    deleted_count: payload.deleted_count,
  }
}

export async function deleteFrontendReleases(
  revisions: number[]
): Promise<DeleteFrontendReleasesResult> {
  const response = await api.post<{
    success: boolean
    data: FrontendReleaseList
    deleted_count: number
  }>('/api/option/frontend-release/delete', { revisions })
  const payload = requireServerSuccess(response.data)
  return {
    data: payload.data,
    deleted_count: payload.deleted_count,
  }
}
