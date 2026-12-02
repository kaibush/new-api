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
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { Send } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import { publishFrontendRelease, type PublishFrontendReleaseInput } from './api'
import type { FrontendRelease } from './store'

const MAX_VERSION_LENGTH = 80
const MAX_NOTES_LENGTH = 2000
const PUBLISH_FORM_ID = 'frontend-release-publish-form'

const releaseSchema = z.object({
  version: z.string().trim().min(1).max(MAX_VERSION_LENGTH),
  notes: z.string().trim().max(MAX_NOTES_LENGTH),
})

type PublishReleaseDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  nextRevision: number
  initialValues?: PublishFrontendReleaseInput | null
  onPublished: (release: FrontendRelease) => void
}

export function PublishReleaseDialog(props: PublishReleaseDialogProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [pending, setPending] = useState<PublishFrontendReleaseInput | null>(
    null
  )

  const form = useForm<PublishFrontendReleaseInput>({
    resolver: zodResolver(releaseSchema),
    defaultValues: { version: '', notes: '' },
  })

  const versionValue = form.watch('version')
  const notesValue = form.watch('notes')

  useEffect(() => {
    if (!props.open) return
    if (props.initialValues) {
      form.reset({
        version: props.initialValues.version,
        notes: props.initialValues.notes,
      })
    } else {
      form.reset({ version: '', notes: '' })
    }
  }, [props.open, props.initialValues, form])

  const publish = useMutation({
    mutationFn: publishFrontendRelease,
    onSuccess: (release) => {
      setPending(null)
      form.reset({ version: '', notes: '' })
      props.onPublished(release)
      props.onOpenChange(false)
      toast.success(t('Version notification published'))
    },
  })

  const handleDialogOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && (publish.isPending || pending !== null)) return
    props.onOpenChange(nextOpen)
  }

  return (
    <>
      <Dialog
        open={props.open}
        onOpenChange={handleDialogOpenChange}
        title={t('Publish version notification')}
        description={t(
          'Deploy the update first, then publish a notification asking online users to refresh.'
        )}
        contentClassName='sm:max-w-xl'
        footer={
          <>
            <Button
              type='button'
              variant='outline'
              disabled={publish.isPending}
              onClick={() => props.onOpenChange(false)}
            >
              {t('Cancel')}
            </Button>
            <Button
              type='submit'
              form={PUBLISH_FORM_ID}
              disabled={publish.isPending}
            >
              <Send data-icon='inline-start' />
              {t('Publish version notification')}
            </Button>
          </>
        }
      >
        <div className='bg-muted/50 mb-4 flex items-center justify-between rounded-lg border px-3 py-2 text-xs'>
          <span className='text-muted-foreground'>
            {t('Next revision number')}
          </span>
          <span className='font-mono font-semibold tabular-nums'>
            #{formatNumber(props.nextRevision, locale)}
          </span>
        </div>

        <Form {...form}>
          <form
            id={PUBLISH_FORM_ID}
            className='space-y-4'
            onSubmit={form.handleSubmit(setPending)}
          >
            <FormField
              control={form.control}
              name='version'
              render={({ field }) => (
                <FormItem>
                  <div className='flex items-center justify-between gap-2'>
                    <FormLabel>{t('Version')}</FormLabel>
                    <span className='text-muted-foreground text-xs tabular-nums'>
                      {versionValue.length}/{MAX_VERSION_LENGTH}
                    </span>
                  </div>
                  <FormControl>
                    <Input
                      {...field}
                      maxLength={MAX_VERSION_LENGTH}
                      placeholder={t('e.g. v2.1.0 or Gateway upgrade')}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Displayed as the headline in the refresh prompt for signed-in users.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='notes'
              render={({ field }) => (
                <FormItem>
                  <div className='flex items-center justify-between gap-2'>
                    <FormLabel>{t('Release notes')}</FormLabel>
                    <span className='text-muted-foreground text-xs tabular-nums'>
                      {notesValue.length}/{MAX_NOTES_LENGTH}
                    </span>
                  </div>
                  <FormControl>
                    <Textarea
                      {...field}
                      maxLength={MAX_NOTES_LENGTH}
                      rows={6}
                      placeholder={t(
                        'Optional summary of highlights, fixes, or breaking changes'
                      )}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </form>
        </Form>
      </Dialog>

      <ConfirmDialog
        open={pending !== null}
        onOpenChange={(nextOpen) => {
          if (!nextOpen && !publish.isPending) setPending(null)
        }}
        title={t('Publish version notification')}
        desc={t(
          'All signed-in users with an older open page will be asked to refresh. Continue?'
        )}
        confirmText={t('Publish version notification')}
        isLoading={publish.isPending}
        handleConfirm={() => {
          if (pending) publish.mutate(pending)
        }}
      />
    </>
  )
}
