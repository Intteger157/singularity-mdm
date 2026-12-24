import { DeviceTableSearch } from '@/features/devices/components/DeviceTableSearch'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useQueryClient } from '@tanstack/react-query'
import { Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { useDeviceDetailCommandToast } from '@/features/devices/context/device-detail-command-toast-context'
import { getPendingUninstalls } from '@/features/devices/utils/pending-uninstalls'
import { queueWindowsDeviceCommand, type DeviceCommandLogListResponse } from '@/features/windows/api/windows-api'
import { useWindowsDeviceCommandLogsQuery } from '@/features/windows/hooks/use-windows-device-command-logs-query'
import { windowsDeviceDetailQueryKeys } from '@/features/windows/hooks/windows-device-detail-query-keys'
import type { InstalledSoftware } from '@/shared/api/types/device-detail'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { OVERVIEW_FLAT_CARD_CLASS } from '@/features/devices/components/overview-card-styles'
import { usePermissions } from '@/features/auth/hooks/use-permissions'
import { cn } from '@/lib/utils'

interface WindowsDeviceInstalledSoftwareTabProps {
  hardwareId: string
  software: InstalledSoftware[]
}

export function WindowsDeviceInstalledSoftwareTab({
  hardwareId,
  software,
}: WindowsDeviceInstalledSoftwareTabProps) {
  const { t } = useTranslation()
  const [query, setQuery] = useState('')
  const { canUsePrivilegedTools } = usePermissions()
  const { trackActionLogCommand } = useDeviceDetailCommandToast()
  const queryClient = useQueryClient()
  const { data: logs } = useWindowsDeviceCommandLogsQuery(hardwareId)
  const isUninstallPending = getPendingUninstalls(logs?.items ?? [])
  const [isQueueing, setIsQueueing] = useState(false)

  const search = query.trim().toLowerCase()
  const visible = software.filter((item) =>
    !search || [item.name, item.version, item.publisher].some((value) => value?.toLowerCase().includes(search)),
  )
  const handleUninstall = async (app: InstalledSoftware) => {
    const uninstallString = app.uninstallString?.trim() ?? ''
    if (!uninstallString) {
      toast.error(t('deviceDetail.software.uninstallUnavailable'))
      return
    }

    try {
      setIsQueueing(true)
      const response = await queueWindowsDeviceCommand(hardwareId, 'UninstallApp', JSON.stringify({
        appName: app.name,
        appVersion: app.version,
        uninstallString,
      }))
      queryClient.setQueryData<DeviceCommandLogListResponse>(
        windowsDeviceDetailQueryKeys.commandLogs(hardwareId),
        (current) => ({
          items: [{
            ...response,
            status: 'Pending',
            createdAt: new Date().toISOString(),
          }, ...(current?.items ?? []).filter((log) => log.id !== response.id)],
          totalItemsCount: (current?.totalItemsCount ?? 0) + 1,
        }),
      )
      trackActionLogCommand(hardwareId, response.id)
    } catch {
      toast.error(t('deviceDetail.software.uninstallFailed'))
    } finally {
      setIsQueueing(false)
    }
  }

  return (
    <>
      <Card className={cn('w-full overflow-hidden py-0', OVERVIEW_FLAT_CARD_CLASS)}>
        <CardContent className="editor-table p-0">
          <DeviceTableSearch
            query={query} onChange={setQuery}
            placeholder={t('deviceDetail.software.search')} count={visible.length}
          />
          <table className="w-full min-w-full text-left text-sm">
            <thead className="border-b bg-muted/40 text-muted-foreground">
                <tr className="text-muted-foreground">
                  <th className="px-4 py-2.5 font-medium">{t('deviceDetail.software.name')}</th>
                  <th className="px-4 py-2.5 font-medium">{t('deviceDetail.software.version')}</th>
                  <th className="px-4 py-2.5 font-medium">{t('deviceDetail.software.publisher')}</th>
                  <th className="px-4 py-2.5 font-medium">{t('deviceDetail.software.installed')}</th>
                  {canUsePrivilegedTools && (
                    <th className="px-4 py-2.5 font-medium">{t('deviceDetail.software.actions')}</th>
                  )}
                </tr>
              </thead>
              <tbody>
                {visible.map((app) => {
                  const canUninstall = Boolean(app.uninstallString?.trim())
                  const pending = isUninstallPending(app)
                  return (
                    <tr key={`${app.name}-${app.version}-${app.publisher}`} className="border-b last:border-0">
                      <td data-label={t('deviceDetail.software.name')} className="px-4 py-2.5 font-medium">{app.name}</td>
                      <td data-label={t('deviceDetail.software.version')} className="px-4 py-2.5 font-mono text-xs">{app.version}</td>
                      <td data-label={t('deviceDetail.software.publisher')} className="px-4 py-2.5 text-muted-foreground">{app.publisher}</td>
                      <td data-label={t('deviceDetail.software.installed')} className="px-4 py-2.5 whitespace-nowrap">{app.installDate}</td>
                      {canUsePrivilegedTools && (
                        <td data-label={t('deviceDetail.software.actions')} className="px-4 py-2.5">
                          {pending && <Badge variant="outline">{t('deviceDetail.actionLogs.statusLabels.waitingForResult')}</Badge>}
                          <Button
                            type="button"
                            size="icon-sm"
                            variant="ghost"
                            disabled={!canUninstall || isQueueing || pending}
                            title={
                              canUninstall
                                ? t('deviceDetail.software.uninstall')
                                : t('deviceDetail.software.uninstallUnavailable')
                            }
                            className={cn(
                              'text-muted-foreground hover:text-destructive',
                              !canUninstall && 'opacity-40',
                            )}
                            onClick={() => void handleUninstall(app)}
                          >
                            <Trash2 className="size-4" />
                            <span className="sr-only">{t('deviceDetail.software.uninstall')}</span>
                          </Button>
                        </td>
                      )}
                    </tr>
                  )
                })}
                {visible.length === 0 ? (
                  <tr>
                    <td
                      colSpan={canUsePrivilegedTools ? 5 : 4}
                      className="px-4 py-8 text-center text-muted-foreground"
                    >
                      {t(search ? 'common.list.noMatches' : 'deviceDetail.software.empty')}
                    </td>
                  </tr>
                ) : null}
              </tbody>
          </table>
        </CardContent>
      </Card>

    </>
  )
}
