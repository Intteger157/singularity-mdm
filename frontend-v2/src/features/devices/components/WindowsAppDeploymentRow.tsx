import { useTranslation } from 'react-i18next'
import { Badge } from '@/components/ui/badge'
import type { DeviceAppStatusItem } from '@/features/windows/applications/types/software-app'
import {
  appDeploymentStatusBadgeClassName,
  appDeploymentStatusBadgeVariant,
  deploymentSummary,
} from '@/features/windows/applications/utils/app-deployment-status'

export function WindowsAppDeploymentRow({ item }: { item: DeviceAppStatusItem }) {
  const { t } = useTranslation()
  const { showAttempt } = deploymentSummary(item)
  const { inventoryStatus, installedVersion, appVersion, status } = item
  const attempt = t(`deviceDetail.appDeployments.status.${status}`)
  const lastAttempt = t('deviceDetail.appDeployments.lastAttempt', { status: attempt })
  const showTarget = appVersion && inventoryStatus !== 'current'

  return (
    <div className="flex min-w-0 flex-wrap items-center justify-between gap-x-3 gap-y-1.5">
      <div className="min-w-0 flex-1 basis-36">
        <p className="text-sm font-medium leading-tight [overflow-wrap:anywhere]">{item.appName}</p>
        {(installedVersion || showTarget) && (
          <p className="mt-1 flex flex-wrap gap-x-3 text-xs text-muted-foreground [overflow-wrap:anywhere]">
            {installedVersion && <span>{t('deviceDetail.appDeployments.onDevice', { version: installedVersion })}</span>}
            {showTarget && <span>{t('deviceDetail.appDeployments.assigned', { version: appVersion })}</span>}
          </p>
        )}
      </div>
      <div className="flex max-w-full flex-wrap gap-1.5" title={lastAttempt}>
        {inventoryStatus && (
          <Badge
            variant="outline"
            className={appDeploymentStatusBadgeClassName(inventoryStatus === 'older' ? 'Pending' : 'Success')}
          >
            {t(`deviceDetail.appDeployments.inventory.${inventoryStatus}`)}
          </Badge>
        )}
        {showAttempt ? (
          <Badge
            variant={appDeploymentStatusBadgeVariant(status)}
            className={appDeploymentStatusBadgeClassName(status)}
          >
            {attempt}
          </Badge>
        ) : <span className="sr-only">{lastAttempt}</span>}
      </div>
    </div>
  )
}
