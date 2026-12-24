import { DeviceTableSearch } from '@/features/devices/components/DeviceTableSearch'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Download, Eye } from 'lucide-react'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { OVERVIEW_FLAT_CARD_CLASS } from '@/features/devices/components/overview-card-styles'
import { BoolField } from '@/shared/components/BoolField'
import { useWindowsDeviceCommandLogsQuery } from '@/features/windows/hooks/use-windows-device-command-logs-query'
import type { DeviceCommandLogEntry } from '@/features/windows/api/windows-api'
import { formatDeviceTimestamp } from '@/features/devices/utils/device-detail-formatters'
import { cn } from '@/lib/utils'

const BACKGROUND_LOG_COMMANDS = new Set(['PolicyEnforcement', 'AppInstall', 'FileDeployment'])
const UNINSTALL_COMMANDS = new Set(['UninstallApp', 'UninstallAppWithSHA256'])

const COMMAND_STATUS_LABELS: Record<DeviceCommandLogEntry['status'], string> = {
  Pending: 'waitingForResult',
  Success: 'completed',
  Failed: 'failed',
  Canceled: 'canceled',
  Downloading: 'downloading',
  Installing: 'installing',
  AppCheck: 'checkingApp',
  AppDownload: 'downloading',
  AppUnblock: 'unblockingApp',
  AppInstall: 'installing',
  AppResult: 'appResult',
}

interface WindowsDeviceActionLogsTabProps {
  hardwareId: string
}

function statusBadgeVariant(status: DeviceCommandLogEntry['status']) {
  switch (status) {
    case 'Success':
      return 'default'
    case 'Failed':
      return 'destructive'
    case 'Downloading':
    case 'Installing':
    case 'AppDownload':
    case 'AppInstall':
      return 'secondary'
    case 'AppCheck':
    case 'AppUnblock':
    case 'AppResult':
      return 'outline'
    default:
      return 'outline'
  }
}

function statusBadgeClassName(status: DeviceCommandLogEntry['status']) {
  switch (status) {
    case 'Pending':
      return 'border-amber-500/40 bg-amber-500/10 text-amber-700 dark:text-amber-300'
    case 'Success':
      return 'border-emerald-500/40 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
    case 'Downloading':
    case 'Installing':
    case 'AppDownload':
    case 'AppInstall':
      return 'border-sky-500/40 bg-sky-500/10 text-sky-700 dark:text-sky-300'
    case 'AppCheck':
    case 'AppUnblock':
      return 'border-violet-500/40 bg-violet-500/10 text-violet-700 dark:text-violet-300'
    case 'Failed':
      return ''
    default:
      return ''
  }
}

function truncatePayload(payload: string, maxLen = 120): string {
  const trimmed = payload.trim()
  if (trimmed.length <= maxLen) {
    return trimmed
  }
  return `${trimmed.slice(0, maxLen)}…`
}

function formatLogPayload(entry: DeviceCommandLogEntry): string {
  if (entry.commandName === 'FileDeployment') {
    try {
      const parsed = JSON.parse(entry.payload) as { fileName?: string; fileId?: number }
      if (parsed.fileName) {
        return parsed.fileName
      }
      if (parsed.fileId != null) {
        return `fileId=${parsed.fileId}`
      }
    } catch {
      // fall through
    }
  }

  if (entry.commandName === 'AppInstall' || UNINSTALL_COMMANDS.has(entry.commandName)) {
    try {
      const parsed = JSON.parse(entry.payload) as { appName?: string; appId?: number }
      if (parsed.appName) {
        return parsed.appName
      }
      if (entry.commandName === 'AppInstall' && parsed.appId != null) {
        return `appId=${parsed.appId}`
      }
    } catch {
      // fall through
    }
  }

  return truncatePayload(entry.payload)
}

function formatLogCommandName(entry: DeviceCommandLogEntry, t: (key: string) => string): string {
  switch (entry.commandName) {
    case 'AppInstall':
      return t('deviceDetail.actionLogs.appInstall')
    case 'UninstallApp':
    case 'UninstallAppWithSHA256':
      return t('deviceDetail.actionLogs.uninstallApp')
    case 'PolicyEnforcement':
      return t('deviceDetail.actionLogs.policyEnforcement')
    case 'FileDeployment':
      return t('deviceDetail.actionLogs.fileDeployment')
    case 'lock':
      return t('deviceDetail.actionLogs.lock')
    case 'restart':
      return t('deviceDetail.actionLogs.restart')
    case 'sync':
      return t('deviceDetail.actionLogs.sync')
    case 'apply_configuration':
      return t('deviceDetail.actionLogs.applyConfiguration')
    case 'manage_local_group':
      return t('deviceDetail.actionLogs.manageLocalGroup')
    case 'powershell':
      return t('deviceDetail.actionLogs.powershell')
    case 'bitlocker_enable':
      return t('deviceDetail.actionLogs.bitlockerEnable')
    case 'install':
      return t('deviceDetail.actionLogs.install')
    case 'get_services':
      return t('deviceDetail.actionLogs.getServices')
    case 'restart_service':
      return t('deviceDetail.actionLogs.restartService')
    default:
      return entry.commandName
  }
}

function failureSummary(entry: DeviceCommandLogEntry, t: (key: string) => string): string | undefined {
  if (entry.status !== 'Failed' || !entry.output) return

  const output = entry.output.trim()
  if (output === 'Command expired') {
    return t('deviceDetail.actionLogs.commandExpired')
  }
  if (!UNINSTALL_COMMANDS.has(entry.commandName)) return

  if (output.startsWith('Uninstaller is unsigned:')) {
    return t('deviceDetail.actionLogs.uninstallerUnsigned')
  }
  if (output.startsWith('Uninstaller SHA-256 approval rejected:')) {
    return t(output.endsWith('uninstaller SHA-256 mismatch')
      ? 'deviceDetail.actionLogs.uninstallerDigestMismatch'
      : 'deviceDetail.actionLogs.uninstallerApprovalRejected')
  }

  if (/^(Uninstaller verification failed:|installer verification failed:)/.test(output)) {
    return t('deviceDetail.actionLogs.uninstallerVerificationFailed')
  }
  if (output === 'No matching machine-wide uninstall registration') {
    return t('deviceDetail.actionLogs.uninstallRegistrationMissing')
  }
  if (output.startsWith('Uninstall not confirmed:')) {
    return t('deviceDetail.actionLogs.uninstallNotConfirmed')
  }
  if (/^Uninstaller failed:/m.test(output)) {
    return t('deviceDetail.actionLogs.uninstallerExecutionFailed')
  }
}

function downloadBatteryReportHtml(output: string) {
  const blob = new Blob([output], { type: 'text/html' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = 'battery_report.html'
  link.click()
  URL.revokeObjectURL(url)
}

export function WindowsDeviceActionLogsTab({ hardwareId }: WindowsDeviceActionLogsTabProps) {
  const { t, i18n } = useTranslation()
  const [query, setQuery] = useState('')
  const [selectedOutput, setSelectedOutput] = useState<DeviceCommandLogEntry | null>(null)
  const [showBackgroundLogs, setShowBackgroundLogs] = useState(false)
  const { data, isLoading, isError, error } = useWindowsDeviceCommandLogsQuery(hardwareId)
  const logs = (data?.items ?? []).filter((entry) =>
    showBackgroundLogs ? true : !BACKGROUND_LOG_COMMANDS.has(entry.commandName),
  )
  const search = query.trim().toLowerCase()
  const visible = logs.filter((item) =>
    !search || [formatLogCommandName(item, t), item.commandName, item.status].some((value) => value?.toLowerCase().includes(search)),
  )
  const selectedSummary = selectedOutput && failureSummary(selectedOutput, t)

  if (isLoading) {
    return (
      <Card className={OVERVIEW_FLAT_CARD_CLASS}>
        <CardContent className="space-y-3 p-4">
          <Skeleton className="h-8 w-full" />
          <Skeleton className="h-8 w-full" />
          <Skeleton className="h-8 w-full" />
        </CardContent>
      </Card>
    )
  }

  if (isError) {
    return (
      <Card className={OVERVIEW_FLAT_CARD_CLASS}>
        <CardContent className="p-4 text-sm text-destructive">
          {error instanceof Error ? error.message : t('deviceDetail.actionLogs.loadFailed')}
        </CardContent>
      </Card>
    )
  }

  return (
    <>
      <div className="mb-3">
        <BoolField
          id={`${hardwareId}-show-background-logs`}
          label={t('deviceDetail.actionLogs.showBackgroundLogs')}
          checked={showBackgroundLogs}
          onCheckedChange={setShowBackgroundLogs}
        />
      </div>
      <Card className={cn('w-full overflow-hidden py-0', OVERVIEW_FLAT_CARD_CLASS)}>
        <CardContent className="editor-table p-0">
          <DeviceTableSearch
            query={query} onChange={setQuery}
            placeholder={t('deviceDetail.actionLogs.search')} count={visible.length}
          />
          <table className="w-full text-left text-sm">
            <thead className="border-b bg-muted/40 text-muted-foreground">
                <tr className="text-muted-foreground">
                  <th className="px-4 py-2.5 font-medium">{t('deviceDetail.actionLogs.date')}</th>
                  <th className="px-4 py-2.5 font-medium">{t('deviceDetail.actionLogs.command')}</th>
                  <th className="px-4 py-2.5 font-medium">{t('deviceDetail.actionLogs.payload')}</th>
                  <th className="px-4 py-2.5 font-medium">{t('deviceDetail.actionLogs.status')}</th>
                  <th className="px-4 py-2.5 font-medium">{t('deviceDetail.actionLogs.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {visible.map((entry) => {
                  const statusLabel = COMMAND_STATUS_LABELS[entry.status]
                  const summary = failureSummary(entry, t)
                  return (
                    <tr key={entry.id} className="border-b last:border-0">
                      <td data-label={t('deviceDetail.actionLogs.date')} className="px-4 py-2.5 whitespace-nowrap">
                        {formatDeviceTimestamp(Date.parse(entry.createdAt), i18n.language)}
                      </td>
                      <td data-label={t('deviceDetail.actionLogs.command')} className="px-4 py-2.5 font-medium">{formatLogCommandName(entry, t)}</td>
                      <td data-label={t('deviceDetail.actionLogs.payload')}
                        className="max-w-xs px-4 py-2.5 font-mono text-xs truncate"
                        title={entry.payload}
                      >
                        {formatLogPayload(entry)}
                      </td>
                      <td data-label={t('deviceDetail.actionLogs.status')} className="px-4 py-2.5">
                        <Badge
                          variant={statusBadgeVariant(entry.status)}
                          className={cn(statusBadgeClassName(entry.status))}
                        >
                          {statusLabel ? t(`deviceDetail.actionLogs.statusLabels.${statusLabel}`) : entry.status}
                        </Badge>
                        {summary && <p className="mt-1 text-xs text-muted-foreground">{summary}</p>}
                      </td>
                      <td data-label={t('deviceDetail.actionLogs.actions')} className="px-4 py-2.5">
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={!entry.output?.trim()}
                          onClick={() => setSelectedOutput(entry)}
                        >
                          <Eye className="mr-1.5 size-3.5" />
                          {t('deviceDetail.actionLogs.viewOutput')}
                        </Button>
                      </td>
                    </tr>
                  )
                })}
                {visible.length === 0 ? (
                  <tr>
                    <td colSpan={5} className="px-4 py-8 text-center text-muted-foreground">
                      {t(search ? 'common.list.noMatches' : 'deviceDetail.actionLogs.empty')}
                    </td>
                  </tr>
                ) : null}
              </tbody>
            </table>
        </CardContent>
      </Card>

      <Dialog open={selectedOutput != null} onOpenChange={(open) => !open && setSelectedOutput(null)}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] overflow-y-auto wrap-anywhere sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>{t('deviceDetail.actionLogs.outputTitle')}</DialogTitle>
          </DialogHeader>
          {selectedSummary && <p className="text-sm">{selectedSummary}</p>}
          <pre className="max-h-96 overflow-auto rounded-md bg-muted p-4 text-xs font-mono whitespace-pre-wrap">
            {selectedOutput?.commandName === 'battery_report' && selectedOutput.output?.trim()
              ? t('deviceDetail.actionLogs.batteryReportReady')
              : selectedOutput?.output?.trim() || t('deviceDetail.actionLogs.noOutput')}
          </pre>
          {selectedOutput?.commandName === 'battery_report' && selectedOutput.output?.trim() ? (
            <DialogFooter>
              <Button
                type="button"
                onClick={() => downloadBatteryReportHtml(selectedOutput.output ?? '')}
              >
                <Download className="mr-1.5 size-3.5" />
                {t('deviceDetail.actionLogs.downloadBatteryReport')}
              </Button>
            </DialogFooter>
          ) : null}
        </DialogContent>
      </Dialog>
    </>
  )
}
