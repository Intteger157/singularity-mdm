import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { Badge } from '@/components/ui/badge'
import { DashboardAlerts } from '@/features/dashboard/components/DashboardAlerts'
import type { AppVersionMismatchRow } from '@/features/dashboard/api/summary-api'
import type { useDashboardAppVersionMismatchesQuery } from '@/features/dashboard/hooks/use-device-summary-query'
import { dashboardHeadingClass, dashboardPanelClass, dashboardTitleClass } from '@/features/dashboard/lib/dashboard-styles'
import { ListPagination } from '@/shared/components/ListPagination'
import { ManagementSearch } from '@/shared/components/ManagementSearch'
import { usePaginatedList } from '@/shared/hooks/use-paginated-list'

function matchesVersion(row: AppVersionMismatchRow, query: string) {
  return [row.deviceDisplayName, row.deviceHardwareId, row.profileName, row.appName, row.installedVersion, row.expectedVersion]
    .some((value) => value?.toLowerCase().includes(query))
}

interface MismatchProps {
  query: ReturnType<typeof useDashboardAppVersionMismatchesQuery>
}

export function DashboardAppVersionMismatches({ query }: MismatchProps) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const { items = [], devicesAffected = 0, totalRows = 0 } = query.data ?? {}
  const warning = query.isError || Boolean(query.data?.warnings.length)
  const page = usePaginatedList(items, search, matchesVersion, 5)
  const labels = {
    device: t('dashboard.appVersionDrift.columnDevice'),
    app: t('dashboard.appVersionDrift.columnApp'),
    expected: t('dashboard.appVersionDrift.columnExpected'),
    installed: t('dashboard.appVersionDrift.columnInstalled'),
    drift: t('dashboard.appVersionDrift.columnDrift'),
  }

  return (
    <section className={dashboardPanelClass}>
      <div className={dashboardHeadingClass}>
        <div>
          <h2 className={dashboardTitleClass}>{t('dashboard.appVersionDrift.title')}</h2>
          {devicesAffected > 0 && (
            <p className="mt-1 text-xs text-muted-foreground">
              {t('dashboard.appVersionDrift.devicesAffected', { count: devicesAffected })}
              {totalRows > items.length && ' ' + t('dashboard.appVersionDrift.limited', { count: items.length, total: totalRows })}
            </p>
          )}
        </div>
        {items.length > 0 && (
          <ManagementSearch
            value={search} onChange={setSearch} className="sm:max-w-xs"
            placeholder={t('dashboard.appVersionDrift.search')}
          />
        )}
      </div>
      {warning && (
        <DashboardAlerts
          message={t('dashboard.appVersionDrift.incomplete')}
          busy={query.isFetching} onRetry={() => void query.refetch()}
        />
      )}
      {query.isLoading ? (
        <p role="status" className="border-t p-5 text-muted-foreground">{t('dashboard.loading')}</p>
      ) : page.totalItems > 0 ? (
        <div className="editor-table border-t">
          <table className="text-left text-sm">
            <thead className="border-b bg-muted/40 text-muted-foreground">
              <tr>
                {Object.values(labels).map((label) => (
                  <th scope="col" key={label} className="py-3 font-medium">{label}</th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y">
              {page.pageItems.map((row) => (
                <tr
                  key={`${row.deviceHardwareId}-${row.appId}-${row.expectedVersion}-${row.profileName}`}
                  className="hover:bg-muted/30"
                >
                  <td data-label={labels.device} className="py-3">
                    <Link
                      to="/devices/$deviceNumber"
                      params={{ deviceNumber: row.deviceHardwareId }}
                      search={{ platform: 'windows' }}
                      className="font-medium hover:underline"
                    >
                      {row.deviceDisplayName || row.deviceHardwareId}
                    </Link>
                    {row.profileName && <p className="text-xs text-muted-foreground">{row.profileName}</p>}
                  </td>
                  <td data-label={labels.app}>{row.appName}</td>
                  <td data-label={labels.expected} className="text-muted-foreground tabular-nums">{row.expectedVersion}</td>
                  <td data-label={labels.installed} className="tabular-nums">
                    {row.installedVersion || t('dashboard.appVersionDrift.notInstalled')}
                  </td>
                  <td data-label={labels.drift}>
                    <Badge
                      variant="outline"
                      className={row.direction === 'lower'
                        ? 'border-amber-500/40 text-amber-800 dark:text-amber-400'
                        : 'border-sky-500/40 text-sky-800 dark:text-sky-400'}
                    >
                      {t(row.direction === 'lower' ? 'dashboard.appVersionDrift.driftLower' : 'dashboard.appVersionDrift.driftHigher')}
                    </Badge>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {page.totalPages > 1 && (
            <div className="border-t p-3 [&_div]:flex-wrap">
              <ListPagination
                pageNum={page.pageNum} totalPages={page.totalPages}
                totalItems={page.totalItems} from={page.from} to={page.to}
                onPageChange={page.setPageNum}
              />
            </div>
          )}
        </div>
      ) : (items.length > 0 || !warning) && (
        <p role="status" className="border-t p-6 text-center text-muted-foreground">
          {t(items.length ? 'common.list.noMatches' : 'dashboard.appVersionDrift.emptyTitle')}
        </p>
      )}
    </section>
  )
}
