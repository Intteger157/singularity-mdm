import type { SummaryResponse } from '@/shared/api/types/summary'

const statuses = ['green', 'yellow', 'red', 'grey', 'brown'] as const
export type FleetStatus = typeof statuses[number]

export function deriveDashboardMetrics(data: SummaryResponse) {
  const total = data.devicesTotal
  const enrolled = data.devicesEnrolled
  const counts: Record<FleetStatus, number> = { green: 0, yellow: 0, red: 0, grey: 0, brown: 0 }
  for (const item of data.statusSummary ?? []) {
    const code = statuses.find((value) => value === item.stringAttr)
    if (code) counts[code] += item.number
  }

  // Older endpoints can omit devices without a check-in. Never infer that they are offline.
  const reported = statuses.reduce((sum, code) => sum + counts[code], 0)
  counts.grey += Math.max(0, total - reported)
  const fleetHealth = statuses
    .filter((code) => code !== 'brown' || counts.brown > 0)
    .map((code) => ({ code, count: counts[code] }))

  // A Windows device may report both a successful and a failed installation.
  // Application counts are independent and do not belong in the connectivity chart.
  const installs = { success: 0, mismatch: 0, failure: 0 }
  for (const item of data.installSummary ?? []) {
    const key = item.stringAttr.trim().toUpperCase()
    if (key.includes('FAIL')) installs.failure += item.number
    else if (key.includes('MISMATCH') || key.includes('VERSION')) installs.mismatch += item.number
    else if (key.includes('SUCCESS')) installs.success += item.number
  }

  return {
    total,
    enrolled,
    notEnrolled: Math.max(total - enrolled, 0),
    enrolledLastMonth: data.devicesEnrolledLastMonth,
    fleetHealth,
    installs,
    inconsistent: reported > total || enrolled > total,
  }
}

export type DashboardMetrics = ReturnType<typeof deriveDashboardMetrics>
