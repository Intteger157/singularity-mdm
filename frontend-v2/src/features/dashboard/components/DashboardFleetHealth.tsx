import { useTranslation } from 'react-i18next'
import type { DashboardMetrics } from '@/features/dashboard/lib/dashboard-metrics'
import { dashboardTitleClass, statusColor } from '@/features/dashboard/lib/dashboard-styles'
import { cn } from '@/lib/utils'

export function DashboardFleetHealth({ metrics }: { metrics: DashboardMetrics }) {
  const { t, i18n } = useTranslation()
  const { total, fleetHealth } = metrics
  const integer = new Intl.NumberFormat(i18n.language)
  const percent = new Intl.NumberFormat(i18n.language, { style: 'percent', maximumFractionDigits: 1 })
  const gap = fleetHealth.filter(({ count }) => count > 0).length > 1 ? 0.65 : 0

  return (
    <section className="@container flex h-full min-w-0 flex-col gap-3 p-4 @min-[58rem]/overview:p-5">
      <h2 className={dashboardTitleClass}>{t('dashboard.statusTitle')}</h2>
      <div className="flex flex-1 flex-col items-center justify-center gap-3 @min-[18rem]:flex-row @min-[22rem]:gap-4 @md:gap-8">
        <div className="relative grid size-24 shrink-0 place-items-center @min-[20rem]:size-28 @min-[22rem]:size-32 @md:size-36">
          <svg viewBox="0 0 100 100" className="absolute inset-0 size-full -rotate-90" aria-hidden>
            {fleetHealth.map(({ code, count }, index) => {
              if (!count) return null
              const offset = fleetHealth.slice(0, index).reduce((sum, item) => sum + item.count, 0)
              const length = count * 100 / total
              return (
                <circle
                  key={code} cx="50" cy="50" r="44" pathLength="100"
                  fill="none" stroke="currentColor" strokeWidth="9" className={statusColor[code]}
                  strokeDasharray={`${length - Math.min(gap, length / 3)} 100`}
                  strokeDashoffset={-offset * 100 / total}
                />
              )
            })}
          </svg>
          <div className="text-center">
            <div className={cn('font-semibold tracking-tight tabular-nums', total >= 100000 ? 'text-sm @min-[22rem]:text-lg' : 'text-xl @min-[22rem]:text-2xl')}>
              {integer.format(total)}
            </div>
            <div className="text-xs text-muted-foreground">{t('dashboard.fleetTotal')}</div>
          </div>
        </div>
        <dl className="grid w-full max-w-80 min-w-0 grid-cols-[1fr_auto_auto] items-center gap-x-2 gap-y-3 text-xs tabular-nums @min-[22rem]:gap-x-3 @min-[22rem]:text-[0.8125rem] @md:text-sm">
          {fleetHealth.map(({ code, count }) => (
            <div key={code} className="contents">
              <dt className="flex items-center gap-2">
                <span className={cn('size-2 shrink-0 rounded-full bg-current', statusColor[code])} />
                {t(`devices.status.${code}`)}
              </dt>
              <dd className="text-right font-medium">{integer.format(count)}</dd>
              <dd className="text-right text-muted-foreground">{percent.format(count / total)}</dd>
            </div>
          ))}
        </dl>
      </div>
    </section>
  )
}
