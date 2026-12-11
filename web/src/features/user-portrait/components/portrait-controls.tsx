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
import { CalendarDays, RefreshCw } from 'lucide-react'
import { useEffect, useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { DateTimePicker } from '@/components/datetime-picker'
import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { UserIdentity } from '@/components/user-identity'
import { UserSelector } from '@/components/user-selector'
import { cn } from '@/lib/utils'

import { validatePortraitRange } from '../lib/time-range'
import type {
  PortraitGranularity,
  PortraitPreset,
  PortraitRange,
  PortraitSearch,
} from '../types'

type PortraitControlsProps = {
  search: PortraitSearch
  range: PortraitRange | null
  recent?: readonly number[]
  fetching: boolean
  onSelectUser?: (userId?: number) => void
  onChangeRange: (search: Partial<PortraitSearch>) => void
  onRefresh: () => void
}

export function PortraitControls(props: PortraitControlsProps) {
  const { t } = useTranslation()
  const pickerId = useId()
  const [customOpen, setCustomOpen] = useState(false)
  const [draftStart, setDraftStart] = useState<Date>()
  const [draftEnd, setDraftEnd] = useState<Date>()
  const selectUser = props.onSelectUser
  const showUserSelector = selectUser !== undefined
  const preset = props.search.preset ?? '7d'
  const presetOptions: [PortraitPreset, string][] = [
    ['today', t('Today')],
    ['24h', t('Last 24 hours')],
    ['yesterday', t('Yesterday')],
    ['7d', t('Last 7 Days')],
    ['this_week', t('This week')],
    ['30d', t('Last 30 Days')],
    ['this_month', t('This month')],
    ['last_month', t('Last month')],
  ]
  const granularities: { value: PortraitGranularity; label: string }[] = [
    { value: 'hour', label: t('Hourly') },
    { value: 'day', label: t('Daily') },
    { value: 'week', label: t('Weekly') },
    { value: 'month', label: t('Monthly') },
  ]

  useEffect(() => {
    if (!showUserSelector) return

    const focusPicker = (event: KeyboardEvent) => {
      if (
        event.key !== '/' ||
        event.defaultPrevented ||
        event.repeat ||
        event.altKey ||
        event.ctrlKey ||
        event.metaKey
      ) {
        return
      }
      if (
        event.target instanceof Element &&
        event.target.closest(
          'input,textarea,select,[contenteditable],[role="dialog"],[role="menu"],[role="listbox"]'
        )
      ) {
        return
      }
      event.preventDefault()
      document.getElementById(pickerId)?.focus()
    }
    window.addEventListener('keydown', focusPicker)
    return () => window.removeEventListener('keydown', focusPicker)
  }, [pickerId, showUserSelector])

  function setCustomRangeOpen(open: boolean) {
    if (open) {
      const start = props.range?.start_timestamp
      const end = props.range?.end_timestamp
      setDraftStart(start ? new Date(start * 1000) : undefined)
      setDraftEnd(end ? new Date(end * 1000) : undefined)
    }
    setCustomOpen(open)
  }

  const start = draftStart ? Math.floor(draftStart.getTime() / 1000) : undefined
  const end = draftEnd ? Math.floor(draftEnd.getTime() / 1000) : undefined
  const valid = validatePortraitRange(start, end)
  const refreshButton = (
    <Button
      variant='ghost'
      size='icon-sm'
      className='ml-auto'
      title={t('Refresh')}
      aria-label={t('Refresh')}
      disabled={props.fetching}
      onClick={props.onRefresh}
    >
      <RefreshCw
        aria-hidden='true'
        className={cn(props.fetching && 'motion-safe:animate-spin')}
      />
    </Button>
  )

  return (
    <div
      className={cn(
        'bg-background/95 rounded-xl border px-3 py-3 shadow-xs backdrop-blur md:px-4',
        showUserSelector && props.search.userId && 'sticky top-0 z-20'
      )}
    >
      {selectUser && (
        <div className='flex flex-wrap items-center gap-2.5'>
          <div className='flex min-w-0 flex-1 items-center gap-2 sm:max-w-sm'>
            <div className='min-w-0 flex-1'>
              <UserSelector
                id={pickerId}
                value={props.search.userId}
                onChange={selectUser}
              />
            </div>
            <kbd
              aria-hidden='true'
              className='border-border bg-muted/60 text-muted-foreground hidden shrink-0 rounded border px-1.5 font-mono text-xs sm:inline'
            >
              /
            </kbd>
          </div>
          {props.recent && props.recent.length > 0 && (
            <div className='flex min-w-0 flex-wrap items-center gap-1.5 max-sm:basis-full'>
              <span className='text-muted-foreground mr-0.5 text-xs'>
                {t('Recently viewed')}
              </span>
              {props.recent.map((id) => (
                <Button
                  key={id}
                  variant='ghost'
                  size='sm'
                  className='border-border/75 max-w-40 border px-2 font-normal'
                  onClick={() => selectUser(id)}
                >
                  <UserIdentity userId={id} />
                </Button>
              ))}
            </div>
          )}
          {refreshButton}
        </div>
      )}
      {props.search.userId && (
        <div
          className={cn(
            'flex flex-wrap items-center justify-between gap-2',
            showUserSelector && 'mt-2.5 border-t pt-2.5'
          )}
        >
          <div
            role='group'
            aria-label={t('Date Range')}
            className='flex min-w-0 flex-wrap items-center gap-1'
          >
            {presetOptions.map(([key, label]) => (
              <Button
                key={key}
                size='sm'
                variant={preset === key ? 'secondary' : 'ghost'}
                aria-pressed={preset === key}
                onClick={() =>
                  props.onChangeRange({
                    preset: key,
                    start: undefined,
                    end: undefined,
                    granularity: undefined,
                  })
                }
              >
                {label}
              </Button>
            ))}
            <Dialog
              open={customOpen}
              onOpenChange={setCustomRangeOpen}
              title={t('Custom time range')}
              description={t('Choose a start and end time within 366 days.')}
              contentClassName='sm:max-w-md'
              trigger={
                <Button
                  size='sm'
                  variant={preset === 'custom' ? 'secondary' : 'ghost'}
                  aria-pressed={preset === 'custom'}
                >
                  <CalendarDays aria-hidden='true' />
                  {t('Custom')}
                </Button>
              }
              footer={
                <>
                  <Button
                    variant='outline'
                    onClick={() => setCustomOpen(false)}
                  >
                    {t('Cancel')}
                  </Button>
                  <Button
                    disabled={!valid}
                    onClick={() => {
                      props.onChangeRange({
                        preset: 'custom',
                        start,
                        end,
                        granularity: undefined,
                      })
                      setCustomOpen(false)
                    }}
                  >
                    {t('Apply')}
                  </Button>
                </>
              }
            >
              <div className='space-y-3'>
                <div className='space-y-1.5'>
                  <Label htmlFor={`${pickerId}-start`}>{t('Start Time')}</Label>
                  <DateTimePicker
                    id={`${pickerId}-start`}
                    label={t('Start Time')}
                    value={draftStart}
                    onChange={setDraftStart}
                  />
                </div>
                <div className='space-y-1.5'>
                  <Label htmlFor={`${pickerId}-end`}>{t('End Time')}</Label>
                  <DateTimePicker
                    id={`${pickerId}-end`}
                    label={t('End Time')}
                    value={draftEnd}
                    onChange={setDraftEnd}
                  />
                </div>
              </div>
            </Dialog>
          </div>
          <div className='ml-auto flex items-center gap-1.5'>
            <Select
              value={props.range?.granularity ?? 'day'}
              items={granularities}
              onValueChange={(value) => {
                if (value) props.onChangeRange({ granularity: value })
              }}
            >
              <SelectTrigger aria-label={t('Chart interval')}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  {granularities.map((item) => (
                    <SelectItem key={item.value} value={item.value}>
                      {item.label}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
            {!showUserSelector && refreshButton}
          </div>
        </div>
      )}
    </div>
  )
}
