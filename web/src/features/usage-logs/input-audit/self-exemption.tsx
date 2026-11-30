import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ListFilter, ShieldBan } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { StaticDataTable } from '@/components/data-table/static/static-data-table'
import { Dialog } from '@/components/dialog'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { MultiSelect } from '@/components/multi-select'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { Field, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { UserIdentity } from '@/components/user-identity'
import { UserSelector } from '@/components/user-selector'
import {
  adminPath,
  exemptionRequest,
  type AdminGrant,
  type Ban,
  type GrantPage,
  type Policy,
  type Template,
} from '@/features/filter-exemption/api'
import {
  ExemptionDetailsButton,
  GrantDetails,
  GrantRecords,
  RecordPages,
} from '@/features/filter-exemption/records'
import { useExemptionLabels } from '@/features/filter-exemption/use-exemption-labels'
import {
  DetailRow,
  DetailSection,
} from '@/features/usage-logs/components/dialogs/log-detail-layout'
import { formatTimestamp } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { useAuthStore } from '@/stores/auth-store'

type InstanceOption = { label: string; value: string }

export function ExemptionTemplates({ options }: { options: InstanceOption[] }) {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user?.id)
  const client = useQueryClient()
  const key = ['exemption-policy', user]
  const [draft, setDraft] = useState<Policy>()
  const policy = useQuery({
    queryKey: key,
    queryFn: () => exemptionRequest<Policy>('get', `${adminPath}/policy`),
  })
  const data = draft ?? policy.data
  const save = useMutation({
    mutationFn: (value: Policy) =>
      exemptionRequest<Policy>('put', `${adminPath}/policy`, value),
    onError: (error) => handleServerError(error),
    onSuccess: (updated) => {
      client.setQueryData(key, updated)
      setDraft(undefined)
      void client.invalidateQueries({ queryKey: ['exemption-admin-records'] })
    },
  })
  if (policy.isError) {
    return <ErrorState onRetry={() => void policy.refetch()} />
  }
  if (!data) return <LoadingState />
  const change = (id: string, patch: Partial<Template>) =>
    setDraft({
      ...data,
      templates: data.templates.map((row) =>
        row.id === id ? { ...row, ...patch } : row
      ),
    })
  const limits = {
    max_count: t('Applications per period'),
    total_minutes: t('Minutes per period'),
    min_minutes: t('Minimum minutes per application'),
    max_minutes: t('Maximum minutes per application'),
    cooldown: t('Cooldown (minutes)'),
  }
  return (
    <form
      className='space-y-4'
      onSubmit={(event) => {
        event.preventDefault()
        save.mutate(data)
      }}
    >
      <Field orientation='horizontal'>
        <Switch
          id='self-exemption-enabled'
          checked={data.enabled}
          onCheckedChange={(enabled) => setDraft({ ...data, enabled })}
        />
        <FieldLabel htmlFor='self-exemption-enabled'>
          {t('Temporary filter exemption')}
        </FieldLabel>
      </Field>
      <p className='text-muted-foreground text-sm'>
        {t('Enable the application menu in the sidebar settings.')}{' '}
        {t('Enable input auditing before adding allowlist entries')}
      </p>
      <p className='text-muted-foreground text-sm'>
        {t(
          'Changing a template scope or its filters revokes its active exemptions.'
        )}
      </p>
      {data.templates.map((template) => (
        <fieldset
          key={template.id}
          className='grid min-w-0 gap-3 rounded-md border p-3 sm:grid-cols-2'
        >
          <legend>{template.name || t('Templates')}</legend>
          <Field>
            <FieldLabel htmlFor={`name-${template.id}`}>{t('Name')}</FieldLabel>
            <Input
              id={`name-${template.id}`}
              required
              maxLength={128}
              value={template.name}
              onChange={(event) =>
                change(template.id, { name: event.target.value })
              }
            />
          </Field>
          <Field>
            <FieldLabel htmlFor={`period-${template.id}`}>
              {t('Period')}
            </FieldLabel>
            <NativeSelect
              id={`period-${template.id}`}
              value={template.period}
              onChange={(event) =>
                change(template.id, { period: event.target.value })
              }
            >
              <NativeSelectOption value='week'>
                {t('Weekly')}
              </NativeSelectOption>
              <NativeSelectOption value='month'>
                {t('Monthly')}
              </NativeSelectOption>
              <NativeSelectOption value='rolling_7d'>
                {t('Rolling 7 days')}
              </NativeSelectOption>
            </NativeSelect>
          </Field>
          <Field>
            <FieldLabel htmlFor={`group-${template.id}`}>
              {t('User group')}
            </FieldLabel>
            <Input
              id={`group-${template.id}`}
              disabled={!!template.audience}
              value={template.group}
              placeholder={t('All users')}
              onChange={(event) =>
                change(template.id, { group: event.target.value })
              }
            />
          </Field>
          <Field>
            <FieldLabel htmlFor={`audience-${template.id}`}>
              {t('Permission groups')}
            </FieldLabel>
            <Input
              id={`audience-${template.id}`}
              disabled={!!template.group}
              value={template.audience}
              onChange={(event) =>
                change(template.id, { audience: event.target.value })
              }
            />
          </Field>
          <p className='text-muted-foreground text-xs sm:col-span-2'>
            {t(
              'The first matching permission group takes priority, then the user group, then the global template.'
            )}
          </p>
          <Field>
            <FieldLabel htmlFor={`zone-${template.id}`}>
              {t('Timezone')}
            </FieldLabel>
            <Input
              id={`zone-${template.id}`}
              required
              value={template.timezone}
              onChange={(event) =>
                change(template.id, { timezone: event.target.value })
              }
            />
          </Field>
          {(Object.keys(limits) as (keyof typeof limits)[]).map((key) => (
            <Field key={key}>
              <FieldLabel htmlFor={template.id + key}>{limits[key]}</FieldLabel>
              <Input
                type='number'
                required
                min={key === 'cooldown' ? 0 : 1}
                max={
                  {
                    max_count: 1000,
                    max_minutes: 10080,
                    min_minutes: 10080,
                    total_minutes: 44640,
                    cooldown: 44640,
                  }[key]
                }
                id={template.id + key}
                value={template[key]}
                onChange={(event) =>
                  change(template.id, { [key]: Number(event.target.value) })
                }
              />
            </Field>
          ))}
          <Field className='sm:col-span-2'>
            <FieldLabel htmlFor={`instances-${template.id}`}>
              {t('Content filtering instances')}
            </FieldLabel>
            <MultiSelect
              id={`instances-${template.id}`}
              options={options}
              selected={template.instances}
              onChange={(instances) => change(template.id, { instances })}
            />
          </Field>
          <Button
            type='button'
            variant='outline'
            onClick={() =>
              setDraft({
                ...data,
                templates: data.templates.filter(
                  (row) => row.id !== template.id
                ),
              })
            }
          >
            {t('Remove')}
          </Button>
        </fieldset>
      ))}
      <div className='flex flex-wrap gap-2'>
        <Button
          type='button'
          variant='outline'
          disabled={data.templates.length >= 32}
          onClick={() =>
            setDraft({
              ...data,
              templates: [
                ...data.templates,
                {
                  id: Array.from(
                    crypto.getRandomValues(new Uint32Array(4)),
                    (value) => value.toString(16).padStart(8, '0')
                  ).join(''),
                  name: '',
                  group: '',
                  audience: '',
                  period: 'week',
                  timezone: 'UTC',
                  max_count: 3,
                  total_minutes: 120,
                  min_minutes: 5,
                  max_minutes: 60,
                  cooldown: 0,
                  instances: [],
                },
              ],
            })
          }
        >
          {t('Add template')}
        </Button>
        <Button
          type='submit'
          disabled={
            !draft ||
            save.isPending ||
            (data.enabled &&
              (!data.templates.length ||
                data.templates.some((row) => !row.instances.length)))
          }
        >
          {t('Save changes')}
        </Button>
        {draft && (
          <Button
            variant='ghost'
            type='button'
            onClick={() => {
              setDraft(undefined)
              void policy.refetch()
            }}
          >
            {t('Discard changes')}
          </Button>
        )}
      </div>
    </form>
  )
}

export function ExemptionLedger({ bans = false }: { bans?: boolean }) {
  const { t } = useTranslation()
  const labels = useExemptionLabels()
  const client = useQueryClient()
  const user = useAuthStore((state) => state.auth.user?.id)
  const [page, setPage] = useState(1)
  const [filter, setFilter] = useState({
    user_id: '',
    reason: '',
    state: '',
    start: '',
    end: '',
  })
  const [applied, setApplied] = useState(filter)
  const [selected, setSelected] = useState<number>()
  const [confirm, setConfirm] = useState<'revoke' | 'delete' | 'unban'>()
  const [banOpen, setBanOpen] = useState(false)
  const [banUser, setBanUser] = useState<number>()
  const [reason, setReason] = useState('')
  const [expiry, setExpiry] = useState('')
  const key = ['exemption-admin-records', user]
  const records = useQuery({
    queryKey: [...key, 'records', page, applied],
    queryFn: () =>
      exemptionRequest<GrantPage<AdminGrant>>(
        'get',
        `${adminPath}/records`,
        undefined,
        {
          ...applied,
          start: applied.start
            ? Math.floor(new Date(applied.start).getTime() / 1000)
            : undefined,
          end: applied.end
            ? Math.floor(new Date(applied.end).getTime() / 1000)
            : undefined,
          p: page,
          page_size: 10,
        }
      ),
    enabled: !bans,
  })
  const blocked = useQuery({
    queryKey: [...key, 'bans', page],
    queryFn: () =>
      exemptionRequest<GrantPage<Ban>>('get', `${adminPath}/bans`, undefined, {
        p: page,
        page_size: 10,
      }),
    enabled: bans,
  })
  const record = !bans
    ? records.data?.items.find((row) => row.id === selected)
    : undefined
  const ban = bans
    ? blocked.data?.items.find((row) => row.user_id === selected)
    : undefined
  const query = bans ? blocked : records
  const change = useMutation({
    mutationFn: (action: 'revoke' | 'ban' | 'unban' | 'delete') => {
      if (action === 'delete') {
        return exemptionRequest('delete', `${adminPath}/records/${selected}`)
      }
      if (action === 'revoke') {
        return exemptionRequest(
          'post',
          `${adminPath}/records/${selected}/revoke`,
          { reason: reason.trim() }
        )
      }
      if (action === 'ban') {
        return exemptionRequest('post', `${adminPath}/bans`, {
          user_id: banUser,
          reason: reason.trim(),
          expires_at: expiry
            ? Math.floor(new Date(expiry).getTime() / 1000)
            : 0,
        })
      }
      return exemptionRequest('delete', `${adminPath}/bans/${selected}`)
    },
    onError: (error) => handleServerError(error),
    onSuccess: async (_, action) => {
      setSelected(undefined)
      setConfirm(undefined)
      setBanOpen(false)
      setReason('')
      setBanUser(undefined)
      setExpiry('')
      const removesRow =
        action === 'delete' ||
        action === 'unban' ||
        (action === 'revoke' && applied.state === 'active')
      if (removesRow && page > 1 && query.data?.items.length === 1) {
        setPage(page - 1)
      }
      await Promise.all([
        client.invalidateQueries({ queryKey: key }),
        client.invalidateQueries({ queryKey: ['filter-exemption'] }),
      ])
    },
  })
  const confirmationTitles = {
    unban: t('Resume applications'),
    delete: t('Delete application record'),
    revoke: t('Revoke'),
  }
  const confirmationDescriptions = {
    unban: t(
      'Removing this suspension lets the user apply again. It does not restore a revoked exemption.'
    ),
    delete: t(
      'Remove this record from both application histories? Quota, cooldowns and audit evidence are retained.'
    ),
    revoke: t('Ending an exemption does not restore quota.'),
  }
  return (
    <section className='space-y-3'>
      {bans ? (
        <div className='flex justify-end'>
          <Button
            className='min-h-11 sm:min-h-9'
            onClick={() => {
              setBanUser(undefined)
              setReason('')
              setExpiry('')
              setBanOpen(true)
            }}
          >
            {t('Suspend applications')}
          </Button>
        </div>
      ) : (
        <Collapsible>
          <CollapsibleTrigger render={<Button variant='outline' />}>
            <ListFilter />
            {t('Filters')}
            {Object.values(applied).some(Boolean) && ' •'}
          </CollapsibleTrigger>
          <CollapsibleContent>
            <form
              className='mt-2 grid gap-3 rounded-lg border p-3 sm:grid-cols-2 lg:grid-cols-3'
              onSubmit={(event) => {
                event.preventDefault()
                setPage(1)
                setApplied(filter)
              }}
            >
              {(['user_id', 'reason', 'start', 'end'] as const).map((field) => (
                <Field key={field}>
                  <FieldLabel htmlFor={`filter-${field}`}>
                    {
                      {
                        user_id: t('User ID'),
                        reason: t('Reason'),
                        start: t('Start time'),
                        end: t('End time'),
                      }[field]
                    }
                  </FieldLabel>
                  <Input
                    id={`filter-${field}`}
                    type={
                      {
                        user_id: 'number',
                        reason: 'search',
                        start: 'datetime-local',
                        end: 'datetime-local',
                      }[field]
                    }
                    value={filter[field]}
                    onChange={(event) =>
                      setFilter({ ...filter, [field]: event.target.value })
                    }
                  />
                </Field>
              ))}
              <Field>
                <FieldLabel htmlFor='grant-state'>{t('Status')}</FieldLabel>
                <NativeSelect
                  id='grant-state'
                  value={filter.state}
                  onChange={(event) =>
                    setFilter({ ...filter, state: event.target.value })
                  }
                >
                  <NativeSelectOption value=''>{t('All')}</NativeSelectOption>
                  {['active', 'expired', 'revoked', 'cancelled'].map(
                    (state) => (
                      <NativeSelectOption key={state} value={state}>
                        {labels[state]}
                      </NativeSelectOption>
                    )
                  )}
                </NativeSelect>
              </Field>
              <div className='flex flex-wrap items-end justify-end gap-2 sm:col-span-2 lg:col-span-1'>
                <Button
                  className='min-h-11 sm:min-h-9'
                  variant='outline'
                  type='button'
                  onClick={() => {
                    const cleared = {
                      user_id: '',
                      reason: '',
                      state: '',
                      start: '',
                      end: '',
                    }
                    setFilter(cleared)
                    setApplied(cleared)
                    setPage(1)
                  }}
                >
                  {t('Reset')}
                </Button>
                <Button className='min-h-11 sm:min-h-9' type='submit'>
                  {t('Search')}
                </Button>
              </div>
            </form>
          </CollapsibleContent>
        </Collapsible>
      )}
      {query.isError && <ErrorState onRetry={() => void query.refetch()} />}
      {query.isPending && <LoadingState />}
      {query.isSuccess && bans && (
        <StaticDataTable<Ban>
          tableProps={{ 'aria-label': t('Applications suspended') }}
          data={blocked.data?.items ?? []}
          getRowKey={(row) => row.user_id}
          emptyContent={
            <EmptyState
              icon={ShieldBan}
              className='min-h-32'
              title={t('No records')}
            />
          }
          columns={[
            {
              id: 'user',
              header: t('User'),
              cell: (row) => <UserIdentity userId={row.user_id} />,
            },
            {
              id: 'expiry',
              header: t('Expires at'),
              truncate: false,
              cellClassName: 'max-sm:whitespace-normal',
              cell: (row) =>
                row.expires_at
                  ? formatTimestamp(row.expires_at)
                  : t('Never expires'),
            },
            {
              id: 'operator',
              header: t('Operator'),
              className: 'max-sm:hidden',
              cellClassName: 'max-sm:hidden',
              cell: (row) => <UserIdentity userId={row.created_by} />,
            },
            {
              id: 'actions',
              header: t('Actions'),
              className: 'text-right',
              cellClassName: 'text-right',
              cell: (row) => (
                <ExemptionDetailsButton
                  onClick={() => setSelected(row.user_id)}
                />
              ),
            },
          ]}
        />
      )}
      {query.isSuccess && !bans && (
        <GrantRecords
          rows={records.data?.items ?? []}
          user={(row) => <UserIdentity userId={row.user_id} />}
          onView={(row) => setSelected(row.id)}
        />
      )}
      <RecordPages
        page={page}
        total={query.data?.total ?? 0}
        change={setPage}
      />
      <GrantDetails
        grant={confirm ? undefined : record}
        close={() => setSelected(undefined)}
        footer={
          record && (
            <Button
              variant='destructive'
              onClick={() => {
                setReason('')
                setConfirm(record.state === 'active' ? 'revoke' : 'delete')
              }}
            >
              {record.state === 'active'
                ? t('Revoke')
                : t('Delete application record')}
            </Button>
          )
        }
      >
        {record && (
          <DetailSection label={t('Administration')}>
            <DetailRow
              label={t('User')}
              value={<UserIdentity userId={record.user_id} />}
            />
            <DetailRow label={t('Template')} value={record.template_name} />
            <DetailRow
              label={t('Content filtering instances')}
              value={record.instances.join(', ')}
            />
            {record.end_reason && (
              <DetailRow
                label={t('Revocation reason')}
                value={
                  record.end_reason === 'policy_changed'
                    ? t('Configuration changed')
                    : record.end_reason
                }
              />
            )}
          </DetailSection>
        )}
      </GrantDetails>
      <Dialog
        open={!!ban && !confirm}
        onOpenChange={(open) => {
          if (!open) setSelected(undefined)
        }}
        title={t('Suspension details')}
        fitVisualViewport
        contentClassName='sm:max-w-lg'
        bodyClassName='grid gap-4'
        footer={
          <Button variant='outline' onClick={() => setConfirm('unban')}>
            {t('Resume applications')}
          </Button>
        }
      >
        {ban && (
          <>
            <DetailSection label={t('Overview')}>
              <DetailRow
                label={t('User')}
                value={<UserIdentity userId={ban.user_id} />}
              />
              <DetailRow
                label={t('Expires at')}
                value={
                  ban.expires_at
                    ? formatTimestamp(ban.expires_at)
                    : t('Never expires')
                }
              />
              <DetailRow
                label={t('Operator')}
                value={<UserIdentity userId={ban.created_by} />}
              />
            </DetailSection>
            <DetailSection label={t('Reason')}>
              <p className='text-sm wrap-anywhere whitespace-pre-wrap'>
                {ban.reason}
              </p>
            </DetailSection>
          </>
        )}
      </Dialog>
      <Dialog
        open={banOpen}
        onOpenChange={(open) => {
          if (!change.isPending) setBanOpen(open)
        }}
        title={t('Suspend applications')}
        description={t('Suspend applications and revoke access')}
        fitVisualViewport
        initialFocus={false}
        showCloseButton={!change.isPending}
        contentClassName='max-w-[calc(100%-1rem)] overflow-hidden sm:max-w-lg'
        footerClassName='grid grid-cols-2 pb-[max(1rem,env(safe-area-inset-bottom))] sm:flex'
        footer={
          <>
            <Button
              className='min-h-11 sm:min-h-9'
              variant='outline'
              disabled={change.isPending}
              onClick={() => setBanOpen(false)}
            >
              {t('Cancel')}
            </Button>
            <Button
              className='min-h-11 sm:min-h-9'
              type='submit'
              form='exemption-ban-form'
              disabled={!banUser || !reason.trim() || change.isPending}
            >
              {t('Confirm')}
            </Button>
          </>
        }
      >
        <form
          id='exemption-ban-form'
          onSubmit={(event) => {
            event.preventDefault()
            if (banUser && reason.trim() && !change.isPending) {
              change.mutate('ban')
            }
          }}
        >
          <fieldset disabled={change.isPending} className='grid min-w-0 gap-4'>
            <Field>
              <FieldLabel htmlFor='ban-user'>{t('User')}</FieldLabel>
              <UserSelector
                id='ban-user'
                disabled={change.isPending}
                value={banUser}
                onChange={setBanUser}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor='ban-expiry'>
                {t('Until')} ({t('Optional')})
              </FieldLabel>
              <Input
                id='ban-expiry'
                type='datetime-local'
                className='h-11'
                value={expiry}
                onChange={(event) => setExpiry(event.target.value)}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor='ban-reason'>{t('Reason')}</FieldLabel>
              <Textarea
                id='ban-reason'
                required
                maxLength={500}
                value={reason}
                onChange={(event) => setReason(event.target.value)}
              />
            </Field>
          </fieldset>
        </form>
      </Dialog>
      <ConfirmDialog
        open={!!confirm && (!!record || !!ban)}
        onOpenChange={(open) => {
          if (!open && !change.isPending) setConfirm(undefined)
        }}
        title={confirm && confirmationTitles[confirm]}
        desc={confirm ? confirmationDescriptions[confirm] : ''}
        confirmText={confirm && confirmationTitles[confirm]}
        destructive={confirm !== 'unban'}
        disabled={confirm === 'revoke' && !reason.trim()}
        isLoading={change.isPending}
        handleConfirm={() => {
          if (confirm) change.mutate(confirm)
        }}
      >
        {(record || ban) && (
          <p className='min-w-0'>
            <UserIdentity userId={record?.user_id ?? ban?.user_id ?? 0} />
            {record && ` · #${record.id}`}
          </p>
        )}
        {confirm === 'revoke' && (
          <Field>
            <FieldLabel htmlFor='revoke-reason'>{t('Reason')}</FieldLabel>
            <Textarea
              id='revoke-reason'
              maxLength={500}
              value={reason}
              onChange={(event) => setReason(event.target.value)}
            />
          </Field>
        )}
      </ConfirmDialog>
    </section>
  )
}
