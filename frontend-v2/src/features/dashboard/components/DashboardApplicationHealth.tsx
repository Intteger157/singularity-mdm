import { Link } from '@tanstack/react-router'
import { ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import type { DashboardMetrics } from '@/features/dashboard/lib/dashboard-metrics'
import { dashboardTitleClass } from '@/features/dashboard/lib/dashboard-styles'
import type { Platform } from '@/shared/api/types/platform'
import { cn } from '@/lib/utils'

const rows = [
  { key: 'success', color: 'bg-emerald-500' },
  { key: 'mismatch', color: 'bg-amber-500' },
  { key: 'failure', color: 'bg-rose-500' },
] as const

interface ApplicationHealthProps {
  metrics: DashboardMetrics
  platform: Platform
}

export function DashboardApplicationHealth({ metrics, platform }: ApplicationHealthProps) {
  const { t, i18n } = useTranslation()
  const { total, installs } = metrics

  return (
    <section className="flex flex-col gap-4 border-t p-4 @xl/overview:border-l @min-[58rem]/overview:border-t-0 @min-[58rem]/overview:p-5">
      <h2 className={dashboardTitleClass}>
        <Link
          to={platform === 'windows' ? '/windows/applications' : '/applications'}
          className="flex items-center justify-between gap-1 rounded-sm hover:underline"
          title={t('dashboard.applicationHealth.viewApplications')}
        >
          {t('dashboard.installTitle')}
          <ChevronRight className="size-4 text-muted-foreground" />
        </Link>
      </h2>
      {rows.some(({ key }) => installs[key] > 0) ? (
        <dl className="flex flex-1 flex-col justify-between gap-3 text-[0.8125rem] tabular-nums @min-[75rem]/overview:text-sm">
          {rows.map(({ key, color }) => (
            <div key={key} className="grid grid-cols-[1fr_auto] items-center gap-x-2 gap-y-1.5">
              <dt className="text-muted-foreground">{t(`dashboard.applicationHealth.${key}`)}</dt>
              <dd className="font-medium">{installs[key].toLocaleString(i18n.language)}</dd>
              <div className="col-span-2 h-1.5 overflow-hidden rounded-full bg-muted" aria-hidden>
                <div className={cn('h-full rounded-full', color)} style={{ width: `${Math.min(100, 100 * installs[key] / total)}%` }} />
              </div>
            </div>
          ))}
        </dl>
      ) : (
        <p className="my-auto text-sm text-muted-foreground">{t('dashboard.installEmpty')}</p>
      )}
    </section>
  )
}
