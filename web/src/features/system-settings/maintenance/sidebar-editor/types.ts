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
import type { SidebarItemId } from '@/lib/sidebar-registry'

export type SidebarEditorSelection =
  | { kind: 'group'; groupId: string }
  | { kind: 'item'; itemId: SidebarItemId }
  | null

export const GROUP_DRAG_PREFIX = 'group:'
export const ITEM_DRAG_PREFIX = 'item:'
export const DROPZONE_PREFIX = 'dropzone:'

export function toGroupDragId(groupId: string): string {
  return `${GROUP_DRAG_PREFIX}${groupId}`
}

export function toItemDragId(itemId: SidebarItemId): string {
  return `${ITEM_DRAG_PREFIX}${itemId}`
}

export function toGroupDropzoneId(groupId: string): string {
  return `${DROPZONE_PREFIX}${groupId}`
}

export function parseDragId(
  rawId: string
):
  | { kind: 'group'; id: string }
  | { kind: 'item'; id: SidebarItemId }
  | { kind: 'dropzone'; id: string }
  | null {
  if (rawId.startsWith(GROUP_DRAG_PREFIX)) {
    return { kind: 'group', id: rawId.slice(GROUP_DRAG_PREFIX.length) }
  }
  if (rawId.startsWith(ITEM_DRAG_PREFIX)) {
    return {
      kind: 'item',
      id: rawId.slice(ITEM_DRAG_PREFIX.length) as SidebarItemId,
    }
  }
  if (rawId.startsWith(DROPZONE_PREFIX)) {
    return { kind: 'dropzone', id: rawId.slice(DROPZONE_PREFIX.length) }
  }
  return null
}
