import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { Battery, Files, Package, Pencil, QrCode, RefreshCw, ShieldCheck, Trash2 } from 'lucide-react'
import {
  getConfigurationName,
  getConfigurationQrCodeKey,
} from '@/features/devices/api/devices-api'
import {
  DeviceActionsMenu,
  type DeviceActionsMenuAction,
} from '@/features/devices/components/DeviceActionsMenu'
import {
  getDeviceFilesIndicator,
  getDeviceInstallIndicator,
  getDevicePermissionIndicator,
  resolveDeviceConfiguration,
  type DeviceStatusIndicator,
} from '@/features/devices/utils/device-list-status'
import {
  resolveDeviceOnlineStatusCode,
  type DeviceOnlineStatusCode,
} from '@/features/devices/utils/device-online-status'
import { formatWindowsOsLabel } from '@/features/devices/utils/format-windows-os'
import { useWindowsDeviceListSyncToasts } from '@/features/devices/hooks/use-windows-device-list-sync-toasts'
import type { AndroidDeviceColumn } from '@/features/devices/lib/android-device-columns'
import { usePeriodicNow } from '@/shared/hooks/use-periodic-now'
import { useWindowsDeviceCommandMutation } from '@/features/windows/hooks/use-windows-device-command'
import { useAuthStore } from '@/features/auth/store/auth-store'
import { usePermissions } from '@/features/auth/hooks/use-permissions'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import type { DeviceListView, DeviceView } from '@/shared/api/types/device'
import type { Platform } from '@/shared/api/types/platform'
import { formatDeviceListTime } from '@/features/devices/utils/device-detail-formatters'
import { cn } from '@/lib/utils'

const STATUS_COLORS: Record<string, string> = {
  green: 'bg-emerald-500',
  red: 'bg-red-500',
  yellow: 'bg-amber-400',
  brown: 'bg-orange-700',
  grey: 'bg-slate-400',
}

const INDICATOR_COLORS: Record<DeviceStatusIndicator, string> = {
  green: 'bg-emerald-500',
  yellow: 'bg-amber-400',
  red: 'bg-red-500',
  grey: 'bg-slate-400',
}

function formatBitLockerStatus(status: DeviceView['bitlockerStatus'], t: (key: string) => string): string {
  switch (status) {
    case 'on':
      return t('deviceDetail.encrypted')
    case 'off':
      return t('deviceDetail.notEncrypted')
    case 'partial':
      return t('deviceDetail.partiallyEncrypted')
    default:
      return t('deviceDetail.encryptionUnknown')
  }
}

interface DeviceTableProps {
  data: DeviceListView
  platform: Platform
  isLoading?: boolean
  searchQuery?: string
  hiddenAndroidColumns?: readonly AndroidDeviceColumn[]
  onEditDevice?: (device: DeviceView) => void
  onQrDevice?: (device: DeviceView) => void
  onDeleteDevice?: (device: DeviceView) => void
  onMenuAction?: (action: DeviceActionsMenuAction, device: DeviceView) => void
}

export function DeviceTable({
  data,
  platform,
  isLoading,
  searchQuery,
  hiddenAndroidColumns = [],
  onEditDevice,
  onQrDevice,
  onDeleteDevice,
  onMenuAction,
}: DeviceTableProps) {
  const { t } = useTranslation()
  const now = usePeriodicNow()
  const devices = data.devices.items
  const windowsSyncToasts = useWindowsDeviceListSyncToasts(platform === 'windows' ? devices : [])
  // An Observer has nothing to put in this column: every control it holds queues
  // a command or deletes a record.
  const { canMutate } = usePermissions()
  const showAndroidActions = platform === 'android' && onEditDevice != null && canMutate
  const showWindowsActions = platform === 'windows' && canMutate

  if (isLoading && devices.length === 0) {
    return (
      <div className="px-4 py-8 text-center wrap-anywhere text-sm text-muted-foreground">
        {t('devices.loading')}
      </div>
    )
  }

  if (!isLoading && devices.length === 0) {
    const trimmedQuery = searchQuery?.trim()
    return (
      <div className="px-4 py-8 text-center wrap-anywhere text-sm text-muted-foreground">
        {trimmedQuery
          ? t('devices.emptySearch', { query: trimmedQuery })
          : t('devices.empty')}
      </div>
    )
  }

  if (platform === 'windows') {
    return (
      <div className="editor-table device-list">
        <table className="text-left text-sm">
          <thead className="border-b bg-muted/40 text-xs text-muted-foreground">
            <tr>
              <th className="px-2 py-3 font-medium">{t('devices.columns.status')}</th>
              <th className="px-2 py-3 font-medium">{t('devices.columns.hostname')}</th>
              <th className="px-2 py-3 font-medium">{t('devices.columns.description')}</th>
              <th className="px-2 py-3 font-medium">{t('devices.columns.configuration')}</th>
              <th className="px-2 py-3 font-medium">{t('devices.columns.os')}</th>
              <th className="px-2 py-3 font-medium">{t('devices.columns.bitlocker')}</th>
              <th className="px-2 py-3 font-medium">{t('devices.columns.currentUser')}</th>
              <th className="px-2 py-3 font-medium">{t('devices.columns.lastUpdate')}</th>
              {showWindowsActions && (
                <th className="px-2 py-3 text-right font-medium">{t('devices.columns.actions')}</th>
              )}
            </tr>
          </thead>
          <tbody>
            {devices.map((device) => (
              <WindowsDeviceRow
                key={device.id}
                device={device}
                now={now}
                showActions={showWindowsActions}
                onDeleteDevice={onDeleteDevice}
                onSyncStart={windowsSyncToasts.startSync}
                onSyncFail={windowsSyncToasts.failSync}
              />
            ))}
          </tbody>
        </table>
      </div>
    )
  }

  return (
    <div className="editor-table device-list">
      <table className="text-left text-sm">
        <thead className="border-b bg-muted/40 text-xs text-muted-foreground">
          <tr>
            <th className="px-2 py-3 font-medium">{t('devices.columns.status')}</th>
            {!hiddenAndroidColumns.includes('date') && (
              <th className="px-2 py-3 font-medium">{t('devices.columns.date')}</th>
            )}
            <th className="px-2 py-3 font-medium">{t('devices.columns.number')}</th>
            {!hiddenAndroidColumns.includes('model') && (
              <th className="px-2 py-3 font-medium">{t('devices.columns.model')}</th>
            )}
            {!hiddenAndroidColumns.includes('permissions') && (
              <th className="w-px text-center font-medium" title={t('devices.columns.permissions')}>
                <ShieldCheck aria-hidden className="mx-auto size-4 @6xl:hidden" />
                <span className="@max-6xl:sr-only">{t('devices.columns.permissions')}</span>
              </th>
            )}
            {!hiddenAndroidColumns.includes('installations') && (
              <th className="w-px text-center font-medium" title={t('devices.columns.installations')}>
                <Package aria-hidden className="mx-auto size-4 @6xl:hidden" />
                <span className="@max-6xl:sr-only">{t('devices.columns.installations')}</span>
              </th>
            )}
            {!hiddenAndroidColumns.includes('files') && (
              <th className="w-px text-center font-medium" title={t('devices.columns.files')}>
                <Files aria-hidden className="mx-auto size-4 @6xl:hidden" />
                <span className="@max-6xl:sr-only">{t('devices.columns.files')}</span>
              </th>
            )}
            {!hiddenAndroidColumns.includes('configuration') && (
              <th className="px-2 py-3 font-medium">{t('devices.columns.configuration')}</th>
            )}
            {!hiddenAndroidColumns.includes('battery') && (
              <th className="w-px text-center font-medium" title={t('devices.columns.battery')}>
                <Battery aria-hidden className="mx-auto size-4 @6xl:hidden" />
                <span className="@max-6xl:sr-only">{t('devices.columns.battery')}</span>
              </th>
            )}
            {!hiddenAndroidColumns.includes('androidVersion') && (
              <th className="px-2 py-3 font-medium">{t('devices.columns.androidVersion')}</th>
            )}
            {!hiddenAndroidColumns.includes('publicIp') && (
              <th className="px-2 py-3 font-medium">{t('devices.columns.publicIp')}</th>
            )}
            {showAndroidActions && (
              <th className="px-2 py-3 font-medium text-right">{t('devices.columns.actions')}</th>
            )}
          </tr>
        </thead>
        <tbody>
          {devices.map((device) => (
            <AndroidDeviceRow
              key={device.id}
              device={device}
              configurations={data.configurations}
              showActions={showAndroidActions}
              hiddenColumns={hiddenAndroidColumns}
              now={now}
              onEditDevice={onEditDevice}
              onQrDevice={onQrDevice}
              onDeleteDevice={onDeleteDevice}
              onMenuAction={onMenuAction}
            />
          ))}
        </tbody>
      </table>
    </div>
  )
}

function StatusDot({
  statusCode,
  title,
}: {
  statusCode?: DeviceOnlineStatusCode
  title?: string
}) {
  const statusClass = STATUS_COLORS[statusCode ?? 'grey'] ?? STATUS_COLORS.grey
  return (
    <span className="inline-flex items-center gap-2" title={title}>
      <span className={cn('size-2.5 rounded-full', statusClass)} aria-hidden />
      <span className="sr-only @max-[49rem]:not-sr-only">{title ?? statusCode}</span>
    </span>
  )
}

function ComplianceDot({
  indicator,
  title,
}: {
  indicator: DeviceStatusIndicator
  title: string
}) {
  return (
    <span title={title} className="inline-flex items-center gap-2">
      <span
        className={cn('inline-block size-2.5 rounded-full', INDICATOR_COLORS[indicator])}
        aria-hidden
      />
      <span className="sr-only @max-[49rem]:not-sr-only">{title}</span>
    </span>
  )
}

function ConfigurationCell({
  device,
  configurations,
}: {
  device: DeviceView
  configurations: DeviceListView['configurations']
}) {
  const canOpenConfiguration = useAuthStore((state) => state.hasPermission('configurations'))
  const name = getConfigurationName(configurations, device.configurationId)

  if (canOpenConfiguration) {
    return (
      <Link
        to="/configurations/$configId"
        params={{ configId: String(device.configurationId) }}
        className="text-primary hover:underline"
      >
        {name}
      </Link>
    )
  }

  return <span>{name}</span>
}

function WindowsConfigurationCell({ device }: { device: DeviceView }) {
  const { t } = useTranslation()
  const configId = device.configurationId ?? 0
  const configName = device.configurationName?.trim()

  if (device.directProfiles?.length) {
    return (
      <div className="flex flex-col items-start gap-1">
        {device.directProfiles.map((profile) => (
          <Link
            key={profile.id}
            to="/windows/configurations/$profileId"
            params={{ profileId: String(profile.id) }}
            className="max-w-full truncate text-primary hover:underline"
            title={profile.name}
          >
            {profile.name}
          </Link>
        ))}
      </div>
    )
  }

  if (configId <= 0 || !configName) {
    return (
      <Badge variant="secondary" className="font-normal text-muted-foreground">
        {t('devices.configuration.unassigned')}
      </Badge>
    )
  }

  return (
    <Link
      to="/windows/configurations/$profileId"
      params={{ profileId: String(configId) }}
      className="text-primary hover:underline"
    >
      {configName}
    </Link>
  )
}

function DeviceRowActions({
  device,
  configurations,
  onEditDevice,
  onQrDevice,
  onDeleteDevice,
  onMenuAction,
}: {
  device: DeviceView
  configurations: DeviceListView['configurations']
  onEditDevice?: (device: DeviceView) => void
  onQrDevice?: (device: DeviceView) => void
  onDeleteDevice?: (device: DeviceView) => void
  onMenuAction?: (action: DeviceActionsMenuAction, device: DeviceView) => void
}) {
  const { t } = useTranslation()
  const { canDeleteCritical } = usePermissions()
  const qrCodeKey = getConfigurationQrCodeKey(configurations, device.configurationId)

  return (
    <div className="flex items-center justify-end gap-0.5">
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        aria-label={t('devices.actions.edit')}
        title={t('devices.actions.edit')}
        onClick={() => onEditDevice?.(device)}
      >
        <Pencil className="size-3.5" />
      </Button>
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        aria-label={t('devices.actions.qr')}
        title={t('devices.actions.qr')}
        disabled={!qrCodeKey}
        onClick={() => onQrDevice?.(device)}
      >
        <QrCode className="size-3.5" />
      </Button>
      {/* Removing the record discards the device's history and forces a
          re-enrolment, so it stays with the Engineer level. */}
      {canDeleteCritical && (
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label={t('devices.actions.delete')}
          title={t('devices.actions.delete')}
          className="text-muted-foreground hover:bg-destructive/10 hover:text-destructive"
          onClick={() => onDeleteDevice?.(device)}
        >
          <Trash2 className="size-3.5" />
        </Button>
      )}
      {onMenuAction && <DeviceActionsMenu device={device} onAction={onMenuAction} />}
    </div>
  )
}

function AndroidDeviceRow({
  device,
  configurations,
  showActions,
  hiddenColumns,
  now,
  onEditDevice,
  onQrDevice,
  onDeleteDevice,
  onMenuAction,
}: {
  device: DeviceView
  configurations: DeviceListView['configurations']
  showActions: boolean
  hiddenColumns: readonly AndroidDeviceColumn[]
  now: number
  onEditDevice?: (device: DeviceView) => void
  onQrDevice?: (device: DeviceView) => void
  onDeleteDevice?: (device: DeviceView) => void
  onMenuAction?: (action: DeviceActionsMenuAction, device: DeviceView) => void
}) {
  const { t, i18n } = useTranslation()
  const configuration = resolveDeviceConfiguration(configurations, device.configurationId)
  const battery = device.info?.batteryLevel
  const model = device.model ?? device.info?.model
  const onlineStatus = resolveDeviceOnlineStatusCode(device, now)
  const permissionIndicator = getDevicePermissionIndicator(device, configuration)
  const installIndicator = getDeviceInstallIndicator(device, configuration)
  const filesIndicator = getDeviceFilesIndicator(device, configuration)

  return (
    <tr className="border-b last:border-b-0 hover:bg-muted/20">
      <td data-label={t('devices.columns.status')} className="px-2 py-3">
        <StatusDot
          statusCode={onlineStatus}
          title={t(`devices.status.${onlineStatus}`)}
        />
      </td>
      {!hiddenColumns.includes('date') && (
        <td data-label={t('devices.columns.date')} className="text-xs px-2 py-3 tabular-nums">
          {formatDeviceListTime(device.lastUpdate, i18n.language) ?? t('devices.date.unknown')}
        </td>
      )}
      <td data-label={t('devices.columns.number')} className="device-name px-2 py-3 font-medium">
        <Link
          to="/devices/$deviceNumber"
          params={{ deviceNumber: device.number }}
          search={{ platform: 'android' }}
          className="text-primary hover:underline"
        >
          {device.number}
        </Link>
      </td>
      {!hiddenColumns.includes('model') && (
        <td data-label={t('devices.columns.model')} className="px-2 py-3">{model ?? t('devices.model.unknown')}</td>
      )}
      {!hiddenColumns.includes('permissions') && (
        <td data-label={t('devices.columns.permissions')} className="@min-[49rem]:text-center px-2 py-3">
          <ComplianceDot
            indicator={permissionIndicator}
            title={t(`devices.compliance.${permissionIndicator}`)}
          />
        </td>
      )}
      {!hiddenColumns.includes('installations') && (
        <td data-label={t('devices.columns.installations')} className="@min-[49rem]:text-center px-2 py-3">
          <ComplianceDot
            indicator={installIndicator}
            title={t(`devices.compliance.${installIndicator}`)}
          />
        </td>
      )}
      {!hiddenColumns.includes('files') && (
        <td data-label={t('devices.columns.files')} className="@min-[49rem]:text-center px-2 py-3">
          <ComplianceDot
            indicator={filesIndicator}
            title={t(`devices.compliance.${filesIndicator}`)}
          />
        </td>
      )}
      {!hiddenColumns.includes('configuration') && (
        <td data-label={t('devices.columns.configuration')} className="px-2 py-3">
          <ConfigurationCell device={device} configurations={configurations} />
        </td>
      )}
      {!hiddenColumns.includes('battery') && (
        <td data-label={t('devices.columns.battery')} className="@min-[49rem]:text-center px-2 py-3 tabular-nums">
          {battery != null ? (
            <span
              className={cn(
                'font-medium whitespace-nowrap',
                battery <= 20 && 'text-red-600',
                battery > 20 && battery <= 50 && 'text-amber-600',
              )}
            >
              {battery}%
            </span>
          ) : (
            '—'
          )}
        </td>
      )}
      {!hiddenColumns.includes('androidVersion') && (
        <td data-label={t('devices.columns.androidVersion')} className="px-2 py-3 tabular-nums">{device.androidVersion ?? device.info?.androidVersion ?? '—'}</td>
      )}
      {!hiddenColumns.includes('publicIp') && (
        <td data-label={t('devices.columns.publicIp')} className="px-2 py-3 font-mono text-xs @min-[49rem]:min-w-24">{device.publicIp ?? '—'}</td>
      )}
      {showActions && (
        <td data-label={t('devices.columns.actions')} className="device-actions px-2 py-3">
          <DeviceRowActions
            device={device}
            configurations={configurations}
            onEditDevice={onEditDevice}
            onQrDevice={onQrDevice}
            onDeleteDevice={onDeleteDevice}
            onMenuAction={onMenuAction}
          />
        </td>
      )}
    </tr>
  )
}

function WindowsDeviceRow({
  device,
  now,
  showActions,
  onDeleteDevice,
  onSyncStart,
  onSyncFail,
}: {
  device: DeviceView
  now: number
  showActions?: boolean
  onDeleteDevice?: (device: DeviceView) => void
  onSyncStart: (device: DeviceView) => void
  onSyncFail: (deviceId: number, message: string) => void
}) {
  const { t, i18n } = useTranslation()
  const onlineStatus = resolveDeviceOnlineStatusCode(device, now)

  return (
    <tr
      className={cn(
        'border-b last:border-b-0 hover:bg-muted/20',
        device.windowsAgentStatus === 'uninstalled' && 'bg-orange-500/10',
      )}
    >
      <td data-label={t('devices.columns.status')} className="px-2 py-3">
        <StatusDot
          statusCode={onlineStatus}
          title={
            device.windowsAgentStatus === 'uninstalled'
              ? t('devices.status.brown')
              : t(`devices.status.${onlineStatus}`)
          }
        />
      </td>
      <td data-label={t('devices.columns.hostname')} className="device-name px-2 py-3 font-medium">
        <div className="flex min-w-0 flex-wrap items-center gap-1.5">
          <Link
            to="/devices/$deviceNumber"
            params={{ deviceNumber: device.number }}
            search={{ platform: 'windows' }}
            className="text-primary hover:underline"
            title={device.hostname ?? device.number}
          >
            {device.hostname ?? device.number}
          </Link>
          {device.windowsAgentStatus === 'uninstalled' && (
            <span className="shrink-0 rounded-md bg-orange-500/20 px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-orange-700 dark:text-orange-300">
              {t('devices.windowsAgent.uninstalled')}
            </span>
          )}
        </div>
      </td>
      <td data-label={t('devices.columns.description')} className="px-2 py-3 text-muted-foreground">
        <span className="block" title={device.description || undefined}>
          {device.description || '—'}
        </span>
      </td>
      <td data-label={t('devices.columns.configuration')} className="px-2 py-3">
        <div className="min-w-0">
          <WindowsConfigurationCell device={device} />
        </div>
      </td>
      <td data-label={t('devices.columns.os')} className="px-2 py-3 text-xs">{formatWindowsOsLabel(device.windowsBuild)}</td>
      <td data-label={t('devices.columns.bitlocker')} className="px-2 py-3 text-xs">
        {formatBitLockerStatus(device.bitlockerStatus, t)}
      </td>
      <td data-label={t('devices.columns.currentUser')} className="px-2 py-3 font-mono text-xs">
        <span className="block" title={device.currentUser?.trim() || undefined}>
          {device.currentUser?.trim() || '—'}
        </span>
      </td>
      <td data-label={t('devices.columns.lastUpdate')} className="px-2 py-3 text-xs tabular-nums">
        {formatDeviceListTime(device.lastUpdate, i18n.language) ?? t('devices.date.unknown')}
      </td>
      {showActions && (
        <td data-label={t('devices.columns.actions')} className="device-actions px-2 py-3">
          <WindowsDeviceRowActions
            device={device}
            onDeleteDevice={onDeleteDevice}
            onSyncStart={onSyncStart}
            onSyncFail={onSyncFail}
          />
        </td>
      )}
    </tr>
  )
}

function WindowsDeviceRowActions({
  device,
  onDeleteDevice,
  onSyncStart,
  onSyncFail,
}: {
  device: DeviceView
  onDeleteDevice?: (device: DeviceView) => void
  onSyncStart: (device: DeviceView) => void
  onSyncFail: (deviceId: number, message: string) => void
}) {
  const { t } = useTranslation()
  const { canDeleteCritical } = usePermissions()
  const syncMutation = useWindowsDeviceCommandMutation(device.number)
  const isUninstalled = device.windowsAgentStatus === 'uninstalled'

  const handleSync = async () => {
    onSyncStart(device)
    try {
      await syncMutation.mutateAsync({ action: 'sync' })
    } catch {
      onSyncFail(device.id, t('deviceDetail.actions.error'))
    }
  }

  return (
    <div className="flex items-center justify-end gap-1">
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        aria-label={t('devices.actions.sync')}
        title={t('devices.actions.sync')}
        disabled={isUninstalled || syncMutation.isPending}
        onClick={() => void handleSync()}
      >
        <RefreshCw className={cn('size-3.5', syncMutation.isPending && 'animate-spin')} />
      </Button>
      {onDeleteDevice && canDeleteCritical ? (
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label={t('devices.actions.delete')}
          title={t('devices.actions.delete')}
          className="text-muted-foreground hover:bg-destructive/10 hover:text-destructive"
          onClick={() => onDeleteDevice(device)}
        >
          <Trash2 className="size-3.5" />
        </Button>
      ) : null}
    </div>
  )
}
