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
import { useQuery } from '@tanstack/react-query'
import { FolderPlus, Redo2, RotateCcw, Save, Undo2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { getChatStatus } from '@/features/community/api'
import { ticketSettingsQuery } from '@/features/tickets/api'
import { useMediaQuery } from '@/hooks/use-media-query'
import {
  CONSOLE_LANDING_PAGES,
  getAvailableConsolePagesFromLayout,
} from '@/lib/console-landing'
import { ROLE } from '@/lib/roles'
import {
  addCustomSidebarGroup,
  createDefaultSidebarLayout,
  enforceSidebarLayoutInvariants,
  findSidebarItemLocation,
  getSidebarGroupDisplayTitle,
  moveSidebarItem,
  removeCustomSidebarGroup,
  reorderSidebarGroups,
  toggleSidebarGroup,
  toggleSidebarItem,
  updateSidebarDefaultPage,
  updateSidebarGroupAlias,
  updateSidebarItemAlias,
  type SidebarLayoutConfig,
  type SidebarRuntimeContext,
} from '@/lib/sidebar-modules'
import {
  MAX_SIDEBAR_ALIAS_LENGTH,
  MAX_SIDEBAR_GROUPS,
  isBuiltinSidebarGroupId,
  type SidebarItemId,
} from '@/lib/sidebar-registry'
import { useAuthStore } from '@/stores/auth-store'

import {
  SettingsPageActionsPortal,
  SettingsPageTitleStatusPortal,
} from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'
import { SidebarEditorCanvas } from './sidebar-editor/sidebar-editor-canvas'
import { SidebarInspectorPanel } from './sidebar-editor/sidebar-inspector-panel'
import { SidebarLivePreview } from './sidebar-editor/sidebar-live-preview'
import type { SidebarEditorSelection } from './sidebar-editor/types'
import { useSidebarEditorHistory } from './sidebar-editor/use-sidebar-editor-history'

type SidebarModulesSectionProps = {
  layout: SidebarLayoutConfig
  initialSerialized: string
}

export function SidebarModulesSection(props: SidebarModulesSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const user = useAuthStore((state) => state.auth.user)
  const community = useQuery({
    queryKey: ['community-status'],
    queryFn: getChatStatus,
    staleTime: 30_000,
  })
  const tickets = useQuery({
    ...ticketSettingsQuery,
    enabled: Boolean(user?.id),
  })

  const normalizedInitial = useMemo(
    () => enforceSidebarLayoutInvariants(props.layout),
    [props.layout]
  )

  const {
    layout,
    currentSerialized,
    isDirty,
    canUndo,
    canRedo,
    commit,
    undo,
    redo,
  } = useSidebarEditorHistory(normalizedInitial, props.initialSerialized)

  const [selection, setSelection] = useState<SidebarEditorSelection>({
    kind: 'item',
    itemId: 'overview',
  })
  const [newGroupName, setNewGroupName] = useState('')
  const [resetDialogOpen, setResetDialogOpen] = useState(false)
  const [deleteGroupId, setDeleteGroupId] = useState<string | null>(null)
  const [mobileTab, setMobileTab] = useState<'canvas' | 'preview'>('canvas')
  const isCompactLayout = useMediaQuery('(max-width: 1023px)')

  const runtime = useMemo<SidebarRuntimeContext>(
    () => ({
      communityEnabled: community.data?.enabled === true,
      communityName: community.data?.name || undefined,
      ticketsEnabled: tickets.data?.enabled === true && !tickets.isError,
      ticketsName: tickets.data?.name || undefined,
      exemptionVisible: true,
    }),
    [
      community.data?.enabled,
      community.data?.name,
      tickets.data?.enabled,
      tickets.data?.name,
      tickets.isError,
    ]
  )

  const availablePages = useMemo(
    () =>
      getAvailableConsolePagesFromLayout(
        layout,
        { role: user?.role ?? ROLE.SUPER_ADMIN },
        community.data?.enabled === true
      ),
    [layout, user?.role, community.data?.enabled]
  )

  const stats = useMemo(() => {
    let visibleItems = 0
    let totalItems = 0
    let aliasedCount = 0
    for (const group of layout.groups) {
      if (group.alias) aliasedCount += 1
      for (const item of group.items) {
        totalItems += 1
        if (group.enabled && item.enabled) visibleItems += 1
        if (item.alias) aliasedCount += 1
      }
    }
    return {
      groupCount: layout.groups.length,
      visibleItems,
      totalItems,
      aliasedCount,
    }
  }, [layout])

  const hasInvalidCustomGroup = useMemo(
    () =>
      layout.groups.some(
        (group) =>
          !isBuiltinSidebarGroupId(group.id) && !(group.alias ?? '').trim()
      ),
    [layout.groups]
  )

  const handleSave = () => {
    if (!isDirty || hasInvalidCustomGroup || updateOption.isPending) return
    updateOption.mutate({
      key: 'SidebarModulesAdmin',
      value: currentSerialized,
    })
  }

  const handleConfirmReset = () => {
    commit(() => createDefaultSidebarLayout())
    setSelection({ kind: 'item', itemId: 'overview' })
    setResetDialogOpen(false)
  }

  const handleAddGroup = () => {
    const trimmed = newGroupName.trim()
    if (!trimmed) return
    let createdId: string | null = null
    commit((current) => {
      const result = addCustomSidebarGroup(current, trimmed)
      createdId = result.groupId
      return result.layout
    })
    if (createdId) {
      setSelection({ kind: 'group', groupId: createdId })
      setNewGroupName('')
    }
  }

  const handleRequestDeleteGroup = (groupId: string) => {
    const group = layout.groups.find((g) => g.id === groupId)
    if (!group) return
    if (group.items.length === 0) {
      commit((current) => removeCustomSidebarGroup(current, groupId))
      if (selection?.kind === 'group' && selection.groupId === groupId) {
        setSelection(null)
      }
      return
    }
    setDeleteGroupId(groupId)
  }

  const handleConfirmDeleteGroup = () => {
    if (!deleteGroupId) return
    const targetId = deleteGroupId
    commit((current) => removeCustomSidebarGroup(current, targetId))
    if (selection?.kind === 'group' && selection.groupId === targetId) {
      setSelection(null)
    }
    setDeleteGroupId(null)
  }

  const handleMoveGroup = (groupIndex: number, direction: 'up' | 'down') => {
    const targetIndex = direction === 'up' ? groupIndex - 1 : groupIndex + 1
    commit((current) => reorderSidebarGroups(current, groupIndex, targetIndex))
  }

  const handleMoveItemWithinGroup = (
    itemId: SidebarItemId,
    direction: 'up' | 'down'
  ) => {
    commit((current) => {
      const loc = findSidebarItemLocation(current, itemId)
      if (!loc) return current
      const targetIndex =
        direction === 'up' ? loc.itemIndex - 1 : loc.itemIndex + 1
      if (targetIndex < 0 || targetIndex >= loc.group.items.length) {
        return current
      }
      return moveSidebarItem(current, itemId, loc.group.id, targetIndex)
    })
  }

  const pendingDeleteGroup = deleteGroupId
    ? layout.groups.find((g) => g.id === deleteGroupId)
    : null

  const inspectorPanel = (
    <SidebarInspectorPanel
      layout={layout}
      selection={selection}
      runtime={runtime}
      disabled={updateOption.isPending}
      onSelect={setSelection}
      onUpdateGroupAlias={(groupId, alias) =>
        commit((current) => updateSidebarGroupAlias(current, groupId, alias))
      }
      onToggleGroup={(groupId, enabled) =>
        commit((current) => toggleSidebarGroup(current, groupId, enabled))
      }
      onMoveGroup={handleMoveGroup}
      onRequestDeleteGroup={handleRequestDeleteGroup}
      onUpdateItemAlias={(itemId, alias) =>
        commit((current) => updateSidebarItemAlias(current, itemId, alias))
      }
      onToggleItem={(itemId, enabled) =>
        commit((current) => toggleSidebarItem(current, itemId, enabled))
      }
      onMoveItemToGroup={(itemId, targetGroupId) =>
        commit((current) => moveSidebarItem(current, itemId, targetGroupId))
      }
      onMoveItemWithinGroup={handleMoveItemWithinGroup}
    />
  )

  const previewPanel = (
    <SidebarLivePreview
      layout={layout}
      runtime={runtime}
      selection={selection}
      onSelect={setSelection}
    />
  )

  return (
    <SettingsSection title={t('Sidebar modules')}>
      <SettingsPageTitleStatusPortal>
        {isDirty && <Badge variant='warning'>{t('Unsaved changes')}</Badge>}
      </SettingsPageTitleStatusPortal>

      <SettingsPageActionsPortal>
        <Button
          type='button'
          variant='outline'
          size='icon-sm'
          disabled={!canUndo || updateOption.isPending}
          aria-label={t('Undo')}
          title={t('Undo')}
          onClick={undo}
        >
          <Undo2 className='size-3.5' aria-hidden='true' />
        </Button>
        <Button
          type='button'
          variant='outline'
          size='icon-sm'
          disabled={!canRedo || updateOption.isPending}
          aria-label={t('Redo')}
          title={t('Redo')}
          onClick={redo}
        >
          <Redo2 className='size-3.5' aria-hidden='true' />
        </Button>
        <Button
          type='button'
          size='sm'
          variant='outline'
          disabled={updateOption.isPending}
          onClick={() => setResetDialogOpen(true)}
        >
          <RotateCcw data-icon='inline-start' />
          <span>{t('Reset to default')}</span>
        </Button>
        <Button
          type='button'
          size='sm'
          disabled={updateOption.isPending || !isDirty || hasInvalidCustomGroup}
          onClick={handleSave}
        >
          <Save data-icon='inline-start' />
          <span>
            {updateOption.isPending
              ? t('Saving...')
              : t('Save sidebar modules')}
          </span>
        </Button>
      </SettingsPageActionsPortal>

      {/* Top low-code control bar */}
      <div className='bg-card grid gap-3 rounded-xl border p-3.5 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]'>
        <div className='flex flex-col gap-1.5'>
          <Label htmlFor='sidebar-default-console-page' className='text-xs'>
            {t('Default console page')}
          </Label>
          <NativeSelect
            id='sidebar-default-console-page'
            value={layout.default_page}
            disabled={updateOption.isPending}
            className='w-full'
            onChange={(event) =>
              commit((current) =>
                updateSidebarDefaultPage(current, event.target.value)
              )
            }
          >
            {CONSOLE_LANDING_PAGES.map((page) => {
              const loc = findSidebarItemLocation(layout, page.itemId)
              const alias = loc?.item.alias
              const defaultLabel = t(page.labelKey)
              const label = alias ? `${alias} (${defaultLabel})` : defaultLabel
              return (
                <NativeSelectOption
                  key={page.url}
                  value={page.url}
                  disabled={
                    !availablePages.some(
                      (available) => available.url === page.url
                    )
                  }
                >
                  {label}
                </NativeSelectOption>
              )
            })}
          </NativeSelect>
          <p className='text-muted-foreground text-[11px]'>
            {t(
              'Choose the default page opened from Console or after sign-in. Unavailable pages fall back to an accessible sidebar page.'
            )}
          </p>
        </div>

        <div className='flex flex-col justify-between gap-2'>
          <div className='flex flex-col gap-1.5'>
            <div className='flex items-center justify-between gap-2'>
              <Label htmlFor='sidebar-new-group-name' className='text-xs'>
                {t('Add custom group')}
              </Label>
              <div className='flex flex-wrap items-center gap-1.5'>
                <Badge variant='outline'>
                  {t('{{count}} groups', { count: stats.groupCount })}
                </Badge>
                <Badge variant='outline'>
                  {t('{{visible}}/{{total}} visible', {
                    visible: stats.visibleItems,
                    total: stats.totalItems,
                  })}
                </Badge>
                {stats.aliasedCount > 0 && (
                  <Badge variant='secondary'>
                    {t('{{count}} aliased', { count: stats.aliasedCount })}
                  </Badge>
                )}
              </div>
            </div>
            <div className='flex items-center gap-2'>
              <Input
                id='sidebar-new-group-name'
                value={newGroupName}
                maxLength={MAX_SIDEBAR_ALIAS_LENGTH}
                disabled={
                  updateOption.isPending ||
                  layout.groups.length >= MAX_SIDEBAR_GROUPS
                }
                placeholder={t('New group name (e.g. AI Workspace)')}
                onChange={(event) => setNewGroupName(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === 'Enter') {
                    event.preventDefault()
                    handleAddGroup()
                  }
                }}
                className='h-8 text-xs'
              />
              <Button
                type='button'
                variant='outline'
                size='sm'
                disabled={
                  updateOption.isPending ||
                  !newGroupName.trim() ||
                  layout.groups.length >= MAX_SIDEBAR_GROUPS
                }
                onClick={handleAddGroup}
              >
                <FolderPlus data-icon='inline-start' />
                <span>{t('Add group')}</span>
              </Button>
            </div>
          </div>
          <p className='text-muted-foreground text-[11px]'>
            {t(
              'Drag groups to reorder or drag any menu item across groups. Click a node to edit its display alias.'
            )}
          </p>
        </div>
      </div>

      {isCompactLayout ? (
        <Tabs
          value={mobileTab}
          onValueChange={(value) => setMobileTab(value as 'canvas' | 'preview')}
        >
          <TabsList className='w-full'>
            <TabsTrigger value='canvas'>{t('Layout editor')}</TabsTrigger>
            <TabsTrigger value='preview'>{t('Live preview')}</TabsTrigger>
          </TabsList>
          <TabsContent value='canvas' className='mt-3 flex flex-col gap-3'>
            {inspectorPanel}
            <SidebarEditorCanvas
              layout={layout}
              runtime={runtime}
              selection={selection}
              disabled={updateOption.isPending}
              onSelect={setSelection}
              onCommitLayout={commit}
              onToggleGroup={(groupId, enabled) =>
                commit((current) =>
                  toggleSidebarGroup(current, groupId, enabled)
                )
              }
              onToggleItem={(itemId, enabled) =>
                commit((current) => toggleSidebarItem(current, itemId, enabled))
              }
              onMoveGroup={handleMoveGroup}
              onRequestDeleteGroup={handleRequestDeleteGroup}
            />
          </TabsContent>
          <TabsContent value='preview' className='mt-3'>
            {previewPanel}
          </TabsContent>
        </Tabs>
      ) : (
        <div className='grid gap-4 lg:grid-cols-[minmax(0,1fr)_320px] lg:items-start xl:grid-cols-[minmax(0,1.25fr)_290px_280px]'>
          <div className='min-w-0 lg:row-span-2 xl:row-span-1'>
            <SidebarEditorCanvas
              layout={layout}
              runtime={runtime}
              selection={selection}
              disabled={updateOption.isPending}
              onSelect={setSelection}
              onCommitLayout={commit}
              onToggleGroup={(groupId, enabled) =>
                commit((current) =>
                  toggleSidebarGroup(current, groupId, enabled)
                )
              }
              onToggleItem={(itemId, enabled) =>
                commit((current) => toggleSidebarItem(current, itemId, enabled))
              }
              onMoveGroup={handleMoveGroup}
              onRequestDeleteGroup={handleRequestDeleteGroup}
            />
          </div>

          <div className='min-w-0 lg:col-start-2 lg:row-start-1 xl:sticky xl:top-0'>
            {inspectorPanel}
          </div>

          <div className='min-w-0 lg:col-start-2 lg:row-start-2 xl:sticky xl:top-0 xl:col-start-3 xl:row-start-1'>
            {previewPanel}
          </div>
        </div>
      )}

      <ConfirmDialog
        open={resetDialogOpen}
        onOpenChange={setResetDialogOpen}
        title={t('Reset sidebar layout to default?')}
        desc={t(
          'This restores the default groups, menu order, visibility switches, aliases, and default console page in the editor. Click Save to publish.'
        )}
        confirmText={t('Reset to default')}
        destructive
        handleConfirm={handleConfirmReset}
      />

      <ConfirmDialog
        open={Boolean(pendingDeleteGroup)}
        onOpenChange={(open) => {
          if (!open) setDeleteGroupId(null)
        }}
        title={t('Delete custom group?')}
        desc={t(
          'Menu items inside "{{name}}" will be moved back to their default groups.',
          {
            name: pendingDeleteGroup
              ? getSidebarGroupDisplayTitle(pendingDeleteGroup, t)
              : '',
          }
        )}
        confirmText={t('Delete')}
        destructive
        handleConfirm={handleConfirmDeleteGroup}
      />
    </SettingsSection>
  )
}
