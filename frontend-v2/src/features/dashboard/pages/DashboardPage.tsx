import { Link, useNavigate } from '@tanstack/react-router'
import { Monitor, Smartphone } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent } from '@/components/ui/tabs'
import { usePermissions } from '@/features/auth/hooks/use-permissions'
import { DashboardAlerts } from '@/features/dashboard/components/DashboardAlerts'
import { DashboardAppVersionMismatches } from '@/features/dashboard/components/DashboardAppVersionMismatches'
import { DashboardAttentionDevices } from '@/features/dashboard/components/DashboardAttentionDevices'
import { DashboardEnrollmentTrend } from '@/features/dashboard/components/DashboardEnrollmentTrend'
import { DashboardHeader } from '@/features/dashboard/components/DashboardHeader'
import { DashboardOverviewRow } from '@/features/dashboard/components/DashboardOverviewRow'
import { deriveDashboardMetrics } from '@/features/dashboard/lib/dashboard-metrics'
import { dashboardPanelClass } from '@/features/dashboard/lib/dashboard-styles'
import {
  useDashboardAppVersionMismatchesQuery,
  useDashboardAttentionDevicesQuery,
  useDeviceSummaryQuery,
} from '@/features/dashboard/hooks/use-device-summary-query'
import { isPlatform, type Platform } from '@/shared/api/types/platform'
import { ManagementTabs } from '@/shared/components/ManagementTabs'
import { usePeriodicNow } from '@/shared/hooks/use-periodic-now'
import { PageContainer } from '@/shared/layout/page-layout'

export function DashboardPage({ platform: requestedPlatform }: { platform: Platform }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { lockedPlatform, canMutate } = usePermissions()
  const platform = lockedPlatform ?? requestedPlatform
  usePeriodicNow()
  const overview = useDeviceSummaryQuery(platform)
  const attention = useDashboardAttentionDevicesQuery(platform)
  const versions = useDashboardAppVersionMismatchesQuery(platform)
  const busy = overview.isFetching || attention.isFetching || versions.isFetching
  const summary = overview.data?.summary
  const metrics = summary && deriveDashboardMetrics(summary)
  const unavailable = !metrics || metrics.inconsistent || summary?.sources?.[platform] === false
  const limited = overview.data?.limited === true
  const partial = overview.isError || limited || Boolean(overview.data?.warnings.length)
  const empty = metrics?.total === 0 && !unavailable && !partial

  function refresh() {
    void overview.refetch()
    void attention.refetch()
    if (platform === 'windows') void versions.refetch()
  }

  return (
    <PageContainer size="wide">
      <DashboardHeader
        platform={platform}
        dataUpdatedAt={unavailable ? 0 : overview.dataUpdatedAt}
        isFetching={busy} onRefresh={refresh}
      />
      <Tabs value={platform} onValueChange={(next) => {
        if (!lockedPlatform && isPlatform(next)) void navigate({ to: '/dashboard', search: { platform: next } })
      }}>
        {!lockedPlatform && (
          <ManagementTabs
            label={t('dashboard.title')}
            tabs={[
              { value: 'android', label: 'Android', icon: Smartphone },
              { value: 'windows', label: 'Windows', icon: Monitor },
            ]}
          />
        )}
        <TabsContent key={platform} value={platform} className="min-w-0 space-y-4">
          {overview.isLoading ? (
            <div role="status" className="space-y-4 motion-safe:animate-pulse">
              <span className="sr-only">{t('dashboard.loading')}</span>
              <div className="h-52 rounded-xl border bg-card" />
              <div className="h-72 rounded-xl border bg-card" />
            </div>
          ) : empty ? (
            <section className={dashboardPanelClass}>
              <div className="flex flex-col items-center gap-3 px-5 py-12 text-center">
                {platform === 'windows'
                  ? <Monitor className="size-8 text-muted-foreground" />
                  : <Smartphone className="size-8 text-muted-foreground" />}
                <h2 className="font-semibold">{t('dashboard.empty.noDevicesTitle')}</h2>
                {canMutate && <p className="text-muted-foreground">{t('dashboard.empty.noDevicesDescription')}</p>}
                <Button nativeButton={false} variant="outline" render={<Link to="/devices" search={{ platform }} />}>
                  {t('dashboard.alerts.viewDevices')}
                </Button>
              </div>
            </section>
          ) : (
            <>
              {(unavailable || partial) && (
                <div className={dashboardPanelClass}>
                  <DashboardAlerts
                    message={t(unavailable ? 'dashboard.errorDescription'
                      : limited ? 'dashboard.limitedWindows' : 'dashboard.partialData.title')}
                    onRetry={() => void overview.refetch()} busy={overview.isFetching}
                  />
                </div>
              )}
              {!unavailable && metrics && metrics.total > 0 && (
                <DashboardOverviewRow metrics={metrics} platform={platform} limited={limited} />
              )}
              <DashboardAttentionDevices query={attention} platform={platform} />
              {platform === 'windows' && <DashboardAppVersionMismatches query={versions} />}
              {!unavailable && summary && <DashboardEnrollmentTrend monthly={summary.devicesEnrolledMonthly} />}
            </>
          )}
        </TabsContent>
      </Tabs>
    </PageContainer>
  )
}
