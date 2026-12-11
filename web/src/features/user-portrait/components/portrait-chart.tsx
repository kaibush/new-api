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
import type { ISpec } from '@visactor/vchart'
import type {
  EventCallback,
  EventParamsDefinition,
} from '@visactor/vchart/esm/event/interface'
import { lazy, Suspense, useMemo } from 'react'

import { Skeleton } from '@/components/ui/skeleton'
import { VCHART_OPTION } from '@/lib/vchart'

const VChart = lazy(() =>
  import('@visactor/react-vchart').then((module) => ({
    default: module.VChart,
  }))
)

export type PortraitChartAppearance = {
  theme: 'light' | 'dark'
  themeReady: boolean
  radius: number
}

export type PortraitChartClickHandler = EventCallback<
  EventParamsDefinition['click']
>

type ChartProps = {
  appearance: PortraitChartAppearance
  spec: ISpec
  chartKey: string
  label: string
  onClick?: PortraitChartClickHandler
}

export function PortraitChart(props: ChartProps) {
  const spec = useMemo(
    () => ({
      ...props.spec,
      theme: props.appearance.theme,
      // A color keeps VChart from recompiling a background mark on data updates.
      background: 'transparent',
      // VChart's HTML tooltip interpolates its labels as HTML. Model names
      // and key aliases are data and render as plain text on the canvas.
      tooltip: { ...props.spec.tooltip, renderMode: 'canvas' as const },
    }),
    [props.spec, props.appearance.theme]
  )
  const placeholder = <Skeleton className='h-full w-full' />
  if (!props.appearance.themeReady) return placeholder

  return (
    <div role='img' aria-label={props.label} className='h-full min-h-0 w-full'>
      <Suspense fallback={placeholder}>
        <VChart
          key={`${props.chartKey}-${props.appearance.theme}`}
          spec={spec}
          options={VCHART_OPTION}
          onClick={props.onClick}
        />
      </Suspense>
    </div>
  )
}
