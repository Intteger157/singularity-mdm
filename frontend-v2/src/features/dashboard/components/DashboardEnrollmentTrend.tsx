import { useTranslation } from 'react-i18next'
import { dashboardPanelClass, dashboardTitleClass } from '@/features/dashboard/lib/dashboard-styles'
import type { ChartItem } from '@/shared/api/types/summary'

export function DashboardEnrollmentTrend({ monthly }: { monthly: ChartItem[] }) {
  const { t, i18n } = useTranslation()
  if (!monthly?.length) return null
  const points = monthly.slice(-12)
  const max = Math.max(...points.map((point) => point.number), 1)

  return (
    <section className={dashboardPanelClass}>
      <h2 className={`${dashboardTitleClass} px-4 pt-4`}>{t('dashboard.activity.title')}</h2>
      <dl className="grid grid-cols-[repeat(auto-fit,minmax(4rem,1fr))] gap-3 p-4 text-center text-xs tabular-nums">
        {points.map(({ stringAttr, number }, index) => (
          <div className="flex flex-col-reverse gap-1" key={`${stringAttr}-${index}`}>
            <dt className="text-muted-foreground">{stringAttr}</dt>
            <dd>
              {number.toLocaleString(i18n.language)}
              <div aria-hidden className="mt-1 flex h-16 items-end justify-center border-b">
                <div className="w-8 rounded-t-sm bg-violet-500" style={{ height: `${100 * number / max}%` }} />
              </div>
            </dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
