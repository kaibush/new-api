import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'
import { formatNumber, formatTimestamp } from '@/lib/format'

import type { Grant } from './api'
import { useExemptionLabels } from './use-exemption-labels'

export function RecordPages({
  page,
  total,
  change,
}: {
  page: number
  total: number
  change: (page: number) => void
}) {
  const { t } = useTranslation()
  return (
    <div className='flex items-center justify-end gap-2'>
      <Button
        size='sm'
        variant='outline'
        disabled={page <= 1}
        onClick={() => change(page - 1)}
      >
        {t('Previous page')}
      </Button>
      <span>{formatNumber(page)}</span>
      <Button
        size='sm'
        variant='outline'
        disabled={page * 10 >= total}
        onClick={() => change(page + 1)}
      >
        {t('Next page')}
      </Button>
    </div>
  )
}

export function GrantRecords<T extends Grant>({
  rows,
  details,
}: {
  rows: T[]
  details?: (row: T) => ReactNode
}) {
  const { t } = useTranslation()
  const labels = useExemptionLabels()
  if (!rows.length) return <EmptyState title={t('No records')} />
  return (
    <ul className='divide-y'>
      {rows.map((row) => (
        <li key={row.id} className='space-y-1 py-3 text-sm'>
          <div className='flex flex-wrap justify-between gap-2'>
            <strong>{labels[row.state]}</strong>
            <span>
              {formatNumber(row.minutes)} {t('minutes')}
            </span>
          </div>
          <p>
            {formatTimestamp(row.starts_at)} –{' '}
            {formatTimestamp(row.ended_at || row.expires_at)}
          </p>
          <p className='break-words whitespace-pre-wrap'>{row.reason}</p>
          {details?.(row)}
        </li>
      ))}
    </ul>
  )
}
