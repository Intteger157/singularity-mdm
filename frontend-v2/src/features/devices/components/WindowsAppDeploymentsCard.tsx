import { Package } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useDeviceAppStatusesQuery } from '@/features/windows/applications/hooks/use-windows-software-apps'
import {
  deploymentSummary,
  isAppDeploymentInProgress,
} from '@/features/windows/applications/utils/app-deployment-status'
import { WindowsAppDeploymentRow } from './WindowsAppDeploymentRow'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'
import {
  OVERVIEW_CARD_CONTENT_CLASS,
  OVERVIEW_CARD_HEADER_CLASS,
  OVERVIEW_FLAT_CARD_CLASS,
} from '@/features/devices/components/overview-card-styles'

interface WindowsAppDeploymentsCardProps {
  hardwareId: string
  className?: string
}

export function WindowsAppDeploymentsCard({ hardwareId, className }: WindowsAppDeploymentsCardProps) {
  const { t } = useTranslation()
  const { data, isLoading, isError } = useDeviceAppStatusesQuery(hardwareId)
  const items = data?.items ?? []
  const installedCount = items.filter((item) => deploymentSummary(item).installed).length

  if (isLoading) {
    return (
      <Card className={cn(OVERVIEW_FLAT_CARD_CLASS, 'overflow-visible', className)}>
        <CardHeader className={OVERVIEW_CARD_HEADER_CLASS}>
          <Skeleton className="h-3 w-28" />
          <Skeleton className="size-4 rounded-full" />
        </CardHeader>
        <CardContent className={OVERVIEW_CARD_CONTENT_CLASS}>
          <Skeleton className="h-12 w-full" />
        </CardContent>
      </Card>
    )
  }

  if (isError || items.length === 0) {
    return null
  }

  const queued = items.filter((item) => isAppDeploymentInProgress(item.status)).length

  return (
    <Card className={cn(OVERVIEW_FLAT_CARD_CLASS, 'overflow-visible', className)}>
      <CardHeader className={OVERVIEW_CARD_HEADER_CLASS}>
        <div className="min-w-0 space-y-0.5">
          <CardTitle className="text-xs font-medium text-muted-foreground">
            {t('deviceDetail.appDeployments.title')}
          </CardTitle>
          <p className="text-[11px] leading-tight text-muted-foreground">
            {t('deviceDetail.appDeployments.progress', { count: installedCount, total: items.length })}
            {queued > 0 && <> · {t('deviceDetail.appDeployments.active', { count: queued })}</>}
          </p>
        </div>
        <Package className="size-4 shrink-0 text-muted-foreground/70" />
      </CardHeader>
      <CardContent className={cn(OVERVIEW_CARD_CONTENT_CLASS, 'divide-y divide-border')}>
        {items.map((item) => (
          <div key={item.appId} className="py-2.5 first:pt-0 last:pb-0">
            <WindowsAppDeploymentRow item={item} />
          </div>
        ))}
      </CardContent>
    </Card>
  )
}
