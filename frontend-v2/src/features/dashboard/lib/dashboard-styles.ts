import { PAGE_FLAT_CARD_CLASS } from '@/shared/layout/page-layout'
import { cn } from '@/lib/utils'
import type { FleetStatus } from '@/features/dashboard/lib/dashboard-metrics'

export const dashboardPanelClass = cn(PAGE_FLAT_CARD_CLASS, 'min-w-0 overflow-hidden rounded-xl')
export const dashboardTitleClass = 'text-sm font-semibold text-foreground'
export const dashboardHeadingClass = 'flex flex-wrap items-center justify-between gap-3 px-4 py-3'

export const statusColor: Record<FleetStatus, string> = {
  green: 'text-emerald-500',
  yellow: 'text-amber-500',
  red: 'text-rose-500',
  grey: 'text-zinc-400',
  brown: 'text-orange-700 dark:text-orange-600',
}
