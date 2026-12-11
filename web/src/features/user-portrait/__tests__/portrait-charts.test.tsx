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
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

import { PortraitActivityChart } from '../components/portrait-activity-chart'
import { PortraitModelDonut } from '../components/portrait-model-donut'
import {
  comparisonTrend,
  modelTrend,
  tokenTrend,
} from '../lib/portrait-trend-data'
import type { PortraitAnalytics, PortraitModel, PortraitUsage } from '../types'

// Keep VChart's canvas renderer outside jsdom while exposing the chosen plot.
vi.mock('@visactor/react-vchart', () => ({
  VChart: (props: { spec: { type: string } }) => (
    <output>{props.spec.type}</output>
  ),
}))

const MONDAY = 1704067200
const TUESDAY = MONDAY + 24 * 3600
const WEDNESDAY = TUESDAY + 24 * 3600
const usage: PortraitUsage = {
  quota: 80,
  gross_quota: 100,
  refund_quota: 20,
  token_used: 75,
  prompt_tokens: 50,
  completion_tokens: 20,
  unsplit_tokens: 5,
  count: 3,
}

function period(): PortraitAnalytics {
  return {
    meta: {
      timezone: 'UTC',
      start_timestamp: MONDAY,
      end_timestamp: WEDNESDAY + 24 * 3600,
      effective_start_timestamp: MONDAY,
      effective_end_timestamp: WEDNESDAY + 24 * 3600,
      resolution_seconds: 3600,
      approximate: false,
      includes_realtime_cache: true,
      granularity: 'day',
      buckets: [MONDAY, TUESDAY, WEDNESDAY],
      prev_buckets: [MONDAY - 2 * 24 * 3600, MONDAY - 24 * 3600],
    },
    kpis: {
      quota: 80,
      gross_quota: 100,
      refund_quota: 20,
      total_tokens: 75,
      prompt_tokens: 50,
      completion_tokens: 20,
      unsplit_tokens: 5,
      request_count: 3,
      distinct_models: 1,
      active_buckets: 1,
      total_buckets: 3,
    },
    series_by_model: [],
    prev_totals_by_bucket: [],
    weekday_hour_heatmap: [],
    tokens_breakdown: [],
    models: [],
    flows: [],
    tags: [],
  }
}

describe('portrait usage trend', () => {
  it('retains refunds, groups models beyond the series limit and includes empty buckets', () => {
    const data = period()
    data.series_by_model = [
      { ...usage, bucket: MONDAY, model_name: 'primary' },
      {
        ...usage,
        quota: -25,
        gross_quota: 0,
        refund_quota: 25,
        bucket: MONDAY,
        model_name: 'secondary',
      },
    ]
    const trend = modelTrend(
      data,
      'quota',
      [{ model: 'primary', label: 'primary', color: 'blue' }],
      { label: 'Other models', color: 'gray' },
      undefined
    )

    expect(
      trend.values
        .filter((row) => row.bucket === MONDAY)
        .map((row) => row.value)
    ).toEqual([80, -25])
    expect(
      trend.values
        .filter((row) => row.bucket === TUESDAY)
        .map((row) => row.value)
    ).toEqual([0, 0])
    expect(trend.series.map((row) => row.label)).toEqual([
      'primary',
      'Other models',
    ])
  })

  it('shows historical unsplit tokens in a separate series when filtering to a model', () => {
    const data = period()
    data.series_by_model = [
      { ...usage, bucket: MONDAY, model_name: 'primary' },
      { ...usage, bucket: MONDAY, model_name: 'other' },
    ]
    const trend = tokenTrend(
      data,
      'primary',
      'Input',
      'Output',
      'Unsplit',
      'gray'
    )

    expect(
      trend.values
        .filter((row) => row.bucket === MONDAY)
        .map((row) => row.value)
    ).toEqual([50, 20, 5])
    expect(trend.series.map((row) => row.label)).toEqual([
      'Input',
      'Output',
      'Unsplit',
    ])
  })

  it('keeps a missing period counterpart off the previous curve', () => {
    const data = period()
    data.prev_totals_by_bucket = [
      { bucket_index: 1, quota: 45, token_used: 63, count: 2 },
    ]

    expect(comparisonTrend(data, 'requests').previous).toEqual([
      { bucket: MONDAY, value: 0 },
      { bucket: TUESDAY, value: 2 },
    ])
  })
})

describe('portrait visualization controls', () => {
  it('supports keyboard filtering and exposes the pressed model state', async () => {
    const user = userEvent.setup()
    const models: PortraitModel[] = [
      {
        ...usage,
        model_name: 'sample-model',
        quota_share: 1,
        token_share: 1,
      },
    ]
    const colors = {
      topModels: ['sample-model'],
      getColor: () => '#1664ff',
      other: '#94a3b8',
    }
    const appearance = { theme: 'light' as const, themeReady: false, radius: 4 }
    const onToggleModel = vi.fn()
    const { rerender } = render(
      <PortraitModelDonut
        appearance={appearance}
        models={models}
        metric='quota'
        colors={colors}
        onToggleModel={onToggleModel}
      />
    )
    const model = screen.getByRole('button', { name: /sample-model/ })
    await user.tab()
    expect(model).toHaveFocus()
    expect(model).toHaveAttribute('aria-pressed', 'false')
    await user.keyboard('{Enter}')
    expect(onToggleModel).toHaveBeenCalledWith('sample-model')
    rerender(
      <PortraitModelDonut
        appearance={appearance}
        models={models}
        metric='quota'
        colors={colors}
        onToggleModel={onToggleModel}
        selectedModel='sample-model'
      />
    )
    expect(model).toHaveAttribute('aria-pressed', 'true')
  })

  it('switches from an hourly bar chart to a weekday heatmap and keeps the peak total', async () => {
    const data = period()
    data.weekday_hour_heatmap = [
      { weekday: 1, hour: 14, count: 3, quota: 2, token_used: 1 },
      { weekday: 2, hour: 14, count: 2, quota: 1, token_used: 1 },
    ]
    const appearance = { theme: 'light' as const, themeReady: true, radius: 4 }
    const { rerender } = render(
      <PortraitActivityChart
        appearance={appearance}
        data={{ ...data, meta: { ...data.meta, end_timestamp: WEDNESDAY } }}
      />
    )
    expect(await screen.findByText('bar')).toBeInTheDocument()
    expect(screen.getByText(/14:00.*5/)).toBeVisible()
    rerender(<PortraitActivityChart appearance={appearance} data={data} />)
    expect(await screen.findByText('heatmap')).toBeInTheDocument()
    expect(screen.getByText(/14:00.*5/)).toBeVisible()
  })
})
