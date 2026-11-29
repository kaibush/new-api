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
import { Filter, RotateCcw, Calendar, Search } from 'lucide-react'
import { useId, useState } from 'react'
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
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { UsernameFilter } from '@/components/username-filter'
import {
  TIME_GRANULARITY_OPTIONS,
  TIME_RANGE_PRESETS,
} from '@/features/dashboard/constants'
import { getDashboardPresetRange } from '@/features/dashboard/lib/filters'
import type { DashboardFilters } from '@/features/dashboard/types'
import dayjs from '@/lib/dayjs'
import type { TimeGranularity } from '@/lib/time'
import { useAuthStore } from '@/stores/auth-store'

interface ModelsFilterProps {
  // The filters currently applied to the dashboard. The dialog edits a copy of
  // these so reopening it never discards a manually picked range.
  currentFilters: DashboardFilters
  onFilterChange: (filters: DashboardFilters) => void
  onReset?: () => void
  customOnly?: boolean
  titleKey?: string
  descriptionKey?: string
}

/**
 * Section divider component for better visual organization
 */
const SectionDivider = ({ label }: { label: string }) => (
  <div className='relative'>
    <div className='absolute inset-0 flex items-center'>
      <span className='w-full border-t' />
    </div>
    <div className='relative flex justify-center text-xs uppercase'>
      <span className='bg-background text-muted-foreground px-2'>{label}</span>
    </div>
  </div>
)

export function ModelsFilter(props: ModelsFilterProps) {
  const { t } = useTranslation()
  const id = useId()
  // 使用已缓存的用户数据，避免重复调用 API
  const user = useAuthStore((state) => state.auth.user)
  const isAdmin = (user?.role ?? 0) >= 10

  const [open, setOpen] = useState(false)
  const [filters, setFilters] = useState<Partial<DashboardFilters>>(
    props.currentFilters
  )
  const start = filters.start_timestamp
  const end = filters.end_timestamp
  let rangeError: string | undefined
  if (!start || !Number.isFinite(start.getTime())) {
    rangeError = t('Select start time')
  } else if (!end || !Number.isFinite(end.getTime())) {
    rangeError = t('Select end time')
  } else if (
    end < start ||
    (end.getTime() === start.getTime() && !filters.rangePreset)
  ) {
    rangeError = t('End time must be after start time')
  } else if (!isAdmin && end.getTime() - start.getTime() > 30 * 86_400_000) {
    rangeError = t('Select a range of 30 days or less')
  }

  const handleOpenChange = (nextOpen: boolean) => {
    // Sync the editing state from the applied filters every time the dialog
    // opens so a previously applied manual range is preserved.
    if (nextOpen) {
      setFilters(
        props.customOnly
          ? { ...props.currentFilters, rangePreset: undefined }
          : props.currentFilters
      )
    }
    setOpen(nextOpen)
  }

  const handleApply = () => {
    if (!start || !end || rangeError) return
    props.onFilterChange({
      ...filters,
      start_timestamp: start,
      end_timestamp: end,
      username: filters.username?.trim() || undefined,
    })
    setOpen(false)
  }

  const handleReset = () => {
    props.onReset?.()
    setOpen(false)
  }

  const handleChange = <Key extends keyof DashboardFilters>(
    field: Key,
    value: Partial<DashboardFilters>[Key]
  ) => {
    setFilters((prev) => ({
      ...prev,
      [field]: value,
      ...(field === 'start_timestamp' || field === 'end_timestamp'
        ? { rangePreset: undefined }
        : {}),
    }))
  }

  return (
    <Dialog
      open={open}
      onOpenChange={handleOpenChange}
      trigger={
        props.customOnly ? (
          <Button
            variant={props.currentFilters.rangePreset ? 'outline' : 'secondary'}
            size='sm'
          >
            <Calendar />
            {t('Custom')}
          </Button>
        ) : (
          <Button variant='outline' size='sm'>
            <Filter className='mr-2 h-4 w-4' />
            {t('Filter')}
          </Button>
        )
      }
      title={
        props.customOnly
          ? t('Custom Time Range')
          : t(props.titleKey ?? 'Model Analytics Filters')
      }
      description={
        props.customOnly
          ? t('Times are local. Usage is grouped by the hour.')
          : t(
              props.descriptionKey ??
                'Filter the model analytics view by time range and user.'
            )
      }
      contentClassName={
        props.customOnly
          ? 'sm:max-w-md'
          : 'max-sm:h-dvh max-sm:w-screen max-sm:max-w-none max-sm:rounded-none max-sm:p-4 sm:max-w-lg'
      }
      contentHeight={props.customOnly ? 'auto' : 'min(48vh, 460px)'}
      footerClassName='grid grid-cols-2 gap-2 sm:flex'
      footer={
        <>
          {props.customOnly ? (
            <Button variant='outline' onClick={() => setOpen(false)}>
              {t('Cancel')}
            </Button>
          ) : (
            <Button onClick={handleReset} variant='outline' type='button'>
              <RotateCcw className='mr-2 h-4 w-4' />
              {t('Reset')}
            </Button>
          )}
          <Button
            onClick={handleApply}
            disabled={Boolean(rangeError)}
            type='button'
          >
            <Search className='mr-2 h-4 w-4' />
            {t('Apply Filters')}
          </Button>
        </>
      }
    >
      <div className='grid gap-2.5 py-2'>
        {/* Quick time range selection */}
        {!props.customOnly && (
          <>
            <div className='grid gap-2'>
              <Label className='flex items-center gap-2'>
                <Calendar className='h-4 w-4' />
                {t('Quick Range')}
              </Label>
              <div className='grid grid-cols-2 gap-2 sm:flex'>
                {TIME_RANGE_PRESETS.map((range) => (
                  <Button
                    key={range.value}
                    type='button'
                    size='sm'
                    variant={
                      filters.rangePreset === range.value
                        ? 'default'
                        : 'outline'
                    }
                    aria-pressed={filters.rangePreset === range.value}
                    onClick={() =>
                      setFilters((prev) => ({
                        ...prev,
                        ...getDashboardPresetRange(range.value),
                      }))
                    }
                    className='flex-1'
                  >
                    {t(range.label)}
                  </Button>
                ))}
              </div>
            </div>

            <SectionDivider label={t('Custom Time Range')} />
          </>
        )}

        {/* Custom time range */}
        <div className='grid gap-2.5'>
          <div className='grid gap-2'>
            <Label htmlFor={`${id}-start`}>{t('Start Time')}</Label>
            <DateTimePicker
              id={`${id}-start`}
              label={t('Start Time')}
              value={filters.start_timestamp}
              onChange={(date) =>
                handleChange('start_timestamp', date || undefined)
              }
              placeholder={t('Select start time')}
            />
          </div>

          <div className='grid gap-2'>
            <Label htmlFor={`${id}-end`}>{t('End Time')}</Label>
            <DateTimePicker
              id={`${id}-end`}
              label={t('End Time')}
              value={filters.end_timestamp}
              onChange={(date) =>
                handleChange('end_timestamp', date || undefined)
              }
              placeholder={t('Select end time')}
            />
          </div>
          {rangeError && (
            <p role='alert' className='text-destructive text-sm'>
              {rangeError}
            </p>
          )}
        </div>

        {!props.customOnly && (
          <>
            <SectionDivider label={t('Chart Settings')} />

            <div className='grid gap-2'>
              <Label htmlFor='time_granularity'>{t('Time Granularity')}</Label>
              <Select
                items={TIME_GRANULARITY_OPTIONS.map((option) => ({
                  value: option.value,
                  label: t(option.label),
                }))}
                value={filters.time_granularity}
                onValueChange={(value) =>
                  handleChange('time_granularity', value as TimeGranularity)
                }
              >
                <SelectTrigger id='time_granularity'>
                  <SelectValue placeholder={t('Select time granularity')} />
                </SelectTrigger>
                <SelectContent alignItemWithTrigger={false}>
                  <SelectGroup>
                    {TIME_GRANULARITY_OPTIONS.map((option) => (
                      <SelectItem key={option.value} value={option.value}>
                        {t(option.label)}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </div>

            {/* Admin-only fields */}
            {isAdmin && (
              <>
                <SectionDivider label={t('Admin Only')} />

                <div className='grid gap-2'>
                  <Label htmlFor='username'>{t('Username')}</Label>
                  <UsernameFilter
                    id='username'
                    enabled={open}
                    value={filters.username}
                    onValueChange={(value) => handleChange('username', value)}
                  />
                </div>
              </>
            )}
          </>
        )}
      </div>
    </Dialog>
  )
}

export function ModelsQuickFilter(props: {
  filters: DashboardFilters
  onFiltersChange: (filters: DashboardFilters) => void
  showUsername?: boolean
}) {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  return (
    <div className='flex min-w-0 flex-col gap-2 md:flex-row md:flex-wrap md:items-center'>
      <div className='flex min-w-0 flex-wrap items-center gap-2'>
        <Tabs
          className='min-w-0'
          value={props.filters.rangePreset ?? null}
          onValueChange={(value) => {
            const preset = TIME_RANGE_PRESETS.find(
              (range) => range.value === value
            )
            if (preset) {
              props.onFiltersChange({
                ...props.filters,
                ...getDashboardPresetRange(preset.value),
              })
            }
          }}
        >
          <TabsList
            aria-label={t('Quick Range')}
            className='max-w-full flex-wrap justify-start group-data-horizontal/tabs:h-auto'
          >
            {TIME_RANGE_PRESETS.map((range) => (
              <TabsTrigger
                key={range.value}
                value={range.value}
                className='min-h-7 px-2 text-xs'
              >
                {t(range.label)}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>
        <ModelsFilter
          customOnly
          currentFilters={props.filters}
          onFilterChange={props.onFiltersChange}
        />
      </div>
      {props.showUsername !== false && (user?.role ?? 0) >= 10 && (
        <div className='w-full min-w-0 md:w-64 md:shrink-0'>
          <UsernameFilter
            selectionOnly
            value={props.filters.username}
            onValueChange={(username) =>
              props.onFiltersChange({
                ...props.filters,
                username: username || undefined,
              })
            }
          />
        </div>
      )}
      <span className='text-muted-foreground text-xs tabular-nums md:ms-auto'>
        {dayjs(props.filters.start_timestamp).format('YYYY-MM-DD HH:mm')} –{' '}
        {dayjs(props.filters.end_timestamp).format('YYYY-MM-DD HH:mm')}
      </span>
    </div>
  )
}
