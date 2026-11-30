import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  CalendarClock,
  ChevronRight,
  Gauge,
  History,
  ShieldCheck,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardFooter,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Field, FieldLabel } from '@/components/ui/field'
import { IconBadge } from '@/components/ui/icon-badge'
import { Input } from '@/components/ui/input'
import { Progress } from '@/components/ui/progress'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { ExemptionLedger } from '@/features/usage-logs/input-audit/self-exemption'
import { useIsSidebarModuleVisible } from '@/hooks/use-sidebar-config'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatTimestamp } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { ROLE } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import {
  exemptionRequest,
  personalPath,
  type Grant,
  type GrantPage,
  type GrantStatus,
} from './api'
import { GrantDetails, GrantRecords, RecordPages } from './records'
import { useExemptionLabels } from './use-exemption-labels'

export function FilterExemptionPage() {
  const { t } = useTranslation()
  const visible = useIsSidebarModuleVisible('/filter-exemption')
  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        {t('Temporary filter exemption')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Content>
        {visible ? <ExemptionViews /> : <ErrorState title={t('Unavailable')} />}
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

function ExemptionViews() {
  const { t } = useTranslation()
  const canManage = useAuthStore(
    (state) => state.auth.user?.role === ROLE.SUPER_ADMIN
  )
  if (!canManage) return <ExemptionApplication />

  return (
    <Tabs defaultValue='personal' className='mx-auto w-full max-w-6xl gap-4'>
      <TabsList wrap aria-label={t('Temporary filter exemption')}>
        <TabsTrigger value='personal'>{t('My exemptions')}</TabsTrigger>
        <TabsTrigger value='applications'>{t('All applications')}</TabsTrigger>
        <TabsTrigger value='bans'>{t('Applications suspended')}</TabsTrigger>
      </TabsList>
      <TabsContent value='personal'>
        <ExemptionApplication />
      </TabsContent>
      <TabsContent value='applications'>
        <ExemptionLedger />
      </TabsContent>
      <TabsContent value='bans'>
        <ExemptionLedger bans />
      </TabsContent>
    </Tabs>
  )
}

function ExemptionCountdown({ expiry }: { expiry: number }) {
  const { t } = useTranslation()
  const [now, setNow] = useState(() => Math.floor(Date.now() / 1000))
  useEffect(() => {
    const timer = setInterval(() => setNow(Math.floor(Date.now() / 1000)), 1000)
    return () => clearInterval(timer)
  }, [])
  const remaining = Math.max(0, expiry - now)
  const clock = [
    Math.floor(remaining / 3600),
    Math.floor((remaining % 3600) / 60),
    remaining % 60,
  ]
    .map((part) => String(part).padStart(2, '0'))
    .join(':')
  return (
    <p className='flex flex-wrap items-baseline gap-2'>
      <span className='text-2xl font-semibold tabular-nums'>{clock}</span>
      <span className='text-muted-foreground text-sm'>
        {t('Time remaining')}
      </span>
    </p>
  )
}

type Application = { duration_minutes: number; reason: string }

function ExemptionRequestDialog({
  data,
  pending,
  close,
  submit,
}: {
  data: GrantStatus
  pending: boolean
  close: () => void
  submit: (application: Application) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [minutes, setMinutes] = useState(String(data.min_minutes))
  const [reason, setReason] = useState('')
  const maximum = Math.min(data.max_minutes, data.remaining_minutes)
  const presets = [...new Set([data.min_minutes, 15, 30, 60, maximum])].filter(
    (value) => value >= data.min_minutes && value <= maximum
  )
  const length = [...reason.trim()].length
  const duration = Number(minutes)
  const valid =
    length >= 10 &&
    length <= 500 &&
    Number.isInteger(duration) &&
    duration >= data.min_minutes &&
    duration <= maximum
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !pending) close()
      }}
      title={t('Request an exemption')}
      description={t(
        'Choose a duration and explain why you need a temporary exemption.'
      )}
      fitVisualViewport
      initialFocus={false}
      showCloseButton={!pending}
      contentClassName='sm:max-w-lg'
      footer={
        <>
          <Button variant='outline' disabled={pending} onClick={close}>
            {t('Cancel')}
          </Button>
          <Button
            type='submit'
            form='grant-application'
            disabled={!valid || pending}
          >
            {t('Submit')}
          </Button>
        </>
      }
    >
      <form
        id='grant-application'
        onSubmit={(event) => {
          event.preventDefault()
          if (valid && !pending) {
            submit({ duration_minutes: duration, reason: reason.trim() })
          }
        }}
      >
        <fieldset disabled={pending} className='grid min-w-0 gap-5'>
          <Field>
            <FieldLabel htmlFor='grant-duration'>
              {t('Duration (minutes)')}{' '}
              <span className='text-muted-foreground'>
                ({formatNumber(data.min_minutes, locale)}–
                {formatNumber(maximum, locale)})
              </span>
            </FieldLabel>
            <Input
              id='grant-duration'
              required
              type='number'
              min={data.min_minutes}
              max={maximum}
              value={minutes}
              onChange={(event) => setMinutes(event.target.value)}
            />
            {presets.length > 1 && (
              <ToggleGroup
                className='max-w-full flex-wrap'
                aria-label={t('Duration (minutes)')}
                variant='outline'
                size='sm'
                spacing={1}
                value={[minutes]}
                onValueChange={(values) => {
                  if (values.length) setMinutes(values[0])
                }}
              >
                {presets.map((preset) => (
                  <ToggleGroupItem
                    key={preset}
                    type='button'
                    value={String(preset)}
                  >
                    {formatNumber(preset, locale)} {t('minutes')}
                  </ToggleGroupItem>
                ))}
              </ToggleGroup>
            )}
          </Field>
          <Field>
            <FieldLabel htmlFor='grant-reason'>
              {t('Application reason (10–500 characters)')}
            </FieldLabel>
            <Textarea
              id='grant-reason'
              required
              rows={4}
              aria-describedby='grant-length'
              aria-invalid={length > 500}
              value={reason}
              onChange={(event) => setReason(event.target.value)}
            />
            <span
              id='grant-length'
              className='text-muted-foreground text-right text-xs tabular-nums'
            >
              {formatNumber(length, locale)} / 500
            </span>
          </Field>
          <p className='text-muted-foreground text-sm'>
            {t('Ending an exemption does not restore quota.')}
          </p>
        </fieldset>
      </form>
    </Dialog>
  )
}

function ExemptionApplication() {
  const { t, i18n } = useTranslation()
  const labels = useExemptionLabels()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const user = useAuthStore((state) => state.auth.user?.id)
  const client = useQueryClient()
  const [page, setPage] = useState(1)
  const [applying, setApplying] = useState(false)
  const [ending, setEnding] = useState<number>()
  const [viewing, setViewing] = useState<number>()
  const key = ['filter-exemption', user]
  const status = useQuery({
    queryKey: [...key, 'status'],
    queryFn: () =>
      exemptionRequest<GrantStatus>('get', `${personalPath}/status`),
    refetchInterval: 15000,
    retry: false,
  })
  const data = status.data
  const showHistory = !!data?.available || data?.state === 'banned'
  const records = useQuery({
    queryKey: [...key, 'records', page],
    queryFn: () =>
      exemptionRequest<GrantPage<Grant>>(
        'get',
        `${personalPath}/records`,
        undefined,
        { p: page, page_size: 10 }
      ),
    enabled: showHistory,
    refetchInterval: 30000,
  })
  const action = useMutation({
    mutationFn: (value: Application | number) =>
      typeof value === 'number'
        ? exemptionRequest('post', `${personalPath}/records/${value}/end`)
        : exemptionRequest('post', `${personalPath}/apply`, value),
    onError: (error) => handleServerError(error),
    onSuccess: () => {
      setApplying(false)
      setEnding(undefined)
      setPage(1)
    },
    onSettled: () => client.invalidateQueries({ queryKey: key }),
  })
  if (status.isError) {
    return <ErrorState onRetry={() => void status.refetch()} />
  }
  if (!data) return <LoadingState />
  const descriptions: Record<string, string> = {
    ready: t(
      'Choose a duration and explain why you need a temporary exemption.'
    ),
    active: `${t('Expires at')}: ${formatTimestamp(data.expires_at)}`,
    cooldown: `${t('Next application')}: ${formatTimestamp(data.next_at)}`,
    exhausted: t('You can apply again when your quota renews.'),
    managed: t(
      'Your account already has an exemption. No application is needed.'
    ),
    banned: t('Contact an administrator if you need to apply again.'),
    unavailable: t('Applications are not available for this account.'),
  }
  return (
    <div className='mx-auto grid w-full max-w-6xl gap-4 pb-4 lg:grid-cols-2'>
      <Card
        className={cn(
          'from-primary/5 to-card justify-between bg-linear-to-br',
          !data.available && 'lg:col-span-2'
        )}
      >
        <CardHeader>
          <CardTitle className='flex items-center gap-2'>
            <IconBadge tone='primary'>
              <ShieldCheck />
            </IconBadge>
            {t('Exemption status')}
          </CardTitle>
        </CardHeader>
        <CardContent className='grid justify-items-start gap-3'>
          <p className='text-2xl font-semibold tracking-tight'>
            {labels[data.state]}
          </p>
          {data.active_id > 0 && (
            <ExemptionCountdown expiry={data.expires_at} />
          )}
          <p className='text-muted-foreground text-sm'>
            {descriptions[data.state]}
          </p>
        </CardContent>
        {data.state === 'ready' && (
          <CardFooter>
            <Button
              size='lg'
              disabled={action.isPending}
              onClick={() => setApplying(true)}
            >
              {t('Request an exemption')}
              <ChevronRight />
            </Button>
          </CardFooter>
        )}
        {data.active_id > 0 && (
          <CardFooter>
            <Button
              variant='outline'
              disabled={action.isPending}
              onClick={() => setEnding(data.active_id)}
            >
              {t('End exemption')}
            </Button>
          </CardFooter>
        )}
      </Card>
      {data.available && (
        <Card>
          <CardHeader>
            <CardTitle className='flex items-center gap-2'>
              <IconBadge tone='info'>
                <Gauge />
              </IconBadge>
              {t('Period allowance')}
            </CardTitle>
          </CardHeader>
          <CardContent className='grid gap-4'>
            {[
              {
                title: t('Applications remaining'),
                remaining: data.remaining_count,
                limit: data.max_count,
              },
              {
                title: t('Minutes remaining'),
                remaining: data.remaining_minutes,
                limit: data.total_minutes,
              },
            ].map(({ title, remaining, limit }) => (
              <div key={title} className='grid gap-2'>
                <div className='flex items-baseline justify-between gap-2 text-sm'>
                  <span>{title}</span>
                  <span className='tabular-nums'>
                    <strong className='text-lg'>
                      {formatNumber(remaining, locale)}
                    </strong>
                    <span className='text-muted-foreground'>
                      {' '}
                      / {formatNumber(limit, locale)}
                    </span>
                  </span>
                </div>
                <Progress aria-label={title} value={remaining} max={limit} />
              </div>
            ))}
          </CardContent>
          {data.reset_at > 0 && (
            <CardFooter className='text-muted-foreground flex flex-wrap items-center gap-2 text-xs'>
              <CalendarClock className='size-4' />
              {t('Next quota renewal')}: {formatTimestamp(data.reset_at)}
            </CardFooter>
          )}
        </Card>
      )}
      {showHistory && (
        <Card className='min-w-0 lg:col-span-2'>
          <CardHeader>
            <CardTitle className='flex items-center gap-2'>
              <IconBadge>
                <History />
              </IconBadge>
              {t('Application history')}
            </CardTitle>
          </CardHeader>
          <CardContent>
            {records.isError && (
              <ErrorState onRetry={() => void records.refetch()} />
            )}
            {records.isPending && <LoadingState />}
            {records.isSuccess && (
              <>
                <GrantRecords
                  rows={records.data.items}
                  onView={(row) => setViewing(row.id)}
                />
                <RecordPages
                  page={page}
                  total={records.data.total}
                  change={setPage}
                />
              </>
            )}
          </CardContent>
          <GrantDetails
            grant={records.data?.items.find((row) => row.id === viewing)}
            close={() => setViewing(undefined)}
          />
        </Card>
      )}
      {applying && data.state === 'ready' && (
        <ExemptionRequestDialog
          data={data}
          pending={action.isPending}
          close={() => setApplying(false)}
          submit={(application) => action.mutate(application)}
        />
      )}
      <ConfirmDialog
        open={ending !== undefined && ending === data.active_id}
        onOpenChange={(open) => {
          if (!open && !action.isPending) setEnding(undefined)
        }}
        title={t('End exemption')}
        desc={t('Ending an exemption does not restore quota.')}
        handleConfirm={() => {
          if (ending) action.mutate(ending)
        }}
        isLoading={action.isPending}
      />
    </div>
  )
}
