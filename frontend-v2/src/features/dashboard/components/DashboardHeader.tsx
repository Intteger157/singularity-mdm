import { RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { DashboardQuickActions } from '@/features/dashboard/components/DashboardQuickActions'
import { formatRelativeTimeI18n } from '@/features/dashboard/lib/format-relative-time'
import type { Platform } from '@/shared/api/types/platform'
import { PageHeader } from '@/shared/layout/page-layout'
import { cn } from '@/lib/utils'

interface DashboardHeaderProps {
  platform: Platform
  dataUpdatedAt: number
  isFetching: boolean
  onRefresh: () => void
}

export function DashboardHeader({ platform, dataUpdatedAt, isFetching, onRefresh }: DashboardHeaderProps) {
  const { t, i18n } = useTranslation()

  return (
    <PageHeader
      title={t('dashboard.title')}
      description={t(platform === 'windows' ? 'dashboard.subtitleWindows' : 'dashboard.subtitleAndroid')}
      className="sm:flex-wrap"
    >
      {dataUpdatedAt > 0 && (
        <time
          className="mr-1 text-xs text-muted-foreground max-sm:w-full"
          dateTime={new Date(dataUpdatedAt).toISOString()}
          title={new Date(dataUpdatedAt).toLocaleString(i18n.language)}
        >
          {t('dashboard.header.lastUpdated', { time: formatRelativeTimeI18n(dataUpdatedAt, t, i18n.language) })}
        </time>
      )}
      <Button type="button" variant="outline" disabled={isFetching} onClick={onRefresh}>
        <RefreshCw className={cn(isFetching && 'motion-safe:animate-spin')} />
        {t('dashboard.header.refresh')}
      </Button>
      <DashboardQuickActions platform={platform} />
    </PageHeader>
  )
}
