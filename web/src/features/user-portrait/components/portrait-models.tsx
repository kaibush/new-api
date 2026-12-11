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
import { Link } from '@tanstack/react-router'
import {
  getCoreRowModel,
  getFilteredRowModel,
  getPaginationRowModel,
  getSortedRowModel,
  useReactTable,
  type ColumnDef,
} from '@tanstack/react-table'
import { ArrowUpRight, Download } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import {
  DataTableColumnHeader,
  DataTablePagination,
  DataTableToolbar,
  DataTableView,
} from '@/components/data-table'
import { ProviderBadge } from '@/components/provider-badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatNumber } from '@/lib/format'
import { resolveModelProvider } from '@/lib/model-provider'

import { createPortraitModelCsv } from '../lib/csv'
import { portraitLogSearch } from '../lib/drilldown'
import type { PortraitAnalytics, PortraitModel } from '../types'

type PortraitModelsProps = {
  data: PortraitAnalytics
  userId: number
  selectedModel?: string
  getModelColor: (model: string) => string
  onToggleModel: (model: string) => void
}

export function PortraitModels({
  data: { models, meta },
  userId,
  selectedModel,
  getModelColor,
  onToggleModel,
}: PortraitModelsProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const data = useMemo(
    () =>
      selectedModel
        ? models.filter((model) => model.model_name === selectedModel)
        : models,
    [models, selectedModel]
  )

  const columns = useMemo<ColumnDef<PortraitModel>[]>(() => {
    const share = new Intl.NumberFormat(locale, {
      style: 'percent',
      maximumFractionDigits: 1,
    })
    const formatQuota = (quota: number) =>
      formatQuotaWithCurrency(quota, { locale })
    const numberColumns = [
      { key: 'count', label: t('Requests') },
      { key: 'prompt_tokens', label: t('Input tokens') },
      { key: 'completion_tokens', label: t('Output tokens') },
      { key: 'unsplit_tokens', label: t('Unsplit tokens') },
      { key: 'token_used', label: t('Total tokens') },
    ] as const
    return [
      {
        accessorKey: 'model_name',
        enableHiding: false,
        header: ({ column }) => (
          <DataTableColumnHeader column={column} title={t('Model')} />
        ),
        cell: ({ row }) => {
          const name = row.original.model_name
          return (
            <Button
              variant='ghost'
              size='sm'
              aria-pressed={selectedModel === name}
              onClick={() => onToggleModel(name)}
              className='h-auto min-h-7 max-w-60 justify-start gap-1.5 px-1 text-start'
              title={name}
            >
              <span
                aria-hidden='true'
                className='size-2 shrink-0 rounded-full'
                style={{ backgroundColor: getModelColor(name) }}
              />
              <ProviderBadge
                label={name}
                iconKey={resolveModelProvider(name)?.icon}
                colorText={false}
                showDot={false}
                copyable={false}
              />
            </Button>
          )
        },
      },
      ...numberColumns.map(
        ({ key, label }): ColumnDef<PortraitModel> => ({
          accessorKey: key,
          meta: { label },
          header: ({ column }) => (
            <DataTableColumnHeader column={column} title={label} />
          ),
          cell: ({ row }) => (
            <span className='tabular-nums'>
              {formatNumber(row.original[key], locale)}
            </span>
          ),
        })
      ),
      {
        id: 'input_ratio',
        accessorFn: (model) => {
          const split = model.prompt_tokens + model.completion_tokens
          return split > 0 ? model.prompt_tokens / split : null
        },
        meta: { label: t('Input / output ratio') },
        header: ({ column }) => (
          <DataTableColumnHeader
            column={column}
            title={t('Input / output ratio')}
          />
        ),
        cell: ({ getValue }) => {
          const ratio = getValue<number | null>()
          return ratio === null ? (
            '—'
          ) : (
            <span className='tabular-nums'>{`${share.format(ratio)} / ${share.format(1 - ratio)}`}</span>
          )
        },
      },
      {
        accessorKey: 'quota',
        meta: { label: t('Net quota used') },
        header: ({ column }) => (
          <DataTableColumnHeader column={column} title={t('Net quota used')} />
        ),
        cell: ({ row }) => (
          <span
            title={t('{{quota}} refunded', {
              quota: formatQuota(row.original.refund_quota),
            })}
            className='font-semibold tabular-nums'
          >
            {formatQuota(row.original.quota)}
          </span>
        ),
      },
      {
        accessorKey: 'quota_share',
        meta: { label: t('Gross quota share') },
        header: ({ column }) => (
          <DataTableColumnHeader
            column={column}
            title={t('Gross quota share')}
          />
        ),
        cell: ({ row }) => {
          const value = row.original.quota_share
          return (
            <div className='flex items-center gap-2 tabular-nums'>
              <span
                className='bg-muted hidden h-1.5 w-12 overflow-hidden rounded-full xl:inline-flex'
                aria-hidden='true'
              >
                <span
                  className='bg-chart-1 rounded-full'
                  style={{ width: `${value * 100}%` }}
                />
              </span>
              {share.format(value)}
            </div>
          )
        },
      },
      {
        id: 'logs',
        header: t('Logs'),
        enableHiding: false,
        cell: ({ row }) => (
          <Button
            size='sm'
            variant='ghost'
            nativeButton={false}
            render={
              <Link
                to='/usage-logs/$section'
                params={{ section: 'common' }}
                search={portraitLogSearch(
                  userId,
                  meta,
                  row.original.model_name
                )}
              />
            }
          >
            {t('View Logs')}
            <ArrowUpRight aria-hidden='true' />
          </Button>
        ),
      },
    ]
  }, [locale, meta, getModelColor, onToggleModel, selectedModel, userId, t])

  const table = useReactTable({
    columns,
    data,
    getRowId: (model) => model.model_name,
    getCoreRowModel: getCoreRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getPaginationRowModel: getPaginationRowModel(),
    initialState: { sorting: [{ id: 'quota', desc: true }] },
  })

  function downloadCsv() {
    const csv = createPortraitModelCsv(
      table.getSortedRowModel().rows.map((row) => row.original)
    )
    const url = URL.createObjectURL(
      new Blob([csv], { type: 'text/csv;charset=utf-8' })
    )
    const link = document.createElement('a')
    link.href = url
    link.download = `user-${userId}-${meta.start_timestamp}-${meta.end_timestamp}.csv`
    document.body.append(link)
    link.click()
    link.remove()
    setTimeout(() => URL.revokeObjectURL(url), 0)
  }

  return (
    <Card className='min-w-0 gap-2 py-4'>
      <CardHeader className='px-3 sm:px-4'>
        <CardTitle>
          <h2>{t('Model usage details')}</h2>
        </CardTitle>
      </CardHeader>
      <CardContent className='min-w-0 space-y-2 px-3 sm:px-4'>
        <DataTableToolbar
          table={table}
          searchKey='model_name'
          searchPlaceholder={t('Search models')}
          preActions={
            <Button
              variant='outline'
              size='sm'
              disabled={table.getFilteredRowModel().rows.length === 0}
              onClick={downloadCsv}
            >
              <Download aria-hidden='true' />
              {t('Export CSV')}
            </Button>
          }
        />
        <DataTableView
          table={table}
          emptyContent={t('No models found')}
          tableClassName='min-w-[880px]'
        />
        {table.getPageCount() > 1 && (
          <DataTablePagination table={table} compact />
        )}
      </CardContent>
    </Card>
  )
}
