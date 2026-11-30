import { ChevronLeft, ChevronRight, Eye, History } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import {
  StaticDataTable,
  type StaticDataTableColumn,
} from '@/components/data-table/static/static-data-table'
import { Dialog } from '@/components/dialog'
import { EmptyState } from '@/components/empty-state'
import { StatusBadge, type StatusVariant } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import {
  DetailRow,
  DetailSection,
} from '@/features/usage-logs/components/dialogs/log-detail-layout'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatTimestamp } from '@/lib/format'

import type { Grant } from './api'
import { useExemptionLabels } from './use-exemption-labels'

const tones: Record<string, StatusVariant> = {
  active: 'success',
  ready: 'success',
  managed: 'info',
  cooldown: 'warning',
  exhausted: 'warning',
  revoked: 'danger',
  banned: 'danger',
}

export function ExemptionBadge({ state }: { state: string }) {
  const labels = useExemptionLabels()
  return (
    <StatusBadge
      label={labels[state]}
      variant={tones[state] ?? 'neutral'}
      showDot
      copyable={false}
    />
  )
}

export function ExemptionDetailsButton({ onClick }: { onClick: () => void }) {
  const { t } = useTranslation()
  return (
    <Button
      size='sm'
      variant='outline'
      className='max-sm:size-10 max-sm:p-0'
      onClick={onClick}
    >
      <Eye />
      <span className='max-sm:sr-only'>{t('View details')}</span>
    </Button>
  )
}

export function RecordPages({
  page,
  total,
  change,
}: {
  page: number
  total: number
  change: (page: number) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const pages = Math.max(1, Math.ceil(total / 10))
  if (pages === 1 && page === 1) return null
  return (
    <div className='text-muted-foreground flex items-center justify-end gap-3 pt-3 text-sm tabular-nums'>
      <Button
        size='icon'
        variant='outline'
        aria-label={t('Previous page')}
        disabled={page <= 1}
        onClick={() => change(page - 1)}
      >
        <ChevronLeft />
      </Button>
      <span>
        {formatNumber(page, locale)} / {formatNumber(pages, locale)}
      </span>
      <Button
        size='icon'
        variant='outline'
        aria-label={t('Next page')}
        disabled={page >= pages}
        onClick={() => change(page + 1)}
      >
        <ChevronRight />
      </Button>
    </div>
  )
}

export function GrantRecords<T extends Grant>({
  rows,
  user,
  onView,
}: {
  rows: T[]
  user?: (row: T) => ReactNode
  onView: (row: T) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const columns: StaticDataTableColumn<T>[] = [
    ...(user ? [{ id: 'user', header: t('User'), cell: user }] : []),
    {
      id: 'start',
      header: t('Start time'),
      cellClassName: 'max-sm:whitespace-normal',
      truncate: false,
      cell: (row) => formatTimestamp(row.starts_at),
    },
    {
      id: 'duration',
      header: t('Duration (minutes)'),
      className: 'max-sm:hidden',
      cellClassName: 'max-sm:hidden',
      cell: (row) => formatNumber(row.minutes, locale),
    },
    {
      id: 'status',
      header: t('Status'),
      cell: (row) => <ExemptionBadge state={row.state} />,
    },
    {
      id: 'actions',
      header: t('Actions'),
      className: 'text-right',
      cellClassName: 'text-right',
      cell: (row) => <ExemptionDetailsButton onClick={() => onView(row)} />,
    },
  ]
  return (
    <StaticDataTable
      tableProps={{ 'aria-label': t('Application history') }}
      columns={columns}
      data={rows}
      getRowKey={(row) => row.id}
      emptyContent={
        <EmptyState
          className='min-h-32'
          icon={History}
          title={t('No records')}
        />
      }
    />
  )
}

export function GrantDetails({
  grant,
  close,
  children,
  footer,
}: {
  grant?: Grant
  close: () => void
  children?: ReactNode
  footer?: ReactNode
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <Dialog
      open={!!grant}
      onOpenChange={(open) => {
        if (!open) close()
      }}
      title={t('Application details')}
      description={grant ? `#${grant.id}` : undefined}
      fitVisualViewport
      contentClassName='sm:max-w-lg'
      bodyClassName='grid gap-4'
      footer={footer}
    >
      {grant && (
        <>
          <DetailSection label={t('Overview')}>
            <DetailRow
              label={t('Status')}
              value={<ExemptionBadge state={grant.state} />}
            />
            <DetailRow
              label={t('Duration (minutes)')}
              value={formatNumber(grant.minutes, locale)}
            />
            <DetailRow
              label={t('Start time')}
              value={formatTimestamp(grant.starts_at)}
            />
            <DetailRow
              label={t('Expires at')}
              value={formatTimestamp(grant.expires_at)}
            />
            {grant.ended_at > 0 && (
              <DetailRow
                label={t('End time')}
                value={formatTimestamp(grant.ended_at)}
              />
            )}
          </DetailSection>
          <DetailSection label={t('Reason')}>
            <p className='text-sm wrap-anywhere whitespace-pre-wrap'>
              {grant.reason}
            </p>
          </DetailSection>
          {children}
        </>
      )}
    </Dialog>
  )
}
