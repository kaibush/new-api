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
import {
  DndContext,
  DragOverlay,
  KeyboardSensor,
  PointerSensor,
  closestCenter,
  closestCorners,
  pointerWithin,
  useDroppable,
  useSensor,
  useSensors,
  type CollisionDetection,
  type DragEndEvent,
  type DragOverEvent,
  type DragStartEvent,
} from '@dnd-kit/core'
import {
  SortableContext,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import {
  ArrowDown,
  ArrowUp,
  ChevronDown,
  ChevronRight,
  GripVertical,
  Lock,
  Pencil,
  Search,
  Tag,
  Trash2,
  X,
} from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { ROLE } from '@/lib/roles'
import {
  findSidebarItemLocation,
  getSidebarGroupDefaultTitle,
  getSidebarGroupDisplayTitle,
  getSidebarItemDefaultTitle,
  getSidebarItemDisplayTitle,
  groupContainsLockedItem,
  moveSidebarItem,
  reorderSidebarGroups,
  type SidebarLayoutConfig,
  type SidebarLayoutGroup,
  type SidebarLayoutItem,
  type SidebarRuntimeContext,
} from '@/lib/sidebar-modules'
import {
  SIDEBAR_ITEM_MAP,
  isBuiltinSidebarGroupId,
  type SidebarItemId,
} from '@/lib/sidebar-registry'
import { cn } from '@/lib/utils'

import {
  parseDragId,
  toGroupDragId,
  toGroupDropzoneId,
  toItemDragId,
  type SidebarEditorSelection,
} from './types'

type SidebarEditorCanvasProps = {
  layout: SidebarLayoutConfig
  runtime: SidebarRuntimeContext
  selection: SidebarEditorSelection
  disabled?: boolean
  onSelect: (selection: SidebarEditorSelection) => void
  onCommitLayout: (
    updater: (current: SidebarLayoutConfig) => SidebarLayoutConfig
  ) => void
  onToggleGroup: (groupId: string, enabled: boolean) => void
  onToggleItem: (itemId: SidebarItemId, enabled: boolean) => void
  onMoveGroup: (groupIndex: number, direction: 'up' | 'down') => void
  onRequestDeleteGroup: (groupId: string) => void
}

function isDynamicItemInactive(
  itemId: SidebarItemId,
  runtime: SidebarRuntimeContext
): boolean {
  const gate = SIDEBAR_ITEM_MAP[itemId].featureGate
  if (!gate) return false
  if (gate === 'community') return !runtime.communityEnabled
  if (gate === 'tickets') return !runtime.ticketsEnabled
  return !runtime.exemptionVisible
}

function SortableItemRow(props: {
  item: SidebarLayoutItem
  groupEnabled: boolean
  runtime: SidebarRuntimeContext
  selected: boolean
  dragDisabled: boolean
  disabled?: boolean
  onSelect: () => void
  onToggle: (enabled: boolean) => void
}) {
  const { t } = useTranslation()
  const def = SIDEBAR_ITEM_MAP[props.item.id]
  const Icon = def.icon
  const defaultTitle = getSidebarItemDefaultTitle(
    props.item.id,
    props.runtime,
    ROLE.SUPER_ADMIN,
    t
  )
  const displayTitle = getSidebarItemDisplayTitle(
    props.item,
    props.runtime,
    ROLE.SUPER_ADMIN,
    t
  )
  const hasAlias = Boolean(props.item.alias)
  const dynamicOff = isDynamicItemInactive(props.item.id, props.runtime)

  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({
    id: toItemDragId(props.item.id),
    disabled: props.dragDisabled || props.disabled,
  })

  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
  }

  return (
    <div
      ref={setNodeRef}
      style={style}
      data-testid={`sidebar-item-row-${props.item.id}`}
      className={cn(
        'bg-background group/row flex items-center gap-2 rounded-lg border px-2 py-1.5 transition-colors',
        props.selected
          ? 'border-primary/60 bg-primary/[0.04] ring-primary/20 ring-1'
          : 'hover:border-border/80 hover:bg-muted/30',
        (!props.groupEnabled || !props.item.enabled) && 'opacity-55',
        isDragging && 'opacity-30 shadow-none'
      )}
    >
      <button
        type='button'
        {...attributes}
        {...listeners}
        disabled={props.dragDisabled || props.disabled}
        aria-label={t('Drag {{name}}', { name: displayTitle })}
        className={cn(
          'text-muted-foreground hover:text-foreground flex size-6 shrink-0 items-center justify-center rounded transition-colors',
          props.dragDisabled || props.disabled
            ? 'cursor-not-allowed opacity-35'
            : 'cursor-grab touch-none active:cursor-grabbing'
        )}
      >
        <GripVertical className='size-3.5' aria-hidden='true' />
      </button>

      <button
        type='button'
        onClick={props.onSelect}
        className='flex min-w-0 flex-1 items-center gap-2 text-left'
      >
        <span className='bg-muted/70 text-foreground/80 flex size-7 shrink-0 items-center justify-center rounded-md'>
          <Icon className='size-3.5' aria-hidden='true' />
        </span>

        <div className='min-w-0 flex-1'>
          <div className='flex items-center gap-1.5'>
            <span className='truncate text-xs font-medium'>{displayTitle}</span>
            {hasAlias && (
              <Badge variant='secondary' className='h-4 px-1.5 text-[10px]'>
                <Tag className='size-2.5' aria-hidden='true' />
                {t('Aliased')}
              </Badge>
            )}
            {def.requiredRole === ROLE.SUPER_ADMIN && (
              <Badge variant='outline' className='h-4 px-1.5 text-[10px]'>
                {t('Super Admin')}
              </Badge>
            )}
            {def.requiredRole === ROLE.ADMIN && (
              <Badge variant='outline' className='h-4 px-1.5 text-[10px]'>
                {t('Admin')}
              </Badge>
            )}
            {dynamicOff && (
              <Badge variant='warning' className='h-4 px-1.5 text-[10px]'>
                {t('Feature off')}
              </Badge>
            )}
            {def.lockEnabled && (
              <Lock
                className='text-muted-foreground size-3 shrink-0'
                aria-hidden='true'
              />
            )}
          </div>
          {hasAlias && (
            <p className='text-muted-foreground truncate text-[11px]'>
              {t('Default')}: {defaultTitle}
            </p>
          )}
        </div>
      </button>

      <div className='flex shrink-0 items-center gap-1'>
        <Button
          type='button'
          variant='ghost'
          size='icon-xs'
          aria-label={t('Edit {{name}}', { name: displayTitle })}
          title={t('Edit alias and properties')}
          onClick={props.onSelect}
          className='text-muted-foreground hover:text-foreground opacity-75 group-hover/row:opacity-100'
        >
          <Pencil className='size-3' aria-hidden='true' />
        </Button>

        <Switch
          size='sm'
          aria-label={defaultTitle}
          checked={props.item.enabled}
          disabled={
            props.disabled || !props.groupEnabled || Boolean(def.lockEnabled)
          }
          onCheckedChange={props.onToggle}
        />
      </div>
    </div>
  )
}

function SortableGroupCard(props: {
  group: SidebarLayoutGroup
  groupIndex: number
  groupCount: number
  filteredItems: SidebarLayoutItem[]
  collapsed: boolean
  isFiltering: boolean
  selection: SidebarEditorSelection
  runtime: SidebarRuntimeContext
  disabled?: boolean
  onToggleCollapse: () => void
  onSelect: (selection: SidebarEditorSelection) => void
  onToggleGroup: (enabled: boolean) => void
  onToggleItem: (itemId: SidebarItemId, enabled: boolean) => void
  onMoveGroup: (direction: 'up' | 'down') => void
  onRequestDeleteGroup: () => void
}) {
  const { t } = useTranslation()
  const isBuiltin = isBuiltinSidebarGroupId(props.group.id)
  const defaultTitle = getSidebarGroupDefaultTitle(props.group.id, t)
  const displayTitle = getSidebarGroupDisplayTitle(props.group, t)
  const hasAlias = isBuiltin && Boolean(props.group.alias)
  const locked = groupContainsLockedItem(props.group)
  const selected =
    props.selection?.kind === 'group' &&
    props.selection.groupId === props.group.id

  const {
    attributes,
    listeners,
    setNodeRef: setSortableRef,
    transform,
    transition,
    isDragging,
  } = useSortable({
    id: toGroupDragId(props.group.id),
    disabled: props.isFiltering || props.disabled,
  })

  const { setNodeRef: setDropzoneRef, isOver } = useDroppable({
    id: toGroupDropzoneId(props.group.id),
    disabled: props.isFiltering || props.disabled,
  })

  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
  }

  const enabledCount = props.group.items.filter((item) => item.enabled).length

  return (
    <div
      ref={setSortableRef}
      style={style}
      data-testid={`sidebar-group-card-${props.group.id}`}
      className={cn(
        'bg-card flex flex-col overflow-hidden rounded-xl border transition-colors',
        selected && 'border-primary/60 ring-primary/20 ring-1',
        isOver && 'border-primary bg-primary/[0.03]',
        !props.group.enabled && 'opacity-70',
        isDragging && 'opacity-30'
      )}
    >
      {/* Group header */}
      <div className='bg-muted/35 flex items-center gap-1.5 border-b px-2.5 py-2'>
        <button
          type='button'
          {...attributes}
          {...listeners}
          disabled={props.isFiltering || props.disabled}
          aria-label={t('Drag group {{name}}', { name: displayTitle })}
          className={cn(
            'text-muted-foreground hover:text-foreground flex size-6 shrink-0 items-center justify-center rounded',
            props.isFiltering || props.disabled
              ? 'cursor-not-allowed opacity-35'
              : 'cursor-grab touch-none active:cursor-grabbing'
          )}
        >
          <GripVertical className='size-3.5' aria-hidden='true' />
        </button>

        <Button
          type='button'
          variant='ghost'
          size='icon-xs'
          aria-label={
            props.collapsed ? t('Expand group') : t('Collapse group')
          }
          onClick={props.onToggleCollapse}
        >
          {props.collapsed ? (
            <ChevronRight className='size-3.5' aria-hidden='true' />
          ) : (
            <ChevronDown className='size-3.5' aria-hidden='true' />
          )}
        </Button>

        <button
          type='button'
          onClick={() =>
            props.onSelect({ kind: 'group', groupId: props.group.id })
          }
          className='flex min-w-0 flex-1 items-center gap-1.5 text-left'
        >
          <span className='truncate text-xs font-semibold tracking-wide'>
            {displayTitle}
          </span>
          {hasAlias && (
            <span className='text-muted-foreground truncate text-[11px]'>
              ({defaultTitle})
            </span>
          )}
          {!isBuiltin && (
            <Badge variant='secondary' className='h-4 px-1.5 text-[10px]'>
              {t('Custom')}
            </Badge>
          )}
          <span className='text-muted-foreground ms-auto shrink-0 text-[11px] tabular-nums'>
            {enabledCount}/{props.group.items.length}
          </span>
        </button>

        <div className='flex shrink-0 items-center gap-0.5'>
          <Button
            type='button'
            variant='ghost'
            size='icon-xs'
            disabled={props.disabled || props.groupIndex === 0}
            aria-label={t('Move group up')}
            onClick={() => props.onMoveGroup('up')}
          >
            <ArrowUp className='size-3' aria-hidden='true' />
          </Button>
          <Button
            type='button'
            variant='ghost'
            size='icon-xs'
            disabled={
              props.disabled || props.groupIndex === props.groupCount - 1
            }
            aria-label={t('Move group down')}
            onClick={() => props.onMoveGroup('down')}
          >
            <ArrowDown className='size-3' aria-hidden='true' />
          </Button>
          {!isBuiltin && (
            <Button
              type='button'
              variant='ghost'
              size='icon-xs'
              disabled={props.disabled}
              aria-label={t('Delete group {{name}}', { name: displayTitle })}
              onClick={props.onRequestDeleteGroup}
              className='text-muted-foreground hover:text-destructive'
            >
              <Trash2 className='size-3' aria-hidden='true' />
            </Button>
          )}
          <Switch
            size='sm'
            aria-label={t('Toggle group {{name}}', { name: defaultTitle })}
            checked={props.group.enabled}
            disabled={props.disabled || locked}
            onCheckedChange={props.onToggleGroup}
            className='ms-1'
          />
        </div>
      </div>

      {/* Group item dropzone */}
      {!props.collapsed && (
        <div
          ref={setDropzoneRef}
          className='flex min-h-[44px] flex-col gap-1.5 p-2'
        >
          <SortableContext
            items={props.filteredItems.map((item) => toItemDragId(item.id))}
            strategy={verticalListSortingStrategy}
          >
            {props.filteredItems.length === 0 ? (
              <div
                className={cn(
                  'text-muted-foreground flex min-h-10 items-center justify-center rounded-lg border border-dashed px-3 py-2 text-center text-xs transition-colors',
                  isOver && 'border-primary bg-primary/5 text-primary'
                )}
              >
                {props.isFiltering
                  ? t('No matching entries in this group')
                  : t('Drag any menu item here')}
              </div>
            ) : (
              props.filteredItems.map((item) => (
                <SortableItemRow
                  key={item.id}
                  item={item}
                  groupEnabled={props.group.enabled}
                  runtime={props.runtime}
                  selected={
                    props.selection?.kind === 'item' &&
                    props.selection.itemId === item.id
                  }
                  dragDisabled={props.isFiltering}
                  disabled={props.disabled}
                  onSelect={() =>
                    props.onSelect({ kind: 'item', itemId: item.id })
                  }
                  onToggle={(enabled) => props.onToggleItem(item.id, enabled)}
                />
              ))
            )}
          </SortableContext>
        </div>
      )}
    </div>
  )
}

export function SidebarEditorCanvas(props: SidebarEditorCanvasProps) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const [collapsedGroups, setCollapsedGroups] = useState<
    Record<string, boolean>
  >({})
  const [activeDragId, setActiveDragId] = useState<string | null>(null)
  const [draggingLayout, setDraggingLayout] =
    useState<SidebarLayoutConfig | null>(null)

  const displayLayout = draggingLayout ?? props.layout
  const trimmedSearch = search.trim().toLowerCase()
  const isFiltering = trimmedSearch.length > 0

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 5 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates })
  )

  const collisionDetection = useCallback<CollisionDetection>((args) => {
    const parsedActive = parseDragId(String(args.active.id))
    if (parsedActive?.kind === 'group') {
      const groupContainers = args.droppableContainers.filter(
        (container) => parseDragId(String(container.id))?.kind === 'group'
      )
      return closestCenter({ ...args, droppableContainers: groupContainers })
    }

    const itemContainers = args.droppableContainers.filter((container) => {
      const parsed = parseDragId(String(container.id))
      return parsed?.kind === 'item' || parsed?.kind === 'dropzone'
    })
    const pointerHits = pointerWithin({
      ...args,
      droppableContainers: itemContainers,
    })
    if (pointerHits.length > 0) return pointerHits
    return closestCorners({ ...args, droppableContainers: itemContainers })
  }, [])

  const handleDragStart = useCallback(
    (event: DragStartEvent) => {
      const id = String(event.active.id)
      setActiveDragId(id)
      const parsed = parseDragId(id)
      if (parsed?.kind === 'item') {
        setDraggingLayout(props.layout)
        props.onSelect({ kind: 'item', itemId: parsed.id })
      } else if (parsed?.kind === 'group') {
        props.onSelect({ kind: 'group', groupId: parsed.id })
      }
    },
    [props]
  )

  const handleDragOver = useCallback((event: DragOverEvent) => {
    const { active, over } = event
    if (!over) return
    const parsedActive = parseDragId(String(active.id))
    const parsedOver = parseDragId(String(over.id))
    if (!parsedActive || parsedActive.kind !== 'item' || !parsedOver) return

    setDraggingLayout((current) => {
      if (!current) return current
      const sourceLoc = findSidebarItemLocation(current, parsedActive.id)
      if (!sourceLoc) return current

      let targetGroupId: string | null = null
      let targetIndex: number | undefined

      if (parsedOver.kind === 'dropzone' || parsedOver.kind === 'group') {
        targetGroupId = parsedOver.id
      } else if (parsedOver.kind === 'item') {
        const overLoc = findSidebarItemLocation(current, parsedOver.id)
        if (!overLoc) return current
        targetGroupId = overLoc.group.id
        targetIndex = overLoc.itemIndex
      }

      if (!targetGroupId) return current
      if (
        sourceLoc.group.id === targetGroupId &&
        (targetIndex === undefined || sourceLoc.itemIndex === targetIndex)
      ) {
        return current
      }

      return moveSidebarItem(current, parsedActive.id, targetGroupId, targetIndex)
    })
  }, [])

  const handleDragEnd = useCallback(
    (event: DragEndEvent) => {
      const { active, over } = event
      const parsedActive = parseDragId(String(active.id))
      const parsedOver = over ? parseDragId(String(over.id)) : null

      if (parsedActive?.kind === 'group' && parsedOver?.kind === 'group') {
        const fromIdx = props.layout.groups.findIndex(
          (g) => g.id === parsedActive.id
        )
        const toIdx = props.layout.groups.findIndex(
          (g) => g.id === parsedOver.id
        )
        if (fromIdx !== -1 && toIdx !== -1 && fromIdx !== toIdx) {
          props.onCommitLayout((current) =>
            reorderSidebarGroups(current, fromIdx, toIdx)
          )
        }
      } else if (parsedActive?.kind === 'item' && draggingLayout) {
        const finalLayout = draggingLayout
        props.onCommitLayout(() => finalLayout)
      }

      setActiveDragId(null)
      setDraggingLayout(null)
    },
    [draggingLayout, props]
  )

  const handleDragCancel = useCallback(() => {
    setActiveDragId(null)
    setDraggingLayout(null)
  }, [])

  const allCollapsed = useMemo(
    () =>
      displayLayout.groups.length > 0 &&
      displayLayout.groups.every((group) => collapsedGroups[group.id]),
    [displayLayout.groups, collapsedGroups]
  )

  const toggleAllCollapsed = () => {
    if (allCollapsed) {
      setCollapsedGroups({})
    } else {
      const next: Record<string, boolean> = {}
      for (const group of displayLayout.groups) {
        next[group.id] = true
      }
      setCollapsedGroups(next)
    }
  }

  const activeOverlayNode = useMemo(() => {
    if (!activeDragId) return null
    const parsed = parseDragId(activeDragId)
    if (!parsed) return null

    if (parsed.kind === 'group') {
      const group = displayLayout.groups.find((g) => g.id === parsed.id)
      if (!group) return null
      return (
        <div className='bg-card border-primary/60 flex items-center gap-2 rounded-xl border px-3 py-2 shadow-lg'>
          <GripVertical className='text-muted-foreground size-3.5' />
          <span className='text-xs font-semibold'>
            {getSidebarGroupDisplayTitle(group, t)}
          </span>
          <Badge variant='secondary'>{group.items.length}</Badge>
        </div>
      )
    }

    if (parsed.kind === 'item') {
      const loc = findSidebarItemLocation(displayLayout, parsed.id)
      if (!loc) return null
      const def = SIDEBAR_ITEM_MAP[parsed.id]
      const Icon = def.icon
      return (
        <div className='bg-card border-primary/60 flex items-center gap-2 rounded-lg border px-3 py-2 shadow-lg'>
          <GripVertical className='text-muted-foreground size-3.5' />
          <Icon className='text-primary size-3.5' />
          <span className='text-xs font-medium'>
            {getSidebarItemDisplayTitle(
              loc.item,
              props.runtime,
              ROLE.SUPER_ADMIN,
              t
            )}
          </span>
        </div>
      )
    }

    return null
  }, [activeDragId, displayLayout, props.runtime, t])

  return (
    <div className='flex flex-col gap-3'>
      {/* Canvas search & expand/collapse bar */}
      <div className='flex flex-wrap items-center gap-2'>
        <div className='relative min-w-[180px] flex-1'>
          <Search
            className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2'
            aria-hidden='true'
          />
          <Input
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            placeholder={t('Filter menu items by name, alias, or path...')}
            aria-label={t('Filter menu items')}
            className='h-8 pr-7 pl-8 text-xs'
          />
          {search && (
            <button
              type='button'
              aria-label={t('Clear search')}
              onClick={() => setSearch('')}
              className='text-muted-foreground hover:text-foreground absolute top-1/2 right-2 -translate-y-1/2'
            >
              <X className='size-3.5' aria-hidden='true' />
            </button>
          )}
        </div>
        <Button
          type='button'
          variant='outline'
          size='sm'
          onClick={toggleAllCollapsed}
        >
          {allCollapsed ? t('Expand all') : t('Collapse all')}
        </Button>
      </div>

      {/* Draggable group & item canvas */}
      <DndContext
        sensors={sensors}
        collisionDetection={collisionDetection}
        onDragStart={handleDragStart}
        onDragOver={handleDragOver}
        onDragEnd={handleDragEnd}
        onDragCancel={handleDragCancel}
      >
        <SortableContext
          items={displayLayout.groups.map((group) => toGroupDragId(group.id))}
          strategy={verticalListSortingStrategy}
        >
          <div className='flex flex-col gap-2.5'>
            {displayLayout.groups.map((group, groupIndex) => {
              const filteredItems = isFiltering
                ? group.items.filter((item) => {
                    const def = SIDEBAR_ITEM_MAP[item.id]
                    const defaultTitle = getSidebarItemDefaultTitle(
                      item.id,
                      props.runtime,
                      ROLE.SUPER_ADMIN,
                      t
                    ).toLowerCase()
                    const alias = (item.alias ?? '').toLowerCase()
                    const url = (def.url ?? '').toLowerCase()
                    return (
                      defaultTitle.includes(trimmedSearch) ||
                      alias.includes(trimmedSearch) ||
                      url.includes(trimmedSearch)
                    )
                  })
                : group.items

              return (
                <SortableGroupCard
                  key={group.id}
                  group={group}
                  groupIndex={groupIndex}
                  groupCount={displayLayout.groups.length}
                  filteredItems={filteredItems}
                  collapsed={Boolean(collapsedGroups[group.id]) && !isFiltering}
                  isFiltering={isFiltering}
                  selection={props.selection}
                  runtime={props.runtime}
                  disabled={props.disabled}
                  onToggleCollapse={() =>
                    setCollapsedGroups((prev) => ({
                      ...prev,
                      [group.id]: !prev[group.id],
                    }))
                  }
                  onSelect={props.onSelect}
                  onToggleGroup={(enabled) =>
                    props.onToggleGroup(group.id, enabled)
                  }
                  onToggleItem={props.onToggleItem}
                  onMoveGroup={(direction) =>
                    props.onMoveGroup(groupIndex, direction)
                  }
                  onRequestDeleteGroup={() =>
                    props.onRequestDeleteGroup(group.id)
                  }
                />
              )
            })}
          </div>
        </SortableContext>

        <DragOverlay>{activeOverlayNode}</DragOverlay>
      </DndContext>
    </div>
  )
}
