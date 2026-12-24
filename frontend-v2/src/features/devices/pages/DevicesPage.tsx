import { useEffect, useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { Loader2, Monitor, Plus, Smartphone } from 'lucide-react'
import { DeviceSearchInput } from '@/features/devices/components/DeviceSearchInput'
import { DeviceListSortSelect } from '@/features/devices/components/DeviceListSortSelect'
import { DeviceDeleteDialog } from '@/features/devices/components/DeviceDeleteDialog'
import { DeviceFormDialog } from '@/features/devices/components/DeviceFormDialog'
import { DeviceQrDialog } from '@/features/devices/components/DeviceQrDialog'
import { DeviceRemoteDialog } from '@/features/plugins/deviceremote/components/DeviceRemoteDialog'
import { MessagingSendDialog } from '@/features/plugins/messaging/components/MessagingSendDialog'
import { PushSendDialog } from '@/features/plugins/push/components/PushSendDialog'
import { DeviceTable } from '@/features/devices/components/DeviceTable'
import { DeviceColumnsMenu } from '@/features/devices/components/DeviceColumnsMenu'
import { loadHiddenAndroidColumns, saveHiddenAndroidColumns } from '@/features/devices/lib/android-device-columns'
import { useAuthStore } from '@/features/auth/store/auth-store'
import type { DeviceActionsMenuAction } from '@/features/devices/components/DeviceActionsMenu'
import { DeviceApplicationSettingsDialog } from '@/features/devices/components/DeviceApplicationSettingsDialog'
import { DeviceResetDialog } from '@/features/devices/components/DeviceResetDialog'
import { DeviceLogsDialog } from '@/features/devices/components/DeviceLogsDialog'
import { DeviceInfoDialog } from '@/features/devices/components/DeviceInfoDialog'
import { DeviceInstalledAppsDialog } from '@/features/devices/components/DeviceInstalledAppsDialog'
import { DeviceLocationDialog } from '@/features/devices/components/DeviceLocationDialog'
import { WindowsEnrollmentDialog } from '@/features/windows/components/WindowsEnrollmentDialog'
import { getConfigurationQrCodeKey } from '@/features/devices/api/devices-api'
import { useDevicesQuery } from '@/features/devices/hooks/use-devices-query'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent } from '@/components/ui/tabs'
import { ManagementTabs } from '@/shared/components/ManagementTabs'
import { ListPagination } from '@/shared/components/ListPagination'
import { isMockApiEnabled } from '@/shared/api/mock-utils'
import { useDebouncedValue } from '@/shared/hooks/use-debounced-value'
import { isPlatform } from '@/shared/api/types/platform'
import { usePermissions } from '@/features/auth/hooks/use-permissions'
import type { DeviceView } from '@/shared/api/types/device'
import { PageContainer, PageHeader } from '@/shared/layout/page-layout'
import {
  loadSortPresetId,
  resolveSortPreset,
  saveSortPresetId,
} from '@/features/devices/lib/device-list-sort'

const PAGE_SIZE = isMockApiEnabled() ? 5 : 50

interface DevicesPageProps {
  platform: string | undefined
}

export function DevicesPage({ platform: platformParam }: DevicesPageProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const requestedPlatform = isPlatform(platformParam) ? platformParam : 'android'

  // A role scoped to one ecosystem is pinned to it. Deriving the platform here
  // rather than waiting on a redirect keeps the very first render — and so the
  // device query — inside the operator's scope.
  const { lockedPlatform, canMutate } = usePermissions()
  const platform = lockedPlatform ?? requestedPlatform

  const [sortPresetId, setSortPresetId] = useState(() => loadSortPresetId(platform))
  const sortPreset = resolveSortPreset(platform, sortPresetId)
  const userId = useAuthStore((state) => state.user?.id)
  const columnStorageKey = `singularity-android-columns:${userId ?? 'default'}`
  const [hiddenAndroidColumns, setHiddenAndroidColumns] = useState(() => loadHiddenAndroidColumns(columnStorageKey))

  const [pageNum, setPageNum] = useState(1)
  const [searchInput, setSearchInput] = useState('')
  const debouncedSearch = useDebouncedValue(searchInput, 350)
  const searchValue = debouncedSearch.trim() || undefined

  const [formOpen, setFormOpen] = useState(false)
  const [editingDevice, setEditingDevice] = useState<DeviceView | null>(null)
  const [qrDevice, setQrDevice] = useState<DeviceView | null>(null)
  const [deleteDevice, setDeleteDevice] = useState<DeviceView | null>(null)
  const [menuAction, setMenuAction] = useState<DeviceActionsMenuAction | null>(null)
  const [menuDevice, setMenuDevice] = useState<DeviceView | null>(null)
  const [windowsEnrollmentOpen, setWindowsEnrollmentOpen] = useState(false)

  useEffect(() => {
    setSortPresetId(loadSortPresetId(platform))
    setPageNum(1)
  }, [platform])

  useEffect(() => {
    setHiddenAndroidColumns(loadHiddenAndroidColumns(columnStorageKey))
  }, [columnStorageKey])

  useEffect(() => {
    setPageNum(1)
  }, [debouncedSearch, sortPresetId])

  // Route guards catch this on navigation; this also covers the scope arriving
  // after mount, so a stale ?platform= does not linger in the address bar.
  useEffect(() => {
    if (lockedPlatform && requestedPlatform !== lockedPlatform) {
      void navigate({ to: '/devices', search: { platform: lockedPlatform }, replace: true })
    }
  }, [lockedPlatform, requestedPlatform, navigate])

  const { data, isLoading, isFetching, error, refetch } = useDevicesQuery({
    platform,
    pageNum,
    pageSize: PAGE_SIZE,
    value: searchValue,
    sortBy: sortPreset.sortBy,
    sortDir: sortPreset.sortDir,
  })

  const totalItems = data?.devices.totalItemsCount ?? 0
  const totalPages = Math.max(1, Math.ceil(totalItems / PAGE_SIZE))
  const isSearchPending = searchInput.trim() !== debouncedSearch.trim()
  const isSearching = isFetching && (isSearchPending || Boolean(searchValue))

  useEffect(() => {
    if (!isFetching && data && pageNum > totalPages) setPageNum(totalPages)
  }, [data, isFetching, pageNum, totalPages])

  const handlePlatformChange = (next: 'android' | 'windows') => {
    void navigate({
      to: '/devices',
      search: { platform: next },
    })
  }

  const openAdd = () => {
    setEditingDevice(null)
    setFormOpen(true)
  }

  const openEdit = (device: DeviceView) => {
    setEditingDevice(device)
    setFormOpen(true)
  }

  const closeMenuDialog = () => {
    setMenuAction(null)
    setMenuDevice(null)
  }

  const handleMenuAction = (action: DeviceActionsMenuAction, device: DeviceView) => {
    setMenuAction(action)
    setMenuDevice(device)
  }

  const qrCodeKey =
    qrDevice && data
      ? getConfigurationQrCodeKey(data.configurations, qrDevice.configurationId)
      : undefined

  return (
    <PageContainer size="wide">
      <PageHeader
        title={t('devices.title')}
        description={platform === 'android' ? t('devices.subtitle') : t('devices.subtitleWindows')}
      >
        {canMutate && (
          <Button type="button" onClick={platform === 'android' ? openAdd : () => setWindowsEnrollmentOpen(true)}>
            <Plus />
            {t('devices.add')}
          </Button>
        )}
      </PageHeader>

      <Tabs value={platform} onValueChange={(next) => {
        if (!lockedPlatform && isPlatform(next)) handlePlatformChange(next)
      }}>
        {lockedPlatform == null && (
          <ManagementTabs
            label={t('devices.title')}
            tabs={[
              { value: 'android', label: 'Android', icon: Smartphone },
              { value: 'windows', label: 'Windows', icon: Monitor },
            ]}
          />
        )}
        <TabsContent key={platform} value={platform} className="min-w-0">
          <div className="@container overflow-hidden rounded-xl border bg-card text-sm">
            <div className="flex flex-wrap items-center gap-3 border-b p-3">
              <DeviceSearchInput
                value={searchInput}
                onChange={setSearchInput}
                placeholder={t(platform === 'windows' ? 'devices.searchPlaceholderWindows' : 'devices.searchPlaceholder')}
                isSearching={isSearching}
              />
              <DeviceListSortSelect
                platform={platform}
                value={sortPreset.id}
                onChange={(next) => {
                  setSortPresetId(next)
                  saveSortPresetId(platform, next)
                }}
              />
              {platform === 'android' && (
                <DeviceColumnsMenu
                  hiddenColumns={hiddenAndroidColumns}
                  onChange={(columns) => {
                    setHiddenAndroidColumns(columns)
                    saveHiddenAndroidColumns(columnStorageKey, columns)
                  }}
                />
              )}
              <span role="status" className="ml-auto pr-1 text-xs text-muted-foreground tabular-nums">
                {data && !error && t('common.list.count', { count: totalItems })}
              </span>
            </div>
            {error ? (
              <div role="alert" className="space-y-3 px-4 py-12 text-center">
                <p className="text-destructive">{t('devices.errorDescription')}</p>
                <Button type="button" variant="outline" onClick={() => void refetch()}>{t('common.retry')}</Button>
              </div>
            ) : !data || isLoading ? (
              <div role="status" className="flex items-center justify-center gap-2 py-12 text-muted-foreground">
                <Loader2 className="size-4 animate-spin" />
                {t('devices.loading')}
              </div>
            ) : (
              <>
                <DeviceTable
                  data={data}
                  platform={platform}
                  isLoading={isFetching}
                  searchQuery={searchValue}
                  hiddenAndroidColumns={hiddenAndroidColumns}
                  onEditDevice={platform === 'android' ? openEdit : undefined}
                  onQrDevice={platform === 'android' ? setQrDevice : undefined}
                  onDeleteDevice={setDeleteDevice}
                  onMenuAction={platform === 'android' ? handleMenuAction : undefined}
                />
                {!totalItems && searchValue && !isFetching && (
                  <div className="pb-6 text-center">
                    <Button type="button" variant="outline" onClick={() => setSearchInput('')}>{t('common.list.reset')}</Button>
                  </div>
                )}
                {totalPages > 1 && (
                  <div className="border-t p-3 [&_div]:flex-wrap">
                    <ListPagination
                      pageNum={pageNum}
                      totalPages={totalPages}
                      totalItems={totalItems}
                      from={(pageNum - 1) * PAGE_SIZE + 1}
                      to={Math.min(pageNum * PAGE_SIZE, totalItems)}
                      disabled={isFetching}
                      onPageChange={setPageNum}
                    />
                  </div>
                )}
              </>
            )}
          </div>
        </TabsContent>
      </Tabs>

      <DeviceFormDialog
        open={formOpen}
        onOpenChange={setFormOpen}
        device={editingDevice}
      />

      <DeviceQrDialog
        open={qrDevice != null}
        onOpenChange={(open) => {
          if (!open) {
            setQrDevice(null)
          }
        }}
        deviceNumber={qrDevice?.number ?? ''}
        deviceName={qrDevice?.description}
        qrCodeKey={qrCodeKey}
      />

      <DeviceApplicationSettingsDialog
        open={menuAction === 'appSettings'}
        onOpenChange={(open) => {
          if (!open) {
            closeMenuDialog()
          }
        }}
        deviceId={menuDevice?.id}
        deviceNumber={menuDevice?.number}
      />

      <DeviceInfoDialog
        open={menuAction === 'details'}
        onOpenChange={(open) => {
          if (!open) {
            closeMenuDialog()
          }
        }}
        deviceNumber={menuDevice?.number}
      />

      <DeviceLogsDialog
        open={menuAction === 'logs'}
        onOpenChange={(open) => {
          if (!open) {
            closeMenuDialog()
          }
        }}
        deviceId={menuDevice?.id}
        deviceNumber={menuDevice?.number}
      />

      <MessagingSendDialog
        open={menuAction === 'messaging'}
        onOpenChange={(open) => {
          if (!open) {
            closeMenuDialog()
          }
        }}
        defaultDeviceNumber={menuDevice?.number}
      />

      <PushSendDialog
        open={menuAction === 'push'}
        onOpenChange={(open) => {
          if (!open) {
            closeMenuDialog()
          }
        }}
        defaultDeviceNumber={menuDevice?.number}
      />

      <DeviceResetDialog
        open={menuAction === 'reset'}
        onOpenChange={(open) => {
          if (!open) {
            closeMenuDialog()
          }
        }}
        deviceId={menuDevice?.id}
        deviceNumber={menuDevice?.number}
      />

      <DeviceInstalledAppsDialog
        open={menuAction === 'installedApps'}
        onOpenChange={(open) => {
          if (!open) {
            closeMenuDialog()
          }
        }}
        device={menuDevice}
      />

      <DeviceLocationDialog
        open={menuAction === 'location'}
        onOpenChange={(open) => {
          if (!open) {
            closeMenuDialog()
          }
        }}
        deviceNumber={menuDevice?.number}
      />

      <DeviceRemoteDialog
        open={menuAction === 'remoteControl'}
        onOpenChange={(open) => {
          if (!open) {
            closeMenuDialog()
          }
        }}
        deviceId={menuDevice?.id}
        deviceLabel={menuDevice?.number}
      />

      <DeviceDeleteDialog
        open={deleteDevice != null}
        onOpenChange={(open) => {
          if (!open) {
            setDeleteDevice(null)
          }
        }}
        device={deleteDevice}
      />

      <WindowsEnrollmentDialog
        open={windowsEnrollmentOpen}
        onOpenChange={setWindowsEnrollmentOpen}
      />
    </PageContainer>
  )
}
