import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState } from '@/components/error-state'
import { Main } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Field, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { useIsSidebarModuleVisible } from '@/hooks/use-sidebar-config'
import { formatNumber, formatTimestamp } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { useAuthStore } from '@/stores/auth-store'

import {
  exemptionRequest,
  personalPath,
  type Grant,
  type GrantPage,
  type GrantStatus,
} from './api'
import { GrantRecords, RecordPages } from './records'
import { useExemptionLabels } from './use-exemption-labels'

export function FilterExemptionPage() {
  const { t } = useTranslation()
  const visible = useIsSidebarModuleVisible('/filter-exemption')
  return (
    <Main className='mx-auto w-full max-w-3xl space-y-5 overflow-y-auto p-4'>
      <h1 className='text-2xl font-semibold'>
        {t('Temporary filter exemption')}
      </h1>
      {visible ? (
        <ExemptionApplication />
      ) : (
        <ErrorState title={t('Unavailable')} />
      )}
    </Main>
  )
}

function ExemptionApplication() {
  const { t } = useTranslation()
  const labels = useExemptionLabels()
  const user = useAuthStore((state) => state.auth.user?.id)
  const client = useQueryClient()
  const [page, setPage] = useState(1)
  const [minutes, setMinutes] = useState('')
  const [reason, setReason] = useState('')
  const [confirm, setConfirm] = useState(false)
  const [now, setNow] = useState(() => Math.floor(Date.now() / 1000))
  const key = ['filter-exemption', user]
  const status = useQuery({
    queryKey: [...key, 'status'],
    queryFn: () =>
      exemptionRequest<GrantStatus>('get', `${personalPath}/status`),
    refetchInterval: 15000,
    retry: false,
  })
  const data = status.data
  const records = useQuery({
    queryKey: [...key, 'records', page],
    queryFn: () =>
      exemptionRequest<GrantPage<Grant>>(
        'get',
        `${personalPath}/records`,
        undefined,
        { p: page, page_size: 10 }
      ),
    enabled: !!data?.available || data?.state === 'banned',
    refetchInterval: 30000,
  })
  const action = useMutation({
    mutationFn: (end: boolean) =>
      end
        ? exemptionRequest(
            'post',
            `${personalPath}/records/${data?.active_id}/end`
          )
        : exemptionRequest('post', `${personalPath}/apply`, {
            duration_minutes: Number(minutes || data?.min_minutes),
            reason: reason.trim(),
          }),
    onError: (error) => handleServerError(error),
    onSuccess: () => {
      setReason('')
      setConfirm(false)
      setPage(1)
    },
    onSettled: () => client.invalidateQueries({ queryKey: key }),
  })
  const expiry = data?.expires_at
  useEffect(() => {
    if (!expiry) return
    const timer = setInterval(() => setNow(Math.floor(Date.now() / 1000)), 1000)
    return () => clearInterval(timer)
  }, [expiry])
  if (status.isError) {
    return <ErrorState onRetry={() => void status.refetch()} />
  }
  if (!data) return <LoadingState />
  const maximum = Math.min(data.max_minutes, data.remaining_minutes)
  const duration = Number(minutes || data.min_minutes)
  const length = [...reason.trim()].length
  return (
    <>
      <Card>
        <CardHeader>
          <CardTitle>{labels[data.state]}</CardTitle>
        </CardHeader>
        <CardContent className='space-y-3'>
          {data.available && (
            <>
              <p>
                {t('Applications remaining')}:{' '}
                {formatNumber(data.remaining_count)} /{' '}
                {formatNumber(data.max_count)}
              </p>
              <p>
                {t('Minutes remaining')}: {formatNumber(data.remaining_minutes)}{' '}
                / {formatNumber(data.total_minutes)}
              </p>
              {data.reset_at > 0 && (
                <p>
                  {t('Next quota renewal')}: {formatTimestamp(data.reset_at)}
                </p>
              )}
            </>
          )}
          {data.state === 'cooldown' && (
            <p>
              {t('Until')}: {formatTimestamp(data.next_at)}
            </p>
          )}
          {data.active_id > 0 && (
            <>
              <p>
                {t('Until')}: {formatTimestamp(data.expires_at)} ·{' '}
                {formatNumber(Math.max(0, data.expires_at - now))}{' '}
                {t('seconds')}
              </p>
              <Button variant='outline' onClick={() => setConfirm(true)}>
                {t('End exemption')}
              </Button>
            </>
          )}
          {data.state === 'ready' && (
            <form
              className='space-y-3'
              onSubmit={(event) => {
                event.preventDefault()
                if (!action.isPending) action.mutate(false)
              }}
            >
              <Field>
                <FieldLabel htmlFor='grant-duration'>
                  {t('Duration (minutes)')} · {formatNumber(data.min_minutes)}–
                  {formatNumber(maximum)}
                </FieldLabel>
                <Input
                  id='grant-duration'
                  required
                  type='number'
                  min={data.min_minutes}
                  max={maximum}
                  value={minutes || data.min_minutes}
                  onChange={(event) => setMinutes(event.target.value)}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor='grant-reason'>
                  {t('Application reason (10–500 characters)')}
                </FieldLabel>
                <Textarea
                  id='grant-reason'
                  required
                  value={reason}
                  onChange={(event) => setReason(event.target.value)}
                />
              </Field>
              <p className='text-muted-foreground text-sm'>
                {t('Ending an exemption does not restore quota.')}
              </p>
              <Button
                type='submit'
                disabled={
                  action.isPending ||
                  length < 10 ||
                  length > 500 ||
                  !Number.isInteger(duration) ||
                  duration < data.min_minutes ||
                  duration > maximum
                }
              >
                {t('Apply')}
              </Button>
            </form>
          )}
        </CardContent>
      </Card>
      {(data.available || data.state === 'banned') && (
        <Card>
          <CardHeader>
            <CardTitle>{t('Application history')}</CardTitle>
          </CardHeader>
          <CardContent>
            {records.isError && (
              <ErrorState onRetry={() => void records.refetch()} />
            )}
            {records.isSuccess && (
              <>
                <GrantRecords rows={records.data.items} />
                <RecordPages
                  page={page}
                  total={records.data.total}
                  change={setPage}
                />
              </>
            )}
            {records.isPending && <LoadingState />}
          </CardContent>
        </Card>
      )}
      <ConfirmDialog
        open={confirm}
        onOpenChange={setConfirm}
        title={t('End exemption')}
        desc={t('Ending an exemption does not restore quota.')}
        handleConfirm={() => action.mutate(true)}
        isLoading={action.isPending}
      />
    </>
  )
}
