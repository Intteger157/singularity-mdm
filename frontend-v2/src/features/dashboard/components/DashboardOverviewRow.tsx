import { useTranslation } from 'react-i18next'
import { DashboardApplicationHealth } from '@/features/dashboard/components/DashboardApplicationHealth'
import { DashboardFleetHealth } from '@/features/dashboard/components/DashboardFleetHealth'
import type { DashboardMetrics } from '@/features/dashboard/lib/dashboard-metrics'
import { dashboardPanelClass, dashboardTitleClass } from '@/features/dashboard/lib/dashboard-styles'
import { cn } from '@/lib/utils'
import type { Platform } from '@/shared/api/types/platform'

interface OverviewProps {
  metrics: DashboardMetrics
  platform: Platform
  limited: boolean
}

export function DashboardOverviewRow({ metrics, platform, limited }: OverviewProps) {
  const { t, i18n } = useTranslation()
  const { enrolled, total, notEnrolled, enrolledLastMonth } = metrics
  const integer = new Intl.NumberFormat(i18n.language)
  const percent = new Intl.NumberFormat(i18n.language, { style: 'percent', maximumFractionDigits: 1 })

  return (
    <div className={cn(dashboardPanelClass, '@container/overview')}>
      <div className="grid @xl/overview:grid-cols-2 @min-[58rem]/overview:grid-cols-[1.55fr_1fr_1.1fr]">
        <div className="@xl/overview:col-span-2 @min-[58rem]/overview:col-span-1">
          <DashboardFleetHealth metrics={metrics} />
        </div>
        <section className="flex flex-col gap-4 border-t p-4 @min-[58rem]/overview:border-t-0 @min-[58rem]/overview:border-l @min-[58rem]/overview:p-5">
          <h2 className={dashboardTitleClass}>{t('dashboard.overview.enrollment')}</h2>
          {limited ? (
            <p className="text-sm text-muted-foreground">{t('dashboard.noRegistrationData')}</p>
          ) : (
            <>
              <div className="my-auto space-y-2">
                <div className="flex flex-wrap items-baseline justify-between gap-1 tabular-nums">
                  <span className="text-2xl font-semibold tracking-tight">
                    {integer.format(enrolled)} <span className="text-sm font-normal text-muted-foreground">/ {integer.format(total)}</span>
                  </span>
                  <span className="text-xs font-medium text-violet-700 dark:text-violet-400">{percent.format(enrolled / total)}</span>
                </div>
                <div className="h-2 overflow-hidden rounded-full bg-muted">
                  <div className="h-full rounded-full bg-violet-500" style={{ width: `${100 * enrolled / total}%` }} />
                </div>
              </div>
              <dl className="space-y-2 text-[0.8125rem] tabular-nums @min-[75rem]/overview:text-sm">
                <div className="flex justify-between gap-2">
                  <dt className="text-muted-foreground">{t('dashboard.fleetHealth.notEnrolled')}</dt>
                  <dd className="font-medium">{integer.format(notEnrolled)}</dd>
                </div>
                <div className="flex justify-between gap-2">
                  <dt className="text-muted-foreground">{t(platform === 'windows' ? 'dashboard.activeMonth' : 'dashboard.newMonth')}</dt>
                  <dd className="font-medium">{integer.format(enrolledLastMonth)}</dd>
                </div>
              </dl>
            </>
          )}
        </section>
        <DashboardApplicationHealth metrics={metrics} platform={platform} />
      </div>
    </div>
  )
}
