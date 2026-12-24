import { AlertTriangle } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'

interface DashboardAlertsProps {
  message: string
  onRetry: () => void
  busy: boolean
}

export function DashboardAlerts({ message, onRetry, busy }: DashboardAlertsProps) {
  const { t } = useTranslation()

  return (
    <div role="alert" className="flex flex-wrap items-center gap-3 bg-amber-500/5 px-4 py-3 text-sm">
      <AlertTriangle className="size-4 shrink-0 text-amber-600 dark:text-amber-400" />
      <p className="min-w-36 flex-1">{message}</p>
      <Button type="button" variant="outline" size="sm" disabled={busy} onClick={onRetry}>
        {t('common.retry')}
      </Button>
    </div>
  )
}
