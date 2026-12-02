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
import { CopyPlus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatTimestampToDate } from '@/lib/format'

import type { FrontendRelease } from './store'

type ReleaseDetailDialogProps = {
  release: FrontendRelease | null
  isActive: boolean
  onOpenChange: (open: boolean) => void
  onUseAsTemplate: (release: FrontendRelease) => void
  onDelete: (release: FrontendRelease) => void
  deleteDisabled?: boolean
}

export function ReleaseDetailDialog(props: ReleaseDetailDialogProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const release = props.release

  return (
    <Dialog
      open={release !== null}
      onOpenChange={props.onOpenChange}
      title={t('Release details')}
      contentClassName='sm:max-w-xl'
      footer={
        release ? (
          <>
            <Button
              type='button'
              variant='outline'
              onClick={() => props.onUseAsTemplate(release)}
            >
              <CopyPlus data-icon='inline-start' />
              {t('Use as template')}
            </Button>
            <Button
              type='button'
              variant='destructive'
              disabled={props.deleteDisabled}
              onClick={() => props.onDelete(release)}
            >
              <Trash2 data-icon='inline-start' />
              {t('Delete')}
            </Button>
            <Button
              type='button'
              variant='secondary'
              onClick={() => props.onOpenChange(false)}
            >
              {t('Close')}
            </Button>
          </>
        ) : null
      }
    >
      {release ? (
        <div className='space-y-4'>
          <div className='bg-muted/40 space-y-3 rounded-lg border p-4'>
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <div className='flex min-w-0 items-center gap-2'>
                <span className='text-base font-semibold break-all'>
                  {release.version}
                </span>
                <CopyButton
                  value={release.version}
                  size='sm'
                  aria-label={t('Copy version')}
                  tooltip={t('Copy version')}
                />
              </div>
              <StatusBadge
                label={props.isActive ? t('Active') : t('Historical')}
                variant={props.isActive ? 'success' : 'neutral'}
                copyable={false}
              />
            </div>

            <div className='text-muted-foreground grid gap-2 text-xs sm:grid-cols-2'>
              <div className='flex items-center gap-1.5'>
                <span>{t('Revision')}:</span>
                <span className='text-foreground font-mono font-medium tabular-nums'>
                  #{formatNumber(release.revision, locale)}
                </span>
              </div>
              <div className='flex items-center gap-1.5'>
                <span>{t('Published at')}:</span>
                <span className='text-foreground tabular-nums'>
                  {release.published_at
                    ? formatTimestampToDate(release.published_at)
                    : '—'}
                </span>
              </div>
            </div>
          </div>

          <div className='space-y-2'>
            <div className='flex items-center justify-between gap-2'>
              <h4 className='text-sm font-medium'>{t('Release notes')}</h4>
              {release.notes ? (
                <CopyButton
                  value={release.notes}
                  size='sm'
                  variant='ghost'
                  aria-label={t('Copy release notes')}
                  tooltip={t('Copy release notes')}
                />
              ) : null}
            </div>
            {release.notes ? (
              <div className='bg-muted/20 max-h-72 overflow-y-auto rounded-lg border p-3.5 text-sm leading-relaxed break-words whitespace-pre-wrap'>
                {release.notes}
              </div>
            ) : (
              <div className='text-muted-foreground bg-muted/20 rounded-lg border border-dashed p-4 text-center text-sm'>
                {t('No release notes')}
              </div>
            )}
          </div>
        </div>
      ) : null}
    </Dialog>
  )
}
