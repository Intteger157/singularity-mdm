import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import {
  fetchLauncherLogCollection,
  searchDeviceLogs,
  setLauncherLogCollection,
} from '@/features/devices/api/device-plugins-api'
import { ApiError } from '@/shared/api/types/api-response'
import { Button } from '@/components/ui/button'
import { ListPagination } from '@/shared/components/ListPagination'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'

interface DeviceLogsDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  deviceId?: number
  deviceNumber?: string
}

const pageSize = 50

export function DeviceLogsDialog({ open, onOpenChange, deviceId, deviceNumber }: DeviceLogsDialogProps) {
  const { t } = useTranslation()

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] overflow-y-auto wrap-anywhere sm:max-w-4xl">
        <DialogHeader>
          <DialogTitle>{t('devices.actionsMenu.logs')}</DialogTitle>
          <DialogDescription>
            {t('devices.logs.subtitle', { device: deviceNumber ?? '—' })}
          </DialogDescription>
        </DialogHeader>

        {open && deviceId !== undefined && (
          <DeviceLogContents key={deviceId} deviceId={deviceId} deviceNumber={deviceNumber ?? ''} />
        )}

        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.close')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function DeviceLogContents({ deviceId, deviceNumber }: { deviceId: number; deviceNumber: string }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [page, setPage] = useState(1)

  const collectionKey = ['launcher-log-collection', deviceId]
  const logsKey = ['device-logs', deviceId]
  const collection = useQuery({
    queryKey: collectionKey,
    queryFn: () => fetchLauncherLogCollection(deviceId),
  })
  const logs = useQuery({
    queryKey: [...logsKey, page],
    queryFn: () => searchDeviceLogs(deviceId, deviceNumber, page, pageSize),
    refetchInterval: page === 1 ? 10_000 : false,
  })
  const saveCollection = useMutation({
    mutationFn: (enabled: boolean) => setLauncherLogCollection(deviceId, enabled),
    onSuccess: async () => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: collectionKey }),
        queryClient.invalidateQueries({ queryKey: logsKey }),
      ])
    },
  })

  const status = collection.data
  const records = logs.data?.items ?? []
  const totalItems = logs.data?.totalItemsCount ?? 0
  const pageCount = Math.max(1, Math.ceil(totalItems / pageSize))
  const collectionLabel = status?.enabled
    ? 'devices.logs.collectionOn'
    : status?.collecting
      ? 'devices.logs.collectionOtherRule'
      : 'devices.logs.collectionOff'
  const emptyLabel = status?.collecting ? 'devices.logs.waitingForDevice' : 'devices.logs.empty'
  const errorLabel = (error: unknown, fallback: string) => {
    const key = error instanceof ApiError ? error.messageKey : undefined
    return key ? t(key, { defaultValue: t(fallback) }) : t(fallback)
  }

  return (
    <>
      <div className="rounded-lg border p-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="min-w-0">
            <h3 className="font-medium">{t('devices.logs.launcherCollection')}</h3>
            <p className="text-sm text-muted-foreground" aria-live="polite">
              {collection.isError
                ? errorLabel(collection.error, 'devices.logs.collectionError')
                : status ? t(collectionLabel) : t('common.loading')}
            </p>
            {status && !status.available && !status.enabled && (
              <p className="text-sm text-muted-foreground">{t('devices.logs.launcherUnavailable')}</p>
            )}
          </div>
          {status && !collection.isError && (status.available || status.enabled) && (
            <Button
              type="button"
              size="sm"
              variant={status.enabled ? 'outline' : 'default'}
              disabled={saveCollection.isPending}
              onClick={() => saveCollection.mutate(!status.enabled)}
            >
              {t(status.enabled ? 'devices.logs.stopCollection' : 'devices.logs.startCollection')}
            </Button>
          )}
        </div>
        {saveCollection.isError && (
          <p role="alert" className="mt-2 text-sm text-destructive">
            {errorLabel(saveCollection.error, 'devices.logs.saveError')}
          </p>
        )}
      </div>

      <div className="flex items-center justify-between gap-2">
        <h3 className="font-medium">{t('devices.logs.records')}</h3>
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={logs.isFetching || collection.isFetching}
          onClick={() => {
            void logs.refetch()
            void collection.refetch()
          }}
        >
          {t('devices.logs.refresh')}
        </Button>
      </div>
      {logs.isError && (
        <p role="alert" className="text-sm text-destructive">
          {errorLabel(logs.error, 'devices.logs.loadError')}
        </p>
      )}

      <div className="editor-table max-h-[48dvh] overflow-auto rounded-md border">
        <table className="w-full text-left text-sm">
          <thead className="sticky top-0 border-b bg-muted/40 backdrop-blur">
            <tr className="text-muted-foreground">
              <th scope="col" className="px-3 py-2 font-medium">{t('devices.logs.columns.time')}</th>
              <th scope="col" className="px-3 py-2 font-medium">{t('devices.logs.columns.pkg')}</th>
              <th scope="col" className="px-3 py-2 font-medium">{t('devices.logs.columns.severity')}</th>
              <th scope="col" className="w-full px-3 py-2 font-medium">{t('devices.logs.columns.message')}</th>
            </tr>
          </thead>
          <tbody>
            {records.map((record) => (
              <tr key={record.id} className="border-b align-top last:border-0">
                <td data-label={t('devices.logs.columns.time')} className="px-3 py-2 whitespace-nowrap">
                  {record.createTime ? new Date(record.createTime).toLocaleString() : '—'}
                </td>
                <td data-label={t('devices.logs.columns.pkg')} className="px-3 py-2 font-mono text-xs">{record.applicationPkg || '—'}</td>
                <td data-label={t('devices.logs.columns.severity')} className="px-3 py-2">{record.severity || '—'}</td>
                <td data-label={t('devices.logs.columns.message')} className="px-3 py-2 whitespace-pre-wrap [overflow-wrap:anywhere]">{record.message || '—'}</td>
              </tr>
            ))}
            {records.length === 0 && !logs.isError && (
              <tr>
                <td colSpan={4} className="px-3 py-8 text-center text-muted-foreground">
                  {t(logs.isPending ? 'common.loading' : emptyLabel)}
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
      {(page > 1 || pageCount > 1) && (
        <ListPagination
          pageNum={page}
          totalPages={Math.max(page, pageCount)}
          totalItems={totalItems}
          from={records.length === 0 ? 0 : (page - 1) * pageSize + 1}
          to={Math.min(page * pageSize, totalItems)}
          onPageChange={setPage}
        />
      )}
    </>
  )
}
