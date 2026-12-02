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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Clock,
  Eye,
  History,
  Megaphone,
  RefreshCw,
  Search,
  Send,
  X,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { TimestampCell } from '@/components/activity-time-cell'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { CopyButton } from '@/components/copy-button'
import { useDataTable } from '@/components/data-table'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { SettingsPageActionsPortal } from '@/features/system-settings/components/settings-page-context'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatTimestampToDate } from '@/lib/format'
import { cn } from '@/lib/utils'

import {
  deleteFrontendRelease,
  deleteFrontendReleases,
  FRONTEND_RELEASES_QUERY_KEY,
  listFrontendReleases,
  type FrontendReleaseList,
  type PublishFrontendReleaseInput,
} from './api'
import { ReleaseDetailDialog } from './detail-dialog'
import { PublishReleaseDialog } from './publish-dialog'
import { ReleaseHistoryList } from './release-history-list'
import type { FrontendRelease } from './store'

export function FrontendReleaseManagement() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const client = useQueryClient()

  const [searchQuery, setSearchQuery] = useState('')
  const [publishOpen, setPublishOpen] = useState(false)
  const [publishTemplate, setPublishTemplate] =
    useState<PublishFrontendReleaseInput | null>(null)
  const [detailTarget, setDetailTarget] = useState<FrontendRelease | null>(null)
  const [deleteTargets, setDeleteTargets] = useState<FrontendRelease[]>([])

  const releasesQuery = useQuery({
    queryKey: FRONTEND_RELEASES_QUERY_KEY,
    queryFn: listFrontendReleases,
  })

  const items = useMemo(
    () => releasesQuery.data?.items ?? [],
    [releasesQuery.data?.items]
  )
  const current = releasesQuery.data?.current
  const activeRevision = current?.revision ?? 0
  const lastRevision = releasesQuery.data?.last_revision ?? activeRevision
  const nextRevision = Math.max(lastRevision, activeRevision) + 1

  const filteredItems = useMemo(() => {
    const query = searchQuery.trim().toLowerCase()
    if (!query) return items
    return items.filter((item) => {
      const revisionText = `#${item.revision}`
      return (
        item.version.toLowerCase().includes(query) ||
        item.notes.toLowerCase().includes(query) ||
        revisionText.includes(query) ||
        String(item.revision).includes(query)
      )
    })
  }, [items, searchQuery])

  const { table } = useDataTable({
    data: filteredItems,
    columns: [],
    enableRowSelection: true,
    getRowId: (row) => String(row.revision),
  })

  const selectedRows = table
    .getSelectedRowModel()
    .rows.map((row) => row.original)

  const deleteMutation = useMutation({
    mutationFn: async (revisions: number[]) => {
      if (revisions.length === 1) {
        return deleteFrontendRelease(revisions[0])
      }
      return deleteFrontendReleases(revisions)
    },
    onSuccess: (result) => {
      client.setQueryData<FrontendReleaseList>(
        FRONTEND_RELEASES_QUERY_KEY,
        result.data
      )
      const deletedRevisions = new Set(
        deleteTargets.map((item) => item.revision)
      )
      if (detailTarget && deletedRevisions.has(detailTarget.revision)) {
        setDetailTarget(null)
      }
      setDeleteTargets([])
      table.resetRowSelection()
      toast.success(
        result.deleted_count > 1
          ? t('Deleted {{count}} release records', {
              count: result.deleted_count,
            })
          : t('Release record deleted')
      )
    },
  })

  const handleOpenPublish = (template?: PublishFrontendReleaseInput | null) => {
    setPublishTemplate(template ?? null)
    setPublishOpen(true)
  }

  const handlePublished = (release: FrontendRelease) => {
    client.setQueryData<FrontendReleaseList>(
      FRONTEND_RELEASES_QUERY_KEY,
      (previous) => {
        const prevItems = previous?.items ?? []
        const nextItems = [
          release,
          ...prevItems.filter((item) => item.revision !== release.revision),
        ]
        return {
          current: release,
          last_revision: Math.max(
            previous?.last_revision ?? 0,
            release.revision
          ),
          items: nextItems,
        }
      }
    )
    table.resetRowSelection()
    void client.invalidateQueries({ queryKey: FRONTEND_RELEASES_QUERY_KEY })
  }

  const deleteConfirmDescription = useMemo(() => {
    const count = deleteTargets.length
    if (count === 0) return ''

    const baseText =
      count === 1
        ? t('Delete release {{version}} (#{{revision}})?', {
            version: deleteTargets[0].version,
            revision: deleteTargets[0].revision,
          })
        : t('Delete {{count}} selected release records?', { count })

    const targetSet = new Set(deleteTargets.map((item) => item.revision))
    const includesActive = activeRevision > 0 && targetSet.has(activeRevision)
    if (!includesActive) {
      return `${baseText} ${t(
        'Only historical records will be removed. The currently active version notification is not affected.'
      )}`
    }

    const fallbackRelease =
      items.find((item) => !targetSet.has(item.revision)) ?? null
    if (fallbackRelease) {
      return `${baseText} ${t(
        'This includes the currently active release. The active version will fall back to {{version}} (#{{revision}}), and future publications will continue with a newer revision.',
        {
          version: fallbackRelease.version,
          revision: fallbackRelease.revision,
        }
      )}`
    }

    return `${baseText} ${t(
      'This includes the currently active release. No active release will remain, and future publications will continue with a newer revision.'
    )}`
  }, [activeRevision, deleteTargets, items, t])

  const renderHistoryContent = () => {
    if (items.length === 0) {
      return (
        <EmptyState
          icon={Megaphone}
          title={t('No version releases yet')}
          description={t(
            'Publish a version notification after deploying a new build to prompt online users to refresh.'
          )}
          action={
            <Button type='button' onClick={() => handleOpenPublish(null)}>
              <Send data-icon='inline-start' />
              {t('Publish version notification')}
            </Button>
          }
        />
      )
    }

    if (filteredItems.length === 0) {
      return (
        <EmptyState
          icon={Search}
          title={t('No matching releases found')}
          description={t('Try adjusting your search keywords.')}
          action={
            <Button
              type='button'
              variant='outline'
              onClick={() => setSearchQuery('')}
            >
              {t('Clear search')}
            </Button>
          }
        />
      )
    }

    return (
      <ReleaseHistoryList
        items={filteredItems}
        activeRevision={activeRevision}
        locale={locale}
        table={table}
        selectedRows={selectedRows}
        isDeleting={deleteMutation.isPending}
        onView={setDetailTarget}
        onDelete={setDeleteTargets}
      />
    )
  }

  return (
    <div className='flex min-w-0 flex-col gap-5'>
      <SettingsPageActionsPortal>
        <Button
          type='button'
          size='sm'
          variant='outline'
          disabled={releasesQuery.isFetching}
          onClick={() => void releasesQuery.refetch()}
        >
          <RefreshCw
            data-icon='inline-start'
            className={cn(releasesQuery.isFetching && 'animate-spin')}
          />
          {t('Refresh')}
        </Button>
        <Button type='button' size='sm' onClick={() => handleOpenPublish(null)}>
          <Send data-icon='inline-start' />
          {t('Publish version notification')}
        </Button>
      </SettingsPageActionsPortal>

      {releasesQuery.isPending ? (
        <LoadingState message={t('Loading version releases...')} />
      ) : null}

      {releasesQuery.isError ? (
        <ErrorState
          title={t('Failed to load version releases')}
          onRetry={() => void releasesQuery.refetch()}
        />
      ) : null}

      {releasesQuery.isSuccess ? (
        <>
          <div className='grid gap-4 md:grid-cols-3'>
            <Card>
              <CardHeader className='flex flex-row items-center justify-between space-y-0 pb-2'>
                <CardTitle className='text-muted-foreground text-sm font-medium'>
                  {t('Active version')}
                </CardTitle>
                <Megaphone
                  className='text-muted-foreground size-4'
                  aria-hidden='true'
                />
              </CardHeader>
              <CardContent className='space-y-2'>
                {activeRevision > 0 && current ? (
                  <>
                    <div className='flex items-center gap-2'>
                      <span className='min-w-0 truncate text-lg font-semibold'>
                        {current.version}
                      </span>
                      <CopyButton
                        value={current.version}
                        size='sm'
                        aria-label={t('Copy version')}
                        tooltip={t('Copy version')}
                      />
                    </div>
                    <div className='flex flex-wrap items-center gap-2'>
                      <StatusBadge
                        label={t('Active')}
                        variant='success'
                        copyable={false}
                      />
                      <span className='text-muted-foreground font-mono text-xs tabular-nums'>
                        #{formatNumber(current.revision, locale)}
                      </span>
                    </div>
                  </>
                ) : (
                  <>
                    <div className='text-muted-foreground text-lg font-semibold'>
                      {t('Not published')}
                    </div>
                    <p className='text-muted-foreground text-xs'>
                      {t('No version notification is currently active.')}
                    </p>
                  </>
                )}
              </CardContent>
            </Card>

            <Card>
              <CardHeader className='flex flex-row items-center justify-between space-y-0 pb-2'>
                <CardTitle className='text-muted-foreground text-sm font-medium'>
                  {t('Latest published at')}
                </CardTitle>
                <Clock
                  className='text-muted-foreground size-4'
                  aria-hidden='true'
                />
              </CardHeader>
              <CardContent className='space-y-2'>
                {activeRevision > 0 && current?.published_at ? (
                  <>
                    <div className='text-lg font-semibold tabular-nums'>
                      {formatTimestampToDate(current.published_at)}
                    </div>
                    <TimestampCell
                      timestamp={current.published_at}
                      locale={locale}
                      justNowLabel={t('Just now')}
                      className='text-muted-foreground text-xs'
                    />
                  </>
                ) : (
                  <>
                    <div className='text-muted-foreground text-lg font-semibold'>
                      —
                    </div>
                    <p className='text-muted-foreground text-xs'>
                      {t(
                        'Deploy the update first, then publish a notification asking online users to refresh.'
                      )}
                    </p>
                  </>
                )}
              </CardContent>
            </Card>

            <Card>
              <CardHeader className='flex flex-row items-center justify-between space-y-0 pb-2'>
                <CardTitle className='text-muted-foreground text-sm font-medium'>
                  {t('Release records')}
                </CardTitle>
                <History
                  className='text-muted-foreground size-4'
                  aria-hidden='true'
                />
              </CardHeader>
              <CardContent className='space-y-2'>
                <div className='text-lg font-semibold tabular-nums'>
                  {formatNumber(items.length, locale)}
                </div>
                <p className='text-muted-foreground text-xs tabular-nums'>
                  {lastRevision > 0
                    ? t('Latest sequence: #{{revision}}', {
                        revision: formatNumber(lastRevision, locale),
                      })
                    : t('No releases published yet')}
                </p>
              </CardContent>
            </Card>
          </div>

          {activeRevision > 0 && current ? (
            <Card>
              <CardHeader className='flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between'>
                <div className='min-w-0 space-y-1'>
                  <CardTitle className='text-base'>
                    {t('Current notification preview')}
                  </CardTitle>
                  <CardDescription>
                    {t(
                      'Signed-in users on older loaded pages receive this version prompt via the update channel.'
                    )}
                  </CardDescription>
                </div>
                <Button
                  type='button'
                  size='sm'
                  variant='outline'
                  onClick={() => setDetailTarget(current)}
                >
                  <Eye data-icon='inline-start' />
                  {t('View details')}
                </Button>
              </CardHeader>
              <CardContent>
                {current.notes ? (
                  <p className='bg-muted/30 line-clamp-3 rounded-lg border px-3.5 py-2.5 text-sm break-words whitespace-pre-wrap'>
                    {current.notes}
                  </p>
                ) : (
                  <p className='text-muted-foreground text-sm'>
                    {t('No release notes')}
                  </p>
                )}
              </CardContent>
            </Card>
          ) : null}

          <Card>
            <CardHeader className='flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between'>
              <div className='space-y-1'>
                <CardTitle className='text-base'>
                  {t('Version history')}
                </CardTitle>
                <CardDescription>
                  {t(
                    'Review previously published notifications, inspect full release notes, or remove outdated records.'
                  )}
                </CardDescription>
              </div>
              {items.length > 0 ? (
                <div className='relative w-full sm:w-64'>
                  <Search
                    className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2'
                    aria-hidden='true'
                  />
                  <Input
                    value={searchQuery}
                    onChange={(event) => {
                      setSearchQuery(event.target.value)
                      table.resetRowSelection()
                    }}
                    placeholder={t('Search version or notes...')}
                    aria-label={t('Search version or notes...')}
                    className='pr-8 pl-8'
                  />
                  {searchQuery ? (
                    <Button
                      type='button'
                      variant='ghost'
                      size='icon-sm'
                      aria-label={t('Clear search')}
                      onClick={() => {
                        setSearchQuery('')
                        table.resetRowSelection()
                      }}
                      className='absolute top-1/2 right-1 size-6 -translate-y-1/2'
                    >
                      <X className='size-3.5' />
                    </Button>
                  ) : null}
                </div>
              ) : null}
            </CardHeader>

            <CardContent className='space-y-4'>
              {renderHistoryContent()}
            </CardContent>
          </Card>
        </>
      ) : null}

      <PublishReleaseDialog
        open={publishOpen}
        onOpenChange={(open) => {
          setPublishOpen(open)
          if (!open) setPublishTemplate(null)
        }}
        nextRevision={nextRevision}
        initialValues={publishTemplate}
        onPublished={handlePublished}
      />

      <ReleaseDetailDialog
        release={detailTarget}
        isActive={
          detailTarget !== null && detailTarget.revision === activeRevision
        }
        onOpenChange={(open) => {
          if (!open) setDetailTarget(null)
        }}
        onUseAsTemplate={(release) => {
          setDetailTarget(null)
          handleOpenPublish({
            version: release.version,
            notes: release.notes,
          })
        }}
        onDelete={(release) => setDeleteTargets([release])}
        deleteDisabled={deleteMutation.isPending}
      />

      <ConfirmDialog
        open={deleteTargets.length > 0}
        onOpenChange={(open) => {
          if (!open && !deleteMutation.isPending) setDeleteTargets([])
        }}
        title={
          deleteTargets.length > 1
            ? t('Delete release records')
            : t('Delete release record')
        }
        desc={deleteConfirmDescription}
        confirmText={t('Delete')}
        destructive
        isLoading={deleteMutation.isPending}
        handleConfirm={() =>
          deleteMutation.mutate(deleteTargets.map((item) => item.revision))
        }
      />
    </div>
  )
}
