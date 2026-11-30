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
  ArrowDown,
  ArrowUp,
  FolderOpen,
  Lock,
  RotateCcw,
  SlidersHorizontal,
  Tag,
  Trash2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Separator } from '@/components/ui/separator'
import { Switch } from '@/components/ui/switch'
import { ROLE } from '@/lib/roles'
import {
  findSidebarItemLocation,
  getSidebarGroupDefaultTitle,
  getSidebarGroupDisplayTitle,
  getSidebarItemDefaultTitle,
  groupContainsLockedItem,
  type SidebarLayoutConfig,
  type SidebarRuntimeContext,
} from '@/lib/sidebar-modules'
import {
  MAX_SIDEBAR_ALIAS_LENGTH,
  SIDEBAR_ITEM_MAP,
  isBuiltinSidebarGroupId,
  type SidebarItemId,
} from '@/lib/sidebar-registry'

import type { SidebarEditorSelection } from './types'

type SidebarInspectorPanelProps = {
  layout: SidebarLayoutConfig
  selection: SidebarEditorSelection
  runtime: SidebarRuntimeContext
  disabled?: boolean
  onSelect: (selection: SidebarEditorSelection) => void
  onUpdateGroupAlias: (groupId: string, alias: string) => void
  onToggleGroup: (groupId: string, enabled: boolean) => void
  onMoveGroup: (groupIndex: number, direction: 'up' | 'down') => void
  onRequestDeleteGroup: (groupId: string) => void
  onUpdateItemAlias: (itemId: SidebarItemId, alias: string) => void
  onToggleItem: (itemId: SidebarItemId, enabled: boolean) => void
  onMoveItemToGroup: (itemId: SidebarItemId, targetGroupId: string) => void
  onMoveItemWithinGroup: (itemId: SidebarItemId, direction: 'up' | 'down') => void
}

function getRoleBadgeLabel(
  requiredRole: number | undefined,
  t: (key: string) => string
): string {
  if (requiredRole === ROLE.SUPER_ADMIN) return t('Super Admin')
  if (requiredRole === ROLE.ADMIN) return t('Admin')
  return t('All users')
}

export function SidebarInspectorPanel(props: SidebarInspectorPanelProps) {
  const { t } = useTranslation()

  const aliasedNodes: {
    key: string
    label: string
    original: string
    selection: SidebarEditorSelection
  }[] = []
  for (const group of props.layout.groups) {
    if (group.alias && isBuiltinSidebarGroupId(group.id)) {
      aliasedNodes.push({
        key: `g:${group.id}`,
        label: group.alias,
        original: getSidebarGroupDefaultTitle(group.id, t),
        selection: { kind: 'group', groupId: group.id },
      })
    }
    for (const item of group.items) {
      if (item.alias) {
        aliasedNodes.push({
          key: `i:${item.id}`,
          label: item.alias,
          original: getSidebarItemDefaultTitle(
            item.id,
            props.runtime,
            ROLE.SUPER_ADMIN,
            t
          ),
          selection: { kind: 'item', itemId: item.id },
        })
      }
    }
  }

  if (!props.selection) {
    return (
      <div className='bg-card flex flex-col gap-3 rounded-xl border p-4'>
        <div className='flex items-center gap-2'>
          <SlidersHorizontal
            className='text-muted-foreground size-4'
            aria-hidden='true'
          />
          <h4 className='text-sm font-semibold'>{t('Properties')}</h4>
        </div>
        <p className='text-muted-foreground text-xs leading-relaxed'>
          {t(
            'Select any group or menu item from the layout canvas or preview to edit its display alias, visibility, or target group.'
          )}
        </p>
        {aliasedNodes.length > 0 && (
          <>
            <Separator />
            <div className='flex flex-col gap-2'>
              <div className='flex items-center justify-between'>
                <span className='text-muted-foreground text-xs font-medium'>
                  {t('Active aliases')}
                </span>
                <Badge variant='secondary'>{aliasedNodes.length}</Badge>
              </div>
              <div className='flex flex-wrap gap-1.5'>
                {aliasedNodes.map((node) => (
                  <button
                    key={node.key}
                    type='button'
                    onClick={() => props.onSelect(node.selection)}
                    className='bg-muted/60 hover:bg-muted inline-flex max-w-full items-center gap-1 rounded-md border px-2 py-1 text-xs transition-colors'
                  >
                    <Tag className='text-primary size-3 shrink-0' />
                    <span className='truncate font-medium'>{node.label}</span>
                    <span className='text-muted-foreground truncate'>
                      ({node.original})
                    </span>
                  </button>
                ))}
              </div>
            </div>
          </>
        )}
      </div>
    )
  }

  if (props.selection.kind === 'group') {
    const selectedGroupId = props.selection.groupId
    const groupIndex = props.layout.groups.findIndex(
      (g) => g.id === selectedGroupId
    )
    const group = groupIndex >= 0 ? props.layout.groups[groupIndex] : null
    if (!group) return null

    const isBuiltin = isBuiltinSidebarGroupId(group.id)
    const defaultTitle = getSidebarGroupDefaultTitle(group.id, t)
    const locked = groupContainsLockedItem(group)
    const aliasValue = group.alias ?? ''
    const aliasLength = [...aliasValue].length

    return (
      <div className='bg-card flex flex-col gap-3.5 rounded-xl border p-4'>
        <div className='flex items-start justify-between gap-2'>
          <div className='flex min-w-0 items-center gap-2'>
            <div className='bg-primary/10 text-primary flex size-8 shrink-0 items-center justify-center rounded-lg'>
              <FolderOpen className='size-4' aria-hidden='true' />
            </div>
            <div className='min-w-0'>
              <h4 className='truncate text-sm font-semibold'>
                {getSidebarGroupDisplayTitle(group, t)}
              </h4>
              <div className='mt-0.5 flex flex-wrap items-center gap-1.5'>
                <Badge variant='outline'>
                  {isBuiltin ? t('Built-in group') : t('Custom group')}
                </Badge>
                <span className='text-muted-foreground font-mono text-[11px]'>
                  {group.id}
                </span>
              </div>
            </div>
          </div>
        </div>

        <Separator />

        <div className='flex flex-col gap-1.5'>
          <div className='flex items-center justify-between gap-2'>
            <Label htmlFor='sidebar-group-alias' className='text-xs'>
              {t('Display alias')}
            </Label>
            <span className='text-muted-foreground text-[11px] tabular-nums'>
              {aliasLength}/{MAX_SIDEBAR_ALIAS_LENGTH}
            </span>
          </div>
          <div className='flex items-center gap-1.5'>
            <Input
              id='sidebar-group-alias'
              value={aliasValue}
              maxLength={MAX_SIDEBAR_ALIAS_LENGTH}
              disabled={props.disabled}
              placeholder={isBuiltin ? defaultTitle : t('Enter group name')}
              onChange={(event) =>
                props.onUpdateGroupAlias(group.id, event.target.value)
              }
              className='h-8 text-sm'
            />
            {isBuiltin && (
              <Button
                type='button'
                variant='outline'
                size='icon-sm'
                disabled={props.disabled || !aliasValue}
                aria-label={t('Reset group alias')}
                title={t('Reset to default name')}
                onClick={() => props.onUpdateGroupAlias(group.id, '')}
              >
                <RotateCcw className='size-3.5' aria-hidden='true' />
              </Button>
            )}
          </div>
          <p className='text-muted-foreground text-[11px] leading-relaxed'>
            {isBuiltin
              ? t(
                  'Shown as the section heading for all users. Leave blank to use the default localized title.'
                )
              : t('Custom groups require a visible heading name.')}
          </p>
        </div>

        <div className='bg-muted/40 flex items-center justify-between gap-3 rounded-lg border px-3 py-2.5'>
          <div className='min-w-0'>
            <p className='text-xs font-medium'>{t('Group visibility')}</p>
            <p className='text-muted-foreground text-[11px]'>
              {locked
                ? t('Locked on because this group contains System Settings.')
                : t('Hide or show all entries inside this group.')}
            </p>
          </div>
          <Switch
            aria-label={t('Toggle group visibility')}
            checked={group.enabled}
            disabled={props.disabled || locked}
            onCheckedChange={(checked) =>
              props.onToggleGroup(group.id, checked)
            }
          />
        </div>

        <div className='flex items-center justify-between gap-2'>
          <span className='text-muted-foreground text-xs'>
            {t('Group position')}
          </span>
          <div className='flex items-center gap-1'>
            <Button
              type='button'
              variant='outline'
              size='xs'
              disabled={props.disabled || groupIndex === 0}
              onClick={() => props.onMoveGroup(groupIndex, 'up')}
            >
              <ArrowUp className='size-3' aria-hidden='true' />
              <span>{t('Move up')}</span>
            </Button>
            <Button
              type='button'
              variant='outline'
              size='xs'
              disabled={
                props.disabled || groupIndex === props.layout.groups.length - 1
              }
              onClick={() => props.onMoveGroup(groupIndex, 'down')}
            >
              <ArrowDown className='size-3' aria-hidden='true' />
              <span>{t('Move down')}</span>
            </Button>
          </div>
        </div>

        {!isBuiltin && (
          <>
            <Separator />
            <Button
              type='button'
              variant='destructive'
              size='sm'
              disabled={props.disabled}
              onClick={() => props.onRequestDeleteGroup(group.id)}
              className='w-full'
            >
              <Trash2 data-icon='inline-start' />
              <span>{t('Delete custom group')}</span>
            </Button>
          </>
        )}
      </div>
    )
  }

  const location = findSidebarItemLocation(props.layout, props.selection.itemId)
  if (!location) return null

  const { group, item, itemIndex } = location
  const def = SIDEBAR_ITEM_MAP[item.id]
  const Icon = def.icon
  const defaultTitle = getSidebarItemDefaultTitle(
    item.id,
    props.runtime,
    ROLE.SUPER_ADMIN,
    t
  )
  const aliasValue = item.alias ?? ''
  const aliasLength = [...aliasValue].length

  return (
    <div className='bg-card flex flex-col gap-3.5 rounded-xl border p-4'>
      <div className='flex items-start gap-2.5'>
        <div className='bg-primary/10 text-primary flex size-8 shrink-0 items-center justify-center rounded-lg'>
          <Icon className='size-4' aria-hidden='true' />
        </div>
        <div className='min-w-0 flex-1'>
          <h4 className='truncate text-sm font-semibold'>
            {aliasValue || defaultTitle}
          </h4>
          <p className='text-muted-foreground mt-0.5 text-[11px]'>
            {t(def.descriptionKey)}
          </p>
          <div className='mt-1.5 flex flex-wrap items-center gap-1.5'>
            <Badge variant='outline'>
              {getRoleBadgeLabel(def.requiredRole, t)}
            </Badge>
            {def.url && (
              <span className='text-muted-foreground font-mono text-[11px]'>
                {def.url}
              </span>
            )}
            {def.lockEnabled && (
              <Badge variant='secondary'>
                <Lock className='size-3' aria-hidden='true' />
                {t('Required')}
              </Badge>
            )}
          </div>
        </div>
      </div>

      <Separator />

      <div className='flex flex-col gap-1.5'>
        <div className='flex items-center justify-between gap-2'>
          <Label htmlFor='sidebar-item-alias' className='text-xs'>
            {t('Menu display alias')}
          </Label>
          <span className='text-muted-foreground text-[11px] tabular-nums'>
            {aliasLength}/{MAX_SIDEBAR_ALIAS_LENGTH}
          </span>
        </div>
        <div className='flex items-center gap-1.5'>
          <Input
            id='sidebar-item-alias'
            value={aliasValue}
            maxLength={MAX_SIDEBAR_ALIAS_LENGTH}
            disabled={props.disabled}
            placeholder={defaultTitle}
            onChange={(event) =>
              props.onUpdateItemAlias(item.id, event.target.value)
            }
            className='h-8 text-sm'
          />
          <Button
            type='button'
            variant='outline'
            size='icon-sm'
            disabled={props.disabled || !aliasValue}
            aria-label={t('Reset menu alias')}
            title={t('Reset to default name')}
            onClick={() => props.onUpdateItemAlias(item.id, '')}
          >
            <RotateCcw className='size-3.5' aria-hidden='true' />
          </Button>
        </div>
        <p className='text-muted-foreground text-[11px] leading-relaxed'>
          {t(
            'Displayed to users in the sidebar, collapsed tooltips, and command menu. Leave blank to restore default name.'
          )}
        </p>
      </div>

      <div className='flex flex-col gap-1.5'>
        <Label htmlFor='sidebar-item-group' className='text-xs'>
          {t('Target group')}
        </Label>
        <NativeSelect
          id='sidebar-item-group'
          value={group.id}
          disabled={props.disabled}
          className='w-full'
          onChange={(event) =>
            props.onMoveItemToGroup(item.id, event.target.value)
          }
        >
          {props.layout.groups.map((targetGroup) => (
            <NativeSelectOption key={targetGroup.id} value={targetGroup.id}>
              {getSidebarGroupDisplayTitle(targetGroup, t)}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </div>

      <div className='flex items-center justify-between gap-2'>
        <span className='text-muted-foreground text-xs'>
          {t('Order in group')}
        </span>
        <div className='flex items-center gap-1'>
          <Button
            type='button'
            variant='outline'
            size='xs'
            disabled={props.disabled || itemIndex === 0}
            onClick={() => props.onMoveItemWithinGroup(item.id, 'up')}
          >
            <ArrowUp className='size-3' aria-hidden='true' />
            <span>{t('Move up')}</span>
          </Button>
          <Button
            type='button'
            variant='outline'
            size='xs'
            disabled={props.disabled || itemIndex === group.items.length - 1}
            onClick={() => props.onMoveItemWithinGroup(item.id, 'down')}
          >
            <ArrowDown className='size-3' aria-hidden='true' />
            <span>{t('Move down')}</span>
          </Button>
        </div>
      </div>

      <div className='bg-muted/40 flex items-center justify-between gap-3 rounded-lg border px-3 py-2.5'>
        <div className='min-w-0'>
          <p className='text-xs font-medium'>{t('Show in sidebar')}</p>
          <p className='text-muted-foreground text-[11px]'>
            {def.lockEnabled
              ? t('System Settings stays enabled so administrators keep access.')
              : t('Controls whether this menu item is visible globally.')}
          </p>
        </div>
        <Switch
          aria-label={t('Toggle item visibility')}
          checked={item.enabled}
          disabled={props.disabled || Boolean(def.lockEnabled)}
          onCheckedChange={(checked) => props.onToggleItem(item.id, checked)}
        />
      </div>
    </div>
  )
}
