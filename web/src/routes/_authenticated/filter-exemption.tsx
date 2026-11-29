import { createFileRoute } from '@tanstack/react-router'

import { FilterExemptionPage } from '@/features/filter-exemption'

export const Route = createFileRoute('/_authenticated/filter-exemption')({
  component: FilterExemptionPage,
})
