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
import { useTranslation } from 'react-i18next'

import { StatusBadge } from '@/components/status-badge'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'

export type UserConcurrencyBadgeProps = {
  enabled?: boolean
  effective?: number
  active?: number
  className?: string
}

export function UserConcurrencyBadge(props: UserConcurrencyBadgeProps) {
  const { t } = useTranslation()

  if (!props.enabled) {
    return null
  }

  const effective = Math.max(0, props.effective ?? 0)
  const active = Math.max(0, props.active ?? 0)

  let label: string
  let tooltipText: string
  let variant: 'info' | 'warning' | 'success' = 'info'

  if (effective > 0) {
    if (active >= effective) {
      variant = 'warning'
    }
    label =
      active > 0
        ? t('Concurrency: {{active}} / {{limit}}', {
            active,
            limit: effective,
          })
        : t('Concurrency limit: {{limit}}', { limit: effective })
    tooltipText = t(
      'Maximum simultaneous model requests allowed for your account ({{active}} active / {{limit}} max).',
      { active, limit: effective }
    )
  } else {
    variant = 'success'
    label =
      active > 0
        ? t('Concurrency: {{active}} / Unlimited', { active })
        : t('Concurrency: Unlimited')
    tooltipText = t(
      'Your account has no concurrency limit ({{active}} active).',
      { active }
    )
  }

  return (
    <Tooltip>
      <TooltipTrigger render={<div className='inline-flex cursor-help' />}>
        <StatusBadge
          label={label}
          variant={variant}
          copyable={false}
          className={props.className}
        />
      </TooltipTrigger>
      <TooltipContent>
        <p className='text-xs'>{tooltipText}</p>
      </TooltipContent>
    </Tooltip>
  )
}
