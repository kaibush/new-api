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
import { useThemeCustomization } from '@/context/theme-customization-provider'
import { useThemeRadiusPx } from '@/lib/theme-radius'
import { useChartTheme } from '@/lib/use-chart-theme'

import type { PortraitModelColors } from '../lib/portrait-chart-data'
import type { PortraitAnalytics, PortraitMetric } from '../types'
import { PortraitActivityChart } from './portrait-activity-chart'
import { PortraitFlowChart } from './portrait-flow-chart'
import { PortraitModelDonut } from './portrait-model-donut'
import { PortraitTrendChart } from './portrait-trend-chart'

type PortraitChartsProps = {
  data: PortraitAnalytics
  colors: PortraitModelColors
  selectedModel?: string
  metric: PortraitMetric
  onMetricChange: (metric: PortraitMetric) => void
  onToggleModel: (model: string) => void
}

export function PortraitCharts(props: PortraitChartsProps) {
  const { resolvedTheme, themeReady } = useChartTheme()
  const { customization } = useThemeCustomization()
  const radius =
    useThemeRadiusPx(
      '--radius-md',
      `${customization.preset}:${customization.radius}`
    ) ?? 4
  const appearance = { theme: resolvedTheme, themeReady, radius }

  return (
    <div className='grid min-w-0 gap-4 xl:grid-cols-12'>
      <PortraitTrendChart
        appearance={appearance}
        className='xl:col-span-8'
        colors={props.colors}
        data={props.data}
        metric={props.metric}
        selectedModel={props.selectedModel}
        onMetricChange={props.onMetricChange}
      />
      <PortraitModelDonut
        appearance={appearance}
        className='xl:col-span-4'
        colors={props.colors}
        models={props.data.models}
        metric={props.metric}
        selectedModel={props.selectedModel}
        onToggleModel={props.onToggleModel}
      />
      <PortraitFlowChart
        appearance={appearance}
        className='xl:col-span-7'
        data={props.data}
        metric={props.metric}
        selectedModel={props.selectedModel}
      />
      <PortraitActivityChart
        appearance={appearance}
        className='xl:col-span-5'
        data={props.data}
      />
    </div>
  )
}
