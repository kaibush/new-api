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
  ChevronRight,
  Eye,
  PanelLeftClose,
  PanelLeftOpen,
  Sparkles,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { NavItem } from '@/components/layout/types'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { useStatus } from '@/hooks/use-status'
import { resolveConsoleLandingFromLayout } from '@/lib/console-landing'
import { ROLE } from '@/lib/roles'
import {
  resolveSidebarNavGroups,
  type SidebarLayoutConfig,
  type SidebarRuntimeContext,
} from '@/lib/sidebar-modules'
import {
  SIDEBAR_URL_TO_ITEM_ID,
  type SidebarItemId,
} from '@/lib/sidebar-registry'
import { cn } from '@/lib/utils'

import type { SidebarEditorSelection } from './types'

type SidebarLivePreviewProps = {
  layout: SidebarLayoutConfig
  runtime: SidebarRuntimeContext
  selection: SidebarEditorSelection
  onSelect: (selection: SidebarEditorSelection) => void
}

type PreviewRoleKey = 'user' | 'admin' | 'root'

const ROLE_VALUE_MAP: Record<PreviewRoleKey, number> = {
  user: ROLE.USER,
  admin: ROLE.ADMIN,
  root: ROLE.SUPER_ADMIN,
}

function PreviewNavRow(props: {
  item: NavItem
  collapsed: boolean
  active: boolean
  selected: boolean
  onActivate: () => void
}) {
  const Icon = props.item.icon
  const children =
    props.item.type === 'chat-presets'
      ? props.item.presets.map((preset) => ({
          key: preset.id,
          title: preset.name,
        }))
      : props.item.items?.map((sub) => ({ key: sub.url, title: sub.title }))
  const [open, setOpen] = useState(false)

  const buttonContent = (
    <button
      type='button'
      onClick={props.onActivate}
      aria-label={props.item.title}
      aria-current={props.active ? 'page' : undefined}
      className={cn(
        'text-sidebar-foreground hover:bg-sidebar-accent hover:text-sidebar-accent-foreground flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs font-medium transition-colors',
        props.collapsed && 'justify-center px-0',
        props.active &&
          'bg-sidebar-accent text-sidebar-accent-foreground font-semibold',
        props.selected && 'ring-primary/50 ring-2'
      )}
    >
      {Icon && <Icon className='size-4 shrink-0' aria-hidden='true' />}
      {!props.collapsed && (
        <>
          <span className='min-w-0 flex-1 truncate'>{props.item.title}</span>
          {Boolean(children?.length) && (
            <ChevronRight
              className={cn(
                'text-muted-foreground size-3.5 shrink-0 transition-transform duration-150',
                open && 'rotate-90'
              )}
              aria-hidden='true'
            />
          )}
        </>
      )}
    </button>
  )

  if (props.collapsed) {
    return (
      <Tooltip>
        <TooltipTrigger render={buttonContent} />
        <TooltipContent side='right'>{props.item.title}</TooltipContent>
      </Tooltip>
    )
  }

  if (children?.length) {
    return (
      <Collapsible open={open} onOpenChange={setOpen}>
        <CollapsibleTrigger render={buttonContent} />
        <CollapsibleContent>
          <div className='border-sidebar-border ms-3.5 mt-0.5 flex flex-col gap-0.5 border-s ps-2.5'>
            {children.map((sub) => (
              <div
                key={sub.key}
                className='text-sidebar-foreground/80 truncate rounded-md px-2 py-1 text-xs'
              >
                {sub.title}
              </div>
            ))}
          </div>
        </CollapsibleContent>
      </Collapsible>
    )
  }

  return buttonContent
}

export function SidebarLivePreview(props: SidebarLivePreviewProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const [roleKey, setRoleKey] = useState<PreviewRoleKey>('user')
  const [collapsed, setCollapsed] = useState(false)
  const [showDynamic, setShowDynamic] = useState(false)
  const [activePreviewId, setActivePreviewId] = useState<string | null>(null)

  const effectiveRuntime = useMemo<SidebarRuntimeContext>(
    () => ({
      ...props.runtime,
      showAllDynamicItems: showDynamic,
    }),
    [props.runtime, showDynamic]
  )

  const navGroups = useMemo(
    () =>
      resolveSidebarNavGroups({
        layout: props.layout,
        role: ROLE_VALUE_MAP[roleKey],
        runtime: effectiveRuntime,
        t,
      }),
    [props.layout, roleKey, effectiveRuntime, t]
  )

  const landing = resolveConsoleLandingFromLayout(
    props.layout,
    { role: ROLE_VALUE_MAP[roleKey] },
    showDynamic || props.runtime.communityEnabled
  )
  const activeId = navGroups.some((group) =>
    group.items.some((item) => item.id === activePreviewId)
  )
    ? activePreviewId
    : SIDEBAR_URL_TO_ITEM_ID[landing]

  const siteName =
    typeof status?.system_name === 'string' && status.system_name.trim()
      ? status.system_name
      : 'New API'

  const visibleItemCount = navGroups.reduce(
    (sum, group) => sum + group.items.length,
    0
  )

  return (
    <TooltipProvider>
      <section
        aria-label={t('Live preview')}
        className='bg-card flex flex-col overflow-hidden rounded-xl border'
      >
        <div className='flex items-center justify-between gap-2 border-b px-3.5 py-2.5'>
          <div className='flex min-w-0 items-center gap-2'>
            <Eye className='text-primary size-4 shrink-0' aria-hidden='true' />
            <h4 className='truncate text-sm font-semibold'>
              {t('Live preview')}
            </h4>
            <Badge variant='secondary'>{visibleItemCount}</Badge>
          </div>
          <Button
            type='button'
            variant='ghost'
            size='icon-sm'
            aria-label={
              collapsed ? t('Expand preview sidebar') : t('Collapse preview sidebar')
            }
            title={
              collapsed ? t('Expand preview sidebar') : t('Collapse preview sidebar')
            }
            onClick={() => setCollapsed((prev) => !prev)}
          >
            {collapsed ? (
              <PanelLeftOpen className='size-4' aria-hidden='true' />
            ) : (
              <PanelLeftClose className='size-4' aria-hidden='true' />
            )}
          </Button>
        </div>

        <div className='bg-muted/30 flex flex-col gap-2 border-b px-3 py-2'>
          <Tabs
            value={roleKey}
            onValueChange={(value) => setRoleKey(value as PreviewRoleKey)}
          >
            <TabsList className='w-full'>
              <TabsTrigger value='user' className='text-xs'>
                {t('User')}
              </TabsTrigger>
              <TabsTrigger value='admin' className='text-xs'>
                {t('Admin')}
              </TabsTrigger>
              <TabsTrigger value='root' className='text-xs'>
                {t('Super Admin')}
              </TabsTrigger>
            </TabsList>
          </Tabs>

          <label className='flex cursor-pointer items-center justify-between gap-2 px-0.5'>
            <span className='text-muted-foreground inline-flex items-center gap-1.5 text-[11px]'>
              <Sparkles className='size-3 shrink-0' aria-hidden='true' />
              {t('Include dynamic modules')}
            </span>
            <Switch
              size='sm'
              checked={showDynamic}
              onCheckedChange={setShowDynamic}
            />
          </label>
        </div>

        {/* Simulated app shell */}
        <div className='bg-muted/20 flex min-h-[420px] items-stretch justify-center p-3'>
          <div
            className={cn(
              'bg-sidebar text-sidebar-foreground border-sidebar-border flex flex-col overflow-hidden rounded-lg border shadow-sm transition-all duration-200',
              collapsed ? 'w-[58px]' : 'w-full max-w-[248px]'
            )}
          >
            {/* Brand bar */}
            <div
              className={cn(
                'border-sidebar-border flex h-10 shrink-0 items-center gap-2 border-b px-3',
                collapsed && 'justify-center px-0'
              )}
            >
              <span className='bg-primary text-primary-foreground flex size-5 shrink-0 items-center justify-center rounded-md text-[10px] font-bold'>
                {siteName.slice(0, 1).toUpperCase()}
              </span>
              {!collapsed && (
                <span className='truncate text-xs font-semibold tracking-tight'>
                  {siteName}
                </span>
              )}
            </div>

            {/* Sidebar groups */}
            <div className='max-h-[440px] flex-1 overflow-y-auto'>
              <div className='flex flex-col gap-2 p-2'>
                {navGroups.length === 0 ? (
                  <div className='text-muted-foreground flex flex-col items-center justify-center gap-1 px-2 py-10 text-center text-xs'>
                    <span>{t('No visible entries for this role')}</span>
                  </div>
                ) : (
                  navGroups.map((group) => {
                    const groupSelected =
                      props.selection?.kind === 'group' &&
                      props.selection.groupId === group.id
                    return (
                      <div key={group.id || group.title} className='flex flex-col gap-0.5'>
                        {!collapsed && (
                          <button
                            type='button'
                            onClick={() => {
                              if (group.id) {
                                props.onSelect({
                                  kind: 'group',
                                  groupId: group.id,
                                })
                              }
                            }}
                            className={cn(
                              'text-muted-foreground/80 hover:text-foreground mb-0.5 flex items-center rounded px-2 py-0.5 text-left text-[10px] font-semibold tracking-wider uppercase transition-colors',
                              groupSelected && 'bg-primary/10 text-primary'
                            )}
                          >
                            <span className='truncate'>{group.title}</span>
                          </button>
                        )}
                        {group.items.map((item) => {
                          const itemId = item.id as SidebarItemId | undefined
                          const isSelected =
                            props.selection?.kind === 'item' &&
                            props.selection.itemId === itemId
                          const isActive =
                            Boolean(itemId) && activeId === itemId
                          return (
                            <PreviewNavRow
                              key={itemId ?? item.title}
                              item={item}
                              collapsed={collapsed}
                              active={isActive}
                              selected={isSelected}
                              onActivate={() => {
                                if (!itemId) return
                                setActivePreviewId(itemId)
                                props.onSelect({ kind: 'item', itemId })
                              }}
                            />
                          )
                        })}
                      </div>
                    )
                  })
                )}
              </div>
            </div>
          </div>
        </div>
      </section>
    </TooltipProvider>
  )
}
