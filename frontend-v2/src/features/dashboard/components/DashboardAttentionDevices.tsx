import { Link } from '@tanstack/react-router'
import { ChevronRight, Monitor, Smartphone } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { DashboardAlerts } from '@/features/dashboard/components/DashboardAlerts'
import { deviceDisplayName } from '@/features/dashboard/lib/dashboard-attention'
import { formatRelativeTimeI18n } from '@/features/dashboard/lib/format-relative-time'
import {
  dashboardHeadingClass,
  dashboardPanelClass,
  dashboardTitleClass,
  statusColor,
} from '@/features/dashboard/lib/dashboard-styles'
import type { useDashboardAttentionDevicesQuery } from '@/features/dashboard/hooks/use-device-summary-query'
import type { Platform } from '@/shared/api/types/platform'
import { cn } from '@/lib/utils'

interface AttentionProps {
  platform: Platform
  query: ReturnType<typeof useDashboardAttentionDevicesQuery>
}

export function DashboardAttentionDevices({ platform, query }: AttentionProps) {
  const { t, i18n } = useTranslation()
  const devices = query.data?.devices ?? []
  const warning = query.isError || Boolean(query.data?.warnings.length)
  const Icon = platform === 'windows' ? Monitor : Smartphone

  return (
    <section className={dashboardPanelClass}>
      <div className={dashboardHeadingClass}>
        <h2 className={dashboardTitleClass}>{t('dashboard.attention.title')}</h2>
        <Button
          variant="outline" size="sm" nativeButton={false}
          render={<Link to="/devices" search={{ platform }} />}
        >
          {t('dashboard.attention.viewAll')}
          <ChevronRight />
        </Button>
      </div>
      {warning && (
        <DashboardAlerts
          message={t('dashboard.attention.incomplete')}
          busy={query.isFetching} onRetry={() => void query.refetch()}
        />
      )}
      {query.isLoading ? (
        <p role="status" className="border-t p-5 text-muted-foreground">{t('dashboard.loading')}</p>
      ) : devices.length ? (
        <div className="editor-table border-t">
          <table className="text-left text-sm">
            <thead className="border-b bg-muted/40 text-muted-foreground">
              <tr>
                <th scope="col" className="py-3 font-medium">{t('dashboard.attention.columnDevice')}</th>
                <th scope="col" className="font-medium">{t('devices.columns.configuration')}</th>
                <th scope="col" className="font-medium">{t('dashboard.attention.columnStatus')}</th>
                <th scope="col" className="text-right font-medium">{t('dashboard.lastContact')}</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {devices.map(({ device, lastSeenMs, status }) => {
                const name = deviceDisplayName(device)
                return (
                  <tr key={device.number} className="hover:bg-muted/30">
                    <td data-label={t('dashboard.attention.columnDevice')} className="py-3">
                      <Link
                        to="/devices/$deviceNumber" params={{ deviceNumber: device.number }}
                        search={{ platform }} title={device.number}
                        className="inline-flex items-center gap-2 font-medium hover:underline"
                      >
                        <Icon className="size-4 shrink-0 text-muted-foreground" />
                        <span className="min-w-0">
                          {name}
                          {name !== device.number && (
                            <span className="ml-2 inline-block max-w-full text-xs font-normal text-muted-foreground">
                              {device.number}
                            </span>
                          )}
                        </span>
                      </Link>
                    </td>
                    <td data-label={t('devices.columns.configuration')} className="text-muted-foreground">
                      {device.configurationName || '—'}
                    </td>
                    <td data-label={t('dashboard.attention.columnStatus')}>
                      <span className="inline-flex items-center gap-2 text-xs">
                        <span className={cn('size-2 shrink-0 rounded-full bg-current', statusColor[status])} />
                        {t(`devices.status.${status}`)}
                      </span>
                    </td>
                    <td data-label={t('dashboard.lastContact')} className="text-right text-muted-foreground tabular-nums">
                      {lastSeenMs ? (
                        <time dateTime={new Date(lastSeenMs).toISOString()} title={new Date(lastSeenMs).toLocaleString(i18n.language)}>
                          {formatRelativeTimeI18n(lastSeenMs, t, i18n.language)}
                        </time>
                      ) : '—'}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      ) : !warning && (
        <p className="border-t px-4 py-6 text-center text-muted-foreground">{t('dashboard.attention.emptyTitle')}</p>
      )}
    </section>
  )
}
