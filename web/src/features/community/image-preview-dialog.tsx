import { ArrowLeft01Icon, ArrowRight01Icon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useEffect, type ComponentProps } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

export type PreviewImage = {
  id?: string
  url: string
  filename: string
}

export function ImagePreviewDialog(props: {
  images: PreviewImage[]
  index: number | null
  onClose: () => void
  onIndexChange: (index: number) => void
  finalFocus?: ComponentProps<typeof Dialog>['finalFocus']
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const total = props.images.length
  const activeIndex =
    props.index !== null && props.index >= 0 && props.index < total
      ? props.index
      : null
  const activeImage = activeIndex !== null ? props.images[activeIndex] : null
  const hasMultiple = total > 1
  const onIndexChange = props.onIndexChange

  useEffect(() => {
    if (activeIndex === null || total <= 1) return
    const current = activeIndex
    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === 'ArrowLeft') {
        event.preventDefault()
        onIndexChange((current - 1 + total) % total)
      } else if (event.key === 'ArrowRight') {
        event.preventDefault()
        onIndexChange((current + 1) % total)
      }
    }
    // Base UI DialogPopup stops bubble propagation for arrow keys, so listen in capture phase.
    window.addEventListener('keydown', handleKeyDown, true)
    return () => window.removeEventListener('keydown', handleKeyDown, true)
  }, [activeIndex, total, onIndexChange])

  const counterText =
    activeIndex !== null && hasMultiple
      ? `${formatNumber(activeIndex + 1, locale)} / ${formatNumber(total, locale)}`
      : ''
  const descriptionParts = [activeImage?.filename, counterText].filter(Boolean)

  return (
    <Dialog
      open={activeImage !== null}
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
      finalFocus={props.finalFocus}
      title={t('Image Preview')}
      description={descriptionParts.join(' · ') || undefined}
      contentHeight='100%'
      contentClassName='dark fixed inset-0 top-0 left-0 h-dvh max-h-dvh w-dvw max-w-none translate-x-0 translate-y-0 gap-3 rounded-none border-0 bg-black/95 p-4 text-white ring-0 sm:max-w-none sm:p-6'
      headerClassName='pr-10'
      titleClassName='text-sm font-medium text-white'
      descriptionClassName='truncate text-xs text-white/70'
      scrollAreaClassName='mx-0 flex min-h-0 flex-1 items-center justify-center overflow-hidden'
      bodyClassName='flex h-full w-full flex-col items-center justify-center gap-3 p-0'
    >
      {activeImage && activeIndex !== null && (
        <>
          <div
            className='relative flex min-h-0 w-full flex-1 items-center justify-center'
            onClick={(event) => {
              if (event.target === event.currentTarget) props.onClose()
            }}
          >
            {hasMultiple && (
              <Button
                type='button'
                variant='ghost'
                size='icon-lg'
                aria-label={t('Previous image')}
                title={t('Previous image')}
                className='absolute left-2 z-10 rounded-full bg-white/15 text-white ring-1 ring-white/20 backdrop-blur-xs hover:bg-white/25 hover:text-white'
                onClick={() =>
                  props.onIndexChange((activeIndex - 1 + total) % total)
                }
              >
                <HugeiconsIcon
                  icon={ArrowLeft01Icon}
                  size={20}
                  aria-hidden='true'
                />
              </Button>
            )}
            <img
              src={activeImage.url}
              alt={activeImage.filename || t('Image Preview')}
              className='max-h-full max-w-full rounded object-contain select-none'
            />
            {hasMultiple && (
              <Button
                type='button'
                variant='ghost'
                size='icon-lg'
                aria-label={t('Next image')}
                title={t('Next image')}
                className='absolute right-2 z-10 rounded-full bg-white/15 text-white ring-1 ring-white/20 backdrop-blur-xs hover:bg-white/25 hover:text-white'
                onClick={() => props.onIndexChange((activeIndex + 1) % total)}
              >
                <HugeiconsIcon
                  icon={ArrowRight01Icon}
                  size={20}
                  aria-hidden='true'
                />
              </Button>
            )}
          </div>
          {hasMultiple && (
            <div className='flex max-w-full shrink-0 items-center gap-2 overflow-x-auto px-1 py-1'>
              {props.images.map((item, index) => (
                <Button
                  key={item.id ?? item.url}
                  type='button'
                  variant='ghost'
                  aria-label={t('View image {{index}} of {{total}}', {
                    index: formatNumber(index + 1, locale),
                    total: formatNumber(total, locale),
                  })}
                  aria-current={index === activeIndex ? 'true' : undefined}
                  className={cn(
                    'size-12 shrink-0 overflow-hidden rounded-md border p-0 transition-opacity',
                    index === activeIndex
                      ? 'border-white opacity-100 ring-2 ring-white/80'
                      : 'border-white/20 opacity-60 hover:opacity-100'
                  )}
                  onClick={() => props.onIndexChange(index)}
                >
                  <img
                    src={item.url}
                    alt=''
                    aria-hidden='true'
                    className='size-full object-cover'
                  />
                </Button>
              ))}
            </div>
          )}
        </>
      )}
    </Dialog>
  )
}
