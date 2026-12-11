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
import type { TFunction } from 'i18next'

import type { NavGroup, NavItem } from '@/components/layout/types'
import type { ChatPreset } from '@/features/chat/lib/chat-links'
import { ROLE } from '@/lib/roles'
import {
  BUILTIN_SIDEBAR_GROUPS,
  BUILTIN_SIDEBAR_GROUP_MAP,
  DEFAULT_CONSOLE_PAGE,
  MAX_SIDEBAR_ALIAS_LENGTH,
  MAX_SIDEBAR_GROUPS,
  SIDEBAR_ITEM_MAP,
  SIDEBAR_ITEM_REGISTRY,
  SIDEBAR_LAYOUT_VERSION,
  SIDEBAR_URL_TO_ITEM_ID,
  getLegacyMappedItemIds,
  isBuiltinSidebarGroupId,
  isSidebarItemId,
  type BuiltinSidebarGroupId,
  type SidebarItemId,
} from '@/lib/sidebar-registry'

export type SidebarLayoutItem = {
  id: SidebarItemId
  alias?: string
  enabled: boolean
}

export type SidebarLayoutGroup = {
  id: string
  alias?: string
  enabled: boolean
  items: SidebarLayoutItem[]
}

export type SidebarLayoutConfig = {
  version: typeof SIDEBAR_LAYOUT_VERSION
  default_page: string
  groups: SidebarLayoutGroup[]
}

export type SidebarRuntimeContext = {
  chatPresets: ChatPreset[]
  serverAddress: string
  communityEnabled: boolean
  communityName?: string
  ticketsEnabled: boolean
  ticketsName?: string
  exemptionVisible: boolean
  userPortraitVisible?: boolean
  /** Preview-only toggle: render feature-gated items even when currently off */
  showAllDynamicItems?: boolean
}

const VALID_GROUP_ID_RE = /^[a-zA-Z0-9_-]{1,32}$/

const VALID_LANDING_URLS = new Set<string>(
  SIDEBAR_ITEM_REGISTRY.filter((item) => item.canBeDefaultLanding && item.url)
    .map((item) => item.url)
    .filter((url): url is string => Boolean(url))
)

const toBoolean = (value: unknown, fallback: boolean): boolean => {
  if (typeof value === 'boolean') return value
  if (typeof value === 'number') return value === 1
  if (typeof value === 'string') {
    const normalized = value.trim().toLowerCase()
    if (normalized === 'true' || normalized === '1') return true
    if (normalized === 'false' || normalized === '0') return false
  }
  return fallback
}

export function sanitizeSidebarAliasInput(raw: unknown): string {
  if (typeof raw !== 'string') return ''
  let cleaned = ''
  for (const ch of raw) {
    const code = ch.charCodeAt(0)
    if (code >= 0x20 && (code < 0x7f || code > 0x9f)) {
      cleaned += ch
    }
  }
  if (cleaned.length <= MAX_SIDEBAR_ALIAS_LENGTH) {
    return cleaned
  }
  return [...cleaned].slice(0, MAX_SIDEBAR_ALIAS_LENGTH).join('')
}

export function sanitizeSidebarAlias(raw: unknown): string {
  return sanitizeSidebarAliasInput(raw).trim()
}

export function normalizeLandingPage(raw: unknown): string {
  if (typeof raw === 'string' && VALID_LANDING_URLS.has(raw)) {
    return raw
  }
  return DEFAULT_CONSOLE_PAGE
}

export function createDefaultSidebarLayout(): SidebarLayoutConfig {
  return {
    version: SIDEBAR_LAYOUT_VERSION,
    default_page: DEFAULT_CONSOLE_PAGE,
    groups: BUILTIN_SIDEBAR_GROUPS.map((group) => ({
      id: group.id,
      enabled: true,
      items: SIDEBAR_ITEM_REGISTRY.filter(
        (item) => item.defaultGroupId === group.id
      ).map((item) => ({
        id: item.id,
        enabled: item.defaultEnabled,
      })),
    })),
  }
}

export function cloneSidebarLayout(
  layout: SidebarLayoutConfig
): SidebarLayoutConfig {
  return {
    version: SIDEBAR_LAYOUT_VERSION,
    default_page: layout.default_page,
    groups: layout.groups.map((group) => ({
      id: group.id,
      ...(group.alias ? { alias: group.alias } : {}),
      enabled: group.enabled,
      items: group.items.map((item) => ({
        id: item.id,
        ...(item.alias ? { alias: item.alias } : {}),
        enabled: item.enabled,
      })),
    })),
  }
}

export function groupContainsLockedItem(group: SidebarLayoutGroup): boolean {
  return group.items.some((item) => SIDEBAR_ITEM_MAP[item.id]?.lockEnabled)
}

export function enforceSidebarLayoutInvariants(
  layout: SidebarLayoutConfig
): SidebarLayoutConfig {
  const next = cloneSidebarLayout(layout)
  for (const group of next.groups) {
    let hasLocked = false
    for (const item of group.items) {
      if (SIDEBAR_ITEM_MAP[item.id]?.lockEnabled) {
        item.enabled = true
        hasLocked = true
      }
    }
    if (hasLocked && !group.enabled) {
      for (const item of group.items) {
        item.enabled = Boolean(SIDEBAR_ITEM_MAP[item.id].lockEnabled)
      }
      group.enabled = true
    }
  }
  next.default_page = normalizeLandingPage(next.default_page)
  return next
}

function appendMissingBuiltinItems(
  groups: SidebarLayoutGroup[],
  seenItems: Set<SidebarItemId>
): SidebarLayoutGroup[] {
  const result = groups.map((group) => ({
    ...group,
    items: [...group.items],
  }))

  for (const def of SIDEBAR_ITEM_REGISTRY) {
    if (seenItems.has(def.id)) continue
    let targetGroup = result.find((group) => group.id === def.defaultGroupId)
    if (!targetGroup && result.length < MAX_SIDEBAR_GROUPS) {
      targetGroup = {
        id: def.defaultGroupId,
        enabled: true,
        items: [],
      }
      result.push(targetGroup)
    }
    targetGroup ??= result.find((group) => group.enabled) ?? result[0]
    targetGroup.items.push({
      id: def.id,
      enabled: def.defaultEnabled,
    })
    seenItems.add(def.id)
  }

  return result
}

function parseV2Layout(parsed: Record<string, unknown>): SidebarLayoutConfig {
  const rawGroups = Array.isArray(parsed.groups) ? parsed.groups : []
  const seenGroups = new Set<string>()
  const seenItems = new Set<SidebarItemId>()
  const groups: SidebarLayoutGroup[] = []

  for (const rawGroup of rawGroups) {
    if (groups.length >= MAX_SIDEBAR_GROUPS) break
    if (!rawGroup || typeof rawGroup !== 'object' || Array.isArray(rawGroup)) {
      continue
    }
    const groupObj = rawGroup as Record<string, unknown>
    const rawId = typeof groupObj.id === 'string' ? groupObj.id.trim() : ''
    if (!VALID_GROUP_ID_RE.test(rawId) || seenGroups.has(rawId)) continue

    const alias = sanitizeSidebarAlias(groupObj.alias)
    if (!isBuiltinSidebarGroupId(rawId) && alias === '') continue

    seenGroups.add(rawId)
    const rawItems = Array.isArray(groupObj.items) ? groupObj.items : []
    const items: SidebarLayoutItem[] = []

    for (const rawItem of rawItems) {
      if (!rawItem || typeof rawItem !== 'object' || Array.isArray(rawItem)) {
        continue
      }
      const itemObj = rawItem as Record<string, unknown>
      const rawItemId =
        typeof itemObj.id === 'string' ? itemObj.id.trim() : ''
      if (!isSidebarItemId(rawItemId) || seenItems.has(rawItemId)) continue
      seenItems.add(rawItemId)

      const def = SIDEBAR_ITEM_MAP[rawItemId]
      const itemAlias = sanitizeSidebarAlias(itemObj.alias)
      items.push({
        id: rawItemId,
        ...(itemAlias ? { alias: itemAlias } : {}),
        enabled: def.lockEnabled
          ? true
          : toBoolean(itemObj.enabled, def.defaultEnabled),
      })
    }

    const enabled = toBoolean(groupObj.enabled, true)
    const group: SidebarLayoutGroup = {
      id: rawId,
      ...(alias ? { alias } : {}),
      enabled,
      items,
    }
    if (groupContainsLockedItem(group)) {
      group.enabled = true
    }
    groups.push(group)
  }

  if (groups.length === 0) {
    return createDefaultSidebarLayout()
  }

  const reconciled = appendMissingBuiltinItems(groups, seenItems)
  return enforceSidebarLayoutInvariants({
    version: SIDEBAR_LAYOUT_VERSION,
    default_page: normalizeLandingPage(parsed.default_page),
    groups: reconciled,
  })
}

function resolveLegacyItemEnabled(
  itemId: SidebarItemId,
  v1Section: Record<string, unknown> | undefined
): boolean {
  const def = SIDEBAR_ITEM_MAP[itemId]
  if (!v1Section) {
    return def.defaultEnabled
  }
  return def.legacyMappings.some(({ module }) =>
    toBoolean(v1Section[module], def.defaultEnabled)
  )
}

function parseLegacyV1Layout(
  parsed: Record<string, unknown>
): SidebarLayoutConfig {
  const groups: SidebarLayoutGroup[] = BUILTIN_SIDEBAR_GROUPS.map(
    (builtinGroup) => {
      const rawSection = parsed[builtinGroup.id]
      const sectionObj =
        rawSection && typeof rawSection === 'object' && !Array.isArray(rawSection)
          ? (rawSection as Record<string, unknown>)
          : undefined

      const sectionEnabled = sectionObj
        ? toBoolean(sectionObj.enabled, true)
        : true

      const items: SidebarLayoutItem[] = SIDEBAR_ITEM_REGISTRY.filter(
        (item) => item.defaultGroupId === builtinGroup.id
      ).map((def) => ({
        id: def.id,
        enabled: resolveLegacyItemEnabled(def.id, sectionObj),
      }))

      return {
        id: builtinGroup.id,
        enabled: sectionEnabled,
        items,
      }
    }
  )

  return {
    version: SIDEBAR_LAYOUT_VERSION,
    default_page: normalizeLandingPage(parsed.default_page),
    groups,
  }
}

/**
 * Parse `SidebarModulesAdmin` JSON (either V2 layout tree or legacy V1 map)
 * into a canonical V2 `SidebarLayoutConfig`.
 */
export function parseSidebarLayout(
  value: string | null | undefined
): SidebarLayoutConfig {
  if (!value || value.trim() === '') {
    return createDefaultSidebarLayout()
  }

  try {
    const parsed = JSON.parse(value) as unknown
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return createDefaultSidebarLayout()
    }
    const record = parsed as Record<string, unknown>
    if (record.version === SIDEBAR_LAYOUT_VERSION) {
      return parseV2Layout(record)
    }
    return parseLegacyV1Layout(record)
  } catch {
    return createDefaultSidebarLayout()
  }
}

export function serializeSidebarLayout(layout: SidebarLayoutConfig): string {
  const canonical = enforceSidebarLayoutInvariants(layout)
  const payload = {
    version: SIDEBAR_LAYOUT_VERSION,
    default_page: canonical.default_page,
    groups: canonical.groups.map((group) => {
      const alias = sanitizeSidebarAlias(group.alias)
      return {
        id: group.id,
        ...(alias ? { alias } : {}),
        enabled: group.enabled,
        items: group.items.map((item) => {
          const itemAlias = sanitizeSidebarAlias(item.alias)
          return {
            id: item.id,
            ...(itemAlias ? { alias: itemAlias } : {}),
            enabled: item.enabled,
          }
        }),
      }
    }),
  }
  return JSON.stringify(payload)
}

export function findSidebarItemLocation(
  layout: SidebarLayoutConfig,
  itemId: SidebarItemId
): { groupIndex: number; itemIndex: number; group: SidebarLayoutGroup; item: SidebarLayoutItem } | null {
  for (let groupIndex = 0; groupIndex < layout.groups.length; groupIndex++) {
    const group = layout.groups[groupIndex]
    const itemIndex = group.items.findIndex((item) => item.id === itemId)
    if (itemIndex !== -1) {
      return {
        groupIndex,
        itemIndex,
        group,
        item: group.items[itemIndex],
      }
    }
  }
  return null
}

export function isSidebarItemEnabledInLayout(
  layout: SidebarLayoutConfig,
  itemId: SidebarItemId
): boolean {
  const loc = findSidebarItemLocation(layout, itemId)
  if (!loc) return false
  return Boolean(loc.group.enabled && loc.item.enabled)
}

export function isSidebarUrlEnabled(
  url: string,
  layout: SidebarLayoutConfig
): boolean {
  const itemId = SIDEBAR_URL_TO_ITEM_ID[url]
  if (!itemId) {
    return true
  }
  return isSidebarItemEnabledInLayout(layout, itemId)
}

export function isSidebarLegacyModuleEnabled(
  section: string,
  module: string,
  layout: SidebarLayoutConfig
): boolean {
  const itemIds = getLegacyMappedItemIds(section, module)
  if (itemIds.length === 0) {
    return true
  }
  return itemIds.some((itemId) => isSidebarItemEnabledInLayout(layout, itemId))
}

export function getSidebarGroupDefaultTitle(
  groupId: string,
  t: TFunction
): string {
  if (isBuiltinSidebarGroupId(groupId)) {
    return t(BUILTIN_SIDEBAR_GROUP_MAP[groupId].titleKey)
  }
  return groupId
}

export function getSidebarGroupDisplayTitle(
  group: SidebarLayoutGroup,
  t: TFunction
): string {
  const alias = sanitizeSidebarAlias(group.alias)
  if (alias) return alias
  return getSidebarGroupDefaultTitle(group.id, t)
}

export function getSidebarItemDefaultTitle(
  itemId: SidebarItemId,
  runtime: Pick<SidebarRuntimeContext, 'communityName' | 'ticketsName'>,
  role: number,
  t: TFunction
): string {
  const def = SIDEBAR_ITEM_MAP[itemId]
  if (itemId === 'community' && runtime.communityName) {
    return runtime.communityName
  }
  if (itemId === 'tickets' && runtime.ticketsName) {
    return runtime.ticketsName
  }
  if (def.rootTitleKey && role >= ROLE.SUPER_ADMIN) {
    return t(def.rootTitleKey)
  }
  return t(def.titleKey)
}

export function getSidebarItemDisplayTitle(
  item: SidebarLayoutItem,
  runtime: Pick<SidebarRuntimeContext, 'communityName' | 'ticketsName'>,
  role: number,
  t: TFunction
): string {
  const alias = sanitizeSidebarAlias(item.alias)
  if (alias) return alias
  return getSidebarItemDefaultTitle(item.id, runtime, role, t)
}

export function isSidebarFeatureAvailable(
  itemId: SidebarItemId,
  runtime: SidebarRuntimeContext
): boolean {
  if (runtime.showAllDynamicItems) {
    return true
  }
  const gate = SIDEBAR_ITEM_MAP[itemId].featureGate
  if (!gate) return true
  if (gate === 'community') return runtime.communityEnabled
  if (gate === 'tickets') return runtime.ticketsEnabled
  if (gate === 'chat_presets') return runtime.chatPresets.length > 0
  return runtime.exemptionVisible
}

function buildNavItem(
  item: SidebarLayoutItem,
  role: number,
  runtime: SidebarRuntimeContext,
  t: TFunction
): NavItem | null {
  const def = SIDEBAR_ITEM_MAP[item.id]
  if (!def) return null
  if (def.requiredRole !== undefined && role < def.requiredRole) {
    return null
  }
  if (!isSidebarFeatureAvailable(item.id, runtime)) {
    return null
  }

  const title = getSidebarItemDisplayTitle(item, runtime, role, t)

  if (def.type === 'chat-presets') {
    return {
      id: def.id,
      title,
      icon: def.icon,
      type: 'chat-presets',
      presets: runtime.chatPresets,
      serverAddress: runtime.serverAddress,
      requiredRole: def.requiredRole,
    }
  }

  const subItems = def.subItems?.filter(
    (sub) =>
      role >= (sub.requiredRole ?? ROLE.GUEST) &&
      (!sub.featureGate ||
        role >= ROLE.SUPER_ADMIN ||
        runtime.userPortraitVisible)
  )
  if (subItems && subItems.length > 1) {
    return {
      id: def.id,
      title,
      icon: def.icon,
      requiredRole: def.requiredRole,
      items: subItems.map((sub) => ({
        title: t(sub.titleKey),
        url: sub.url,
      })),
    }
  }

  if (!def.url) return null

  return {
    id: def.id,
    title,
    url: def.url,
    icon: def.icon,
    activeUrls: def.activeUrls,
    configUrls: def.configUrls,
    requiredRole: def.requiredRole,
  }
}

/**
 * Pure projection shared by the live application sidebar and the low-code
 * layout previewer. Guarantees identical group ordering, cross-group moves,
 * aliases, role filtering, and empty-group hiding.
 */
export function resolveSidebarNavGroups(params: {
  layout: SidebarLayoutConfig
  role: number
  runtime: SidebarRuntimeContext
  t: TFunction
}): NavGroup[] {
  const { layout, role, runtime, t } = params
  const resolved: NavGroup[] = []

  for (const group of layout.groups) {
    if (!group.enabled) continue

    const items: NavItem[] = []
    for (const item of group.items) {
      if (!item.enabled) continue
      const built = buildNavItem(item, role, runtime, t)
      if (built) {
        items.push(built)
      }
    }

    if (items.length > 0) {
      resolved.push({
        id: group.id,
        title: getSidebarGroupDisplayTitle(group, t),
        items,
      })
    }
  }

  return resolved
}

// ============================================================================
// Pure layout mutations for the low-code editor (undo/redo friendly)
// ============================================================================

export function reorderSidebarGroups(
  layout: SidebarLayoutConfig,
  fromIndex: number,
  toIndex: number
): SidebarLayoutConfig {
  if (
    fromIndex === toIndex ||
    fromIndex < 0 ||
    toIndex < 0 ||
    fromIndex >= layout.groups.length ||
    toIndex >= layout.groups.length
  ) {
    return layout
  }
  const next = cloneSidebarLayout(layout)
  const [moved] = next.groups.splice(fromIndex, 1)
  next.groups.splice(toIndex, 0, moved)
  return next
}

export function moveSidebarItem(
  layout: SidebarLayoutConfig,
  itemId: SidebarItemId,
  targetGroupId: string,
  targetIndex?: number
): SidebarLayoutConfig {
  const source = findSidebarItemLocation(layout, itemId)
  if (!source) return layout

  const next = cloneSidebarLayout(layout)
  const sourceGroup = next.groups[source.groupIndex]
  const targetGroupIndex = next.groups.findIndex(
    (group) => group.id === targetGroupId
  )
  if (targetGroupIndex === -1) return layout

  const [movedItem] = sourceGroup.items.splice(source.itemIndex, 1)
  const targetGroup = next.groups[targetGroupIndex]

  const clampedIndex =
    targetIndex === undefined
      ? targetGroup.items.length
      : Math.max(0, Math.min(targetIndex, targetGroup.items.length))
  targetGroup.items.splice(clampedIndex, 0, movedItem)

  return enforceSidebarLayoutInvariants(next)
}

export function addCustomSidebarGroup(
  layout: SidebarLayoutConfig,
  rawAlias: string
): { layout: SidebarLayoutConfig; groupId: string | null } {
  const alias = sanitizeSidebarAlias(rawAlias)
  if (!alias || layout.groups.length >= MAX_SIDEBAR_GROUPS) {
    return { layout, groupId: null }
  }

  const existingIds = new Set(layout.groups.map((group) => group.id))
  let counter = 1
  let candidateId = `custom_${counter}`
  while (existingIds.has(candidateId)) {
    counter += 1
    candidateId = `custom_${counter}`
  }

  const next = cloneSidebarLayout(layout)
  next.groups.push({
    id: candidateId,
    alias,
    enabled: true,
    items: [],
  })
  return { layout: next, groupId: candidateId }
}

export function removeCustomSidebarGroup(
  layout: SidebarLayoutConfig,
  groupId: string
): SidebarLayoutConfig {
  if (isBuiltinSidebarGroupId(groupId)) return layout
  const removeIndex = layout.groups.findIndex((group) => group.id === groupId)
  if (removeIndex === -1 || layout.groups.length <= 1) return layout

  const next = cloneSidebarLayout(layout)
  const [removed] = next.groups.splice(removeIndex, 1)

  for (const item of removed.items) {
    const fallbackGroupId: BuiltinSidebarGroupId =
      SIDEBAR_ITEM_MAP[item.id].defaultGroupId
    const targetGroup =
      next.groups.find((group) => group.id === fallbackGroupId) ??
      next.groups[0]
    targetGroup.items.push(item)
  }

  return enforceSidebarLayoutInvariants(next)
}

export function toggleSidebarGroup(
  layout: SidebarLayoutConfig,
  groupId: string,
  enabled: boolean
): SidebarLayoutConfig {
  const next = cloneSidebarLayout(layout)
  const group = next.groups.find((g) => g.id === groupId)
  if (!group) return layout
  if (!enabled && groupContainsLockedItem(group)) {
    return layout
  }
  group.enabled = enabled
  return next
}

export function toggleSidebarItem(
  layout: SidebarLayoutConfig,
  itemId: SidebarItemId,
  enabled: boolean
): SidebarLayoutConfig {
  if (!enabled && SIDEBAR_ITEM_MAP[itemId]?.lockEnabled) {
    return layout
  }
  const next = cloneSidebarLayout(layout)
  const loc = findSidebarItemLocation(next, itemId)
  if (!loc) return layout
  loc.item.enabled = enabled
  return next
}

export function updateSidebarGroupAlias(
  layout: SidebarLayoutConfig,
  groupId: string,
  rawAlias: string
): SidebarLayoutConfig {
  const alias = sanitizeSidebarAliasInput(rawAlias)
  const next = cloneSidebarLayout(layout)
  const group = next.groups.find((g) => g.id === groupId)
  if (!group) return layout
  if (alias) {
    group.alias = alias
  } else {
    delete group.alias
  }
  return next
}

export function updateSidebarItemAlias(
  layout: SidebarLayoutConfig,
  itemId: SidebarItemId,
  rawAlias: string
): SidebarLayoutConfig {
  const alias = sanitizeSidebarAliasInput(rawAlias)
  const next = cloneSidebarLayout(layout)
  const loc = findSidebarItemLocation(next, itemId)
  if (!loc) return layout
  if (alias) {
    loc.item.alias = alias
  } else {
    delete loc.item.alias
  }
  return next
}

export function updateSidebarDefaultPage(
  layout: SidebarLayoutConfig,
  defaultPage: string
): SidebarLayoutConfig {
  const normalized = normalizeLandingPage(defaultPage)
  if (normalized === layout.default_page) return layout
  const next = cloneSidebarLayout(layout)
  next.default_page = normalized
  return next
}
