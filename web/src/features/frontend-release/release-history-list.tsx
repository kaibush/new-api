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
import type { Table } from '@tanstack/react-table'
import { Eye, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { TimestampCell } from '@/components/activity-time-cell'
import { CopyButton } from '@/components/copy-button'
import { DataTableBulkActions, StaticDataTable } from '@/components/data-table'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { formatNumber } from '@/lib/format'

import type { FrontendRelease } from './store'

type ReleaseHistoryListProps = {
  items: FrontendRelease[]
  activeRevision: number
  locale?: string
  table: Table<FrontendRelease>
  selectedRows: FrontendRelease[]
  isDeleting: boolean
  onView: (release: FrontendRelease) => void
  onDelete: (releases: FrontendRelease[]) => void
}

export function ReleaseHistoryList(props: ReleaseHistoryListProps) {
  const { t } = useTranslation()

  return (
    <>
      <DataTableBulkActions
        table={props.table}
        placement='inline'
        entityName={t('Version release')}
      >
        <Button
          type='button'
          size='sm'
          variant='destructive'
          disabled={props.isDeleting}
          onClick={() => props.onDelete(props.selectedRows)}
        >
          <Trash2 data-icon='inline-start' />
          {t('Delete selected')}
        </Button>
      </DataTableBulkActions>

      <div className='hidden md:block'>
        <StaticDataTable
          data={props.items}
          getRowKey={(row) => row.revision}
          columns={[
            {
              id: 'select',
              className: 'w-11',
              truncate: false,
              header: (
                <Checkbox
                  aria-label={t('Select all')}
                  checked={props.table.getIsAllPageRowsSelected()}
                  indeterminate={props.table.getIsSomePageRowsSelected()}
                  disabled={props.isDeleting}
                  onCheckedChange={(checked) =>
                    props.table.toggleAllPageRowsSelected(!!checked)
                  }
                />
              ),
              cell: (row) => (
                <Checkbox
                  aria-label={t('Select release {{version}}', {
                    version: row.version,
                  })}
                  checked={props.table
                    .getRow(String(row.revision))
                    .getIsSelected()}
                  disabled={props.isDeleting}
                  onCheckedChange={(checked) =>
                    props.table
                      .getRow(String(row.revision))
                      .toggleSelected(!!checked)
                  }
                />
              ),
            },
            {
              id: 'revision',
              header: t('Revision'),
              className: 'w-36',
              truncate: false,
              cell: (row) => {
                const isActive = row.revision === props.activeRevision
                return (
                  <div className='flex items-center gap-2'>
                    <span className='font-mono text-xs font-medium tabular-nums'>
                      #{formatNumber(row.revision, props.locale)}
                    </span>
                    <StatusBadge
                      label={isActive ? t('Active') : t('Historical')}
                      variant={isActive ? 'success' : 'neutral'}
                      copyable={false}
                    />
                  </div>
                )
              },
            },
            {
              id: 'version',
              header: t('Version'),
              className: 'w-56',
              truncate: false,
              cell: (row) => (
                <div className='flex min-w-0 items-center gap-1.5'>
                  <span className='truncate font-medium' title={row.version}>
                    {row.version}
                  </span>
                  <CopyButton
                    value={row.version}
                    size='sm'
                    aria-label={t('Copy version')}
                    tooltip={t('Copy version')}
                  />
                </div>
              ),
            },
            {
              id: 'notes',
              header: t('Release notes'),
              truncate: false,
              cell: (row) =>
                row.notes ? (
                  <p
                    className='text-muted-foreground line-clamp-2 max-w-md text-xs break-words whitespace-pre-wrap'
                    title={row.notes}
                  >
                    {row.notes}
                  </p>
                ) : (
                  <span className='text-muted-foreground text-xs'>
                    {t('No release notes')}
                  </span>
                ),
            },
            {
              id: 'published_at',
              header: t('Published at'),
              className: 'w-44',
              truncate: false,
              cell: (row) => (
                <TimestampCell
                  timestamp={row.published_at}
                  locale={props.locale}
                  justNowLabel={t('Just now')}
                  className='text-muted-foreground text-xs'
                />
              ),
            },
            {
              id: 'actions',
              header: <div className='text-right'>{t('Actions')}</div>,
              className: 'w-32',
              truncate: false,
              cell: (row) => (
                <div className='flex justify-end gap-1.5'>
                  <Button
                    type='button'
                    size='sm'
                    variant='outline'
                    onClick={() => props.onView(row)}
                  >
                    {t('View')}
                  </Button>
                  <Button
                    type='button'
                    size='sm'
                    variant='destructive'
                    disabled={props.isDeleting}
                    onClick={() => props.onDelete([row])}
                  >
                    {t('Delete')}
                  </Button>
                </div>
              ),
            },
          ]}
        />
      </div>

      <div className='space-y-3 md:hidden'>
        {props.items.map((row) => {
          const isActive = row.revision === props.activeRevision
          const tableRow = props.table.getRow(String(row.revision))
          return (
            <div
              key={row.revision}
              className='space-y-3 rounded-lg border p-3.5'
            >
              <div className='flex items-start justify-between gap-2'>
                <div className='flex min-w-0 items-start gap-2.5'>
                  <Checkbox
                    className='mt-0.5'
                    aria-label={t('Select release {{version}}', {
                      version: row.version,
                    })}
                    checked={tableRow.getIsSelected()}
                    disabled={props.isDeleting}
                    onCheckedChange={(checked) =>
                      tableRow.toggleSelected(!!checked)
                    }
                  />
                  <div className='min-w-0 space-y-1'>
                    <div className='flex flex-wrap items-center gap-1.5'>
                      <span className='font-medium break-all'>
                        {row.version}
                      </span>
                      <span className='text-muted-foreground font-mono text-xs tabular-nums'>
                        #{formatNumber(row.revision, props.locale)}
                      </span>
                    </div>
                    <TimestampCell
                      timestamp={row.published_at}
                      locale={props.locale}
                      justNowLabel={t('Just now')}
                      className='text-muted-foreground text-xs'
                    />
                  </div>
                </div>
                <StatusBadge
                  label={isActive ? t('Active') : t('Historical')}
                  variant={isActive ? 'success' : 'neutral'}
                  copyable={false}
                />
              </div>

              {row.notes ? (
                <p className='text-muted-foreground line-clamp-3 text-xs break-words whitespace-pre-wrap'>
                  {row.notes}
                </p>
              ) : (
                <p className='text-muted-foreground text-xs'>
                  {t('No release notes')}
                </p>
              )}

              <div className='flex items-center justify-end gap-2 pt-1'>
                <Button
                  type='button'
                  size='sm'
                  variant='outline'
                  onClick={() => props.onView(row)}
                >
                  <Eye data-icon='inline-start' />
                  {t('View')}
                </Button>
                <Button
                  type='button'
                  size='sm'
                  variant='destructive'
                  disabled={props.isDeleting}
                  onClick={() => props.onDelete([row])}
                >
                  <Trash2 data-icon='inline-start' />
                  {t('Delete')}
                </Button>
              </div>
            </div>
          )
        })}
      </div>
    </>
  )
}
