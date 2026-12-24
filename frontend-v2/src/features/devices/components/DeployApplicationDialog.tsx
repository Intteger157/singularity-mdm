import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  useAssignDeviceAppMutation,
  useSoftwareAppsQuery,
} from '@/features/windows/applications/hooks/use-windows-software-apps'
import { formatLatestVersionLabel } from '@/features/windows/applications/types/software-app'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { FlatSelect } from '@/components/ui/flat-select'
import { Label } from '@/components/ui/label'
import { toast } from 'sonner'
import type { DeviceAppStatusItem } from '@/features/windows/applications/types/software-app'

interface DeployApplicationDialogProps {
  hardwareId: string
  open: boolean
  onOpenChange: (open: boolean) => void
  deviceAppStatuses?: DeviceAppStatusItem[]
}

export function DeployApplicationDialog({
  hardwareId,
  open,
  onOpenChange,
  deviceAppStatuses = [],
}: DeployApplicationDialogProps) {
  const { t } = useTranslation()
  const softwareAppsQuery = useSoftwareAppsQuery(open)
  const assignMutation = useAssignDeviceAppMutation()
  const [selectedAppId, setSelectedAppId] = useState('')
  const [selectedVersionId, setSelectedVersionId] = useState('')

  const statusByAppId = useMemo(() => {
    const map = new Map<number, DeviceAppStatusItem['status']>()
    for (const item of deviceAppStatuses) {
      map.set(item.appId, item.status)
    }
    return map
  }, [deviceAppStatuses])

  const catalogApps = softwareAppsQuery.data ?? []
  const selectedApp = catalogApps.find((app) => String(app.id) === selectedAppId)

  const canDeploy = selectedApp && !softwareAppsQuery.isError && !assignMutation.isPending &&
    (!selectedVersionId || selectedVersionId === 'latest' ||
      selectedApp.versions.some((version) => String(version.id) === selectedVersionId))

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen) {
      setSelectedAppId('')
      setSelectedVersionId('')
    }
    onOpenChange(nextOpen)
  }

  const handleDeploy = async () => {
    const appId = Number.parseInt(selectedAppId, 10)
    if (!canDeploy || !Number.isFinite(appId) || appId <= 0) {
      return
    }

    const versionId =
      selectedVersionId === '' || selectedVersionId === 'latest'
        ? undefined
        : Number.parseInt(selectedVersionId, 10)

    try {
      await assignMutation.mutateAsync({
        hardwareId,
        appId,
        payload: versionId && versionId > 0 ? { versionId } : undefined,
      })
      toast.success(t('deviceDetail.appDeployments.deploySuccess'))
      handleOpenChange(false)
    } catch {
      toast.error(t('deviceDetail.appDeployments.deployError'))
    }
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] overflow-y-auto wrap-anywhere sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t('deviceDetail.actions.install')}</DialogTitle>
          <DialogDescription>{t('deviceDetail.actions.installDescription')}</DialogDescription>
        </DialogHeader>

        <div className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="deploy-app-select">{t('deviceDetail.appDeployments.deployAppLabel')}</Label>
            <FlatSelect
              id="deploy-app-select"
              value={selectedAppId}
              placeholder={t(softwareAppsQuery.isLoading ? 'common.loading' : 'deviceDetail.appDeployments.deployAppPlaceholder')}
              disabled={!catalogApps.length || softwareAppsQuery.isError || assignMutation.isPending}
              onChange={(value) => {
                setSelectedAppId(value)
                setSelectedVersionId('latest')
              }}
              options={catalogApps.map((app) => {
                const status = statusByAppId.get(app.id)
                return { value: String(app.id), label: status ? app.name + ' — ' + status : app.name }
              })}
            />
          </div>

          {selectedApp ? (
            <div className="space-y-2">
              <Label htmlFor="deploy-version-select">{t('deviceDetail.appDeployments.deployVersionLabel')}</Label>
              <FlatSelect
                id="deploy-version-select"
                value={selectedVersionId || 'latest'}
                disabled={assignMutation.isPending}
                onChange={setSelectedVersionId}
                options={[
                  {
                    value: 'latest',
                    label: t('deviceDetail.appDeployments.deployVersionLatest', { version: selectedApp.latestVersion || '—' }),
                  },
                  ...selectedApp.versions.map((version) => ({
                    value: String(version.id), label: version.version || '#' + version.id,
                  })),
                ]}
              />
              <p className="text-xs text-muted-foreground">{formatLatestVersionLabel(selectedApp)}</p>
            </div>
          ) : null}

          {softwareAppsQuery.isError ? (
            <div role="alert" className="space-y-2">
              <p className="text-sm text-destructive">{t('deviceDetail.appDeployments.deployLoadError')}</p>
              <Button type="button" variant="outline" onClick={() => void softwareAppsQuery.refetch()}>{t('common.retry')}</Button>
            </div>
          ) : null}
          {!softwareAppsQuery.isLoading && !softwareAppsQuery.isError && catalogApps.length === 0 ? (
            <p className="text-xs text-muted-foreground">{t('deviceDetail.appDeployments.deployCatalogEmpty')}</p>
          ) : null}
        </div>

        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => handleOpenChange(false)} disabled={assignMutation.isPending}>
            {t('common.cancel')}
          </Button>
          <Button type="button" onClick={() => void handleDeploy()} disabled={!canDeploy}>
            {t('deviceDetail.appDeployments.deployConfirm')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
