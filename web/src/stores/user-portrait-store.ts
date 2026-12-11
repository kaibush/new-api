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
import { create } from 'zustand'
import { createJSONStorage, persist } from 'zustand/middleware'

const MAX_RECENT_USERS = 5
export const EMPTY_RECENT_PORTRAITS: readonly number[] = []

type RecentPortraits = {
  byViewer: Record<number, number[]>
  remember: (viewerId: number, userId: number) => void
}

export const useRecentPortraits = create<RecentPortraits>()(
  persist(
    (set) => ({
      byViewer: {},
      remember: (viewerId, userId) => {
        set((state) => {
          const recent = state.byViewer[viewerId] ?? []
          if (recent[0] === userId) return state
          return {
            byViewer: {
              ...state.byViewer,
              [viewerId]: [
                userId,
                ...recent.filter((id) => id !== userId),
              ].slice(0, MAX_RECENT_USERS),
            },
          }
        })
      },
    }),
    {
      name: 'user-portrait-recent-v1',
      storage: createJSONStorage(() => localStorage),
      partialize: (state) => ({ byViewer: state.byViewer }),
    }
  )
)
