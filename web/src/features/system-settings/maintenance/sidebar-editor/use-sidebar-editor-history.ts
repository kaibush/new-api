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
import { useCallback, useEffect, useRef, useState } from 'react'

import {
  cloneSidebarLayout,
  serializeSidebarLayout,
  type SidebarLayoutConfig,
} from '@/lib/sidebar-modules'

const MAX_HISTORY_STEPS = 40

type HistoryState = {
  past: SidebarLayoutConfig[]
  present: SidebarLayoutConfig
  future: SidebarLayoutConfig[]
}

export function useSidebarEditorHistory(
  initialLayout: SidebarLayoutConfig,
  initialSerialized: string
) {
  const [history, setHistory] = useState<HistoryState>(() => ({
    past: [],
    present: cloneSidebarLayout(initialLayout),
    future: [],
  }))

  const lastSyncedRef = useRef(initialSerialized)

  useEffect(() => {
    if (lastSyncedRef.current === initialSerialized) return
    const previousBaseline = lastSyncedRef.current
    lastSyncedRef.current = initialSerialized
    setHistory((current) => {
      const draft = serializeSidebarLayout(current.present)
      if (draft !== previousBaseline && draft !== initialSerialized) {
        return current
      }
      return {
        past: [],
        present: cloneSidebarLayout(initialLayout),
        future: [],
      }
    })
  }, [initialLayout, initialSerialized])

  const commit = useCallback(
    (updater: (current: SidebarLayoutConfig) => SidebarLayoutConfig) => {
      setHistory((prev) => {
        const next = updater(prev.present)
        if (next === prev.present) {
          return prev
        }
        const nextPast = [...prev.past, prev.present]
        if (nextPast.length > MAX_HISTORY_STEPS) {
          nextPast.shift()
        }
        return {
          past: nextPast,
          present: next,
          future: [],
        }
      })
    },
    []
  )

  const undo = useCallback(() => {
    setHistory((prev) => {
      const previous = prev.past.at(-1)
      if (!previous) return prev
      return {
        past: prev.past.slice(0, -1),
        present: previous,
        future: [prev.present, ...prev.future],
      }
    })
  }, [])

  const redo = useCallback(() => {
    setHistory((prev) => {
      if (prev.future.length === 0) return prev
      const [next, ...rest] = prev.future
      return {
        past: [...prev.past, prev.present],
        present: next,
        future: rest,
      }
    })
  }, [])

  const currentSerialized = serializeSidebarLayout(history.present)
  const isDirty = currentSerialized !== initialSerialized

  return {
    layout: history.present,
    currentSerialized,
    isDirty,
    canUndo: history.past.length > 0,
    canRedo: history.future.length > 0,
    commit,
    undo,
    redo,
  }
}
