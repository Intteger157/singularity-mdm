import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { isAxiosError } from 'axios'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import {
  Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle,
} from '@/components/ui/dialog'
import {
  windowsConfigProfileQueryKeys,
  windowsEffectiveConfigQueryKeys,
} from '@/features/windows/configurations/hooks/use-windows-config-profiles'
import {
  fetchApplicationProfiles, fetchSoftwareApp, type UploadProgressState, type VersionProfilePlan,
} from '../api/windows-applications-api'
import { windowsSoftwareAppQueryKeys } from '../hooks/use-windows-software-apps'
import { versionProfilePlan } from '../utils/version-profile-plan'
import { AppUploadProgress } from './AppUploadProgress'

interface VersionProfilesDialogProps {
  appId: number
  description: string
  onCancel: () => void
  onPublish: (plan: VersionProfilePlan, onProgress: (progress: UploadProgressState) => void) => Promise<void>
  onPublished: () => void
}

export function VersionProfilesDialog({
  appId, description, onCancel, onPublish, onPublished,
}: VersionProfilesDialogProps) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const [selected, setSelected] = useState<Record<number, boolean>>({})
  const [progress, setProgress] = useState<UploadProgressState | null>(null)
  // Keep the reviewed snapshot stable until publication or an explicit retry.
  const preview = useQuery({
    queryKey: ['windows-version-preview', appId],
    queryFn: async () => {
      const [app, profiles] = await Promise.all([fetchSoftwareApp(appId), fetchApplicationProfiles(appId)])
      return { app, profiles }
    },
    staleTime: Infinity,
    gcTime: 0,
  })
  const publish = useMutation({
    mutationFn: (plan: VersionProfilePlan) => onPublish(plan, setProgress),
    onSuccess: async () => {
      await Promise.all([
        client.invalidateQueries({ queryKey: windowsSoftwareAppQueryKeys.all }),
        client.invalidateQueries({ queryKey: windowsConfigProfileQueryKeys.all }),
        client.invalidateQueries({ queryKey: windowsEffectiveConfigQueryKeys.all }),
      ])
      onPublished()
    },
    onError: (error) => {
      setProgress(null)
      if (isAxiosError(error) && error.response?.status === 409) {
        setSelected({})
        void preview.refetch()
        toast.error(t('windowsAppCatalog.publish.conflict'))
      } else {
        toast.error(t('windowsAppCatalog.form.uploadError'))
      }
    },
  })
  const app = preview.data?.app
  const rows = preview.data?.profiles ?? []
  const plan = versionProfilePlan(app?.latestVersionId ?? 0, rows, selected)
  const count = plan.items.filter((item) => item.policy === 'new').length
  const missingCurrent = !app?.latestVersionId && plan.items.some((item) => item.policy === 'keep')
  const busy = publish.isPending
  return (
    <Dialog open onOpenChange={(open) => { if (!open && !busy) onCancel() }}>
      <DialogContent className="max-h-[90dvh] sm:max-w-2xl" showCloseButton={!busy}>
        <DialogHeader>
          <DialogTitle>{t('windowsAppCatalog.publish.title')}</DialogTitle>
          <DialogDescription className="break-all">{description}</DialogDescription>
        </DialogHeader>
        {preview.isError ? (
          <div role="alert" className="flex items-center gap-2">
            {t('windowsAppCatalog.profiles.loadError')}
            <Button variant="outline" onClick={() => void preview.refetch()}>{t('common.retry')}</Button>
          </div>
        ) : !app || preview.isFetching ? <p>{t('common.loading')}</p> : !rows.length ? (
          <p>{t('windowsConfigurations.empty')}</p>
        ) : (
          <>
            <p className="text-muted-foreground">{t('windowsAppCatalog.publish.hint')}</p>
            <ul className="min-h-0 divide-y overflow-y-auto rounded-lg border">
              {rows.map(({ profileId, name, isActive, policy }) => {
                const current = policy === 'latest' ? app.latestVersion
                  : app.versions.find((version) => String(version.id) === policy)?.version || `#${policy}`
                const unassigned = policy === 'none'
                return (
                  <li key={profileId} className={selected[profileId] ? 'bg-muted/50' : undefined}>
                    <label className="flex cursor-pointer items-center gap-3 p-3 hover:bg-muted/40">
                      <input
                        type="checkbox"
                        className="size-4 shrink-0 accent-primary"
                        disabled={busy}
                        checked={!!selected[profileId]}
                        onChange={(event) => {
                          const checked = event.target.checked
                          setSelected((previous) => ({ ...previous, [profileId]: checked }))
                        }}
                      />
                      <span className="min-w-0 flex-1 break-words font-medium">
                        {name} {!isActive && <span className="text-xs">({t('windowsConfigurations.status.draft')})</span>}
                        <span className="block text-xs font-normal text-muted-foreground">
                          #{profileId} · {unassigned ? t('windowsAppCatalog.profiles.none')
                            : policy === 'latest' ? t('windowsAppCatalog.publish.currentLatest', { version: current || '—' })
                            : current}
                        </span>
                      </span>
                      <span className="max-w-1/2 break-words text-right text-xs">
                        {selected[profileId] ? t('windowsAppCatalog.publish.pin')
                          : unassigned ? t('windowsAppCatalog.publish.skip')
                          : t('windowsAppCatalog.publish.keep', { version: current || '—' })}
                      </span>
                    </label>
                  </li>
                )
              })}
            </ul>
            <p aria-live="polite" className="text-xs text-muted-foreground">
              {missingCurrent ? t('windowsAppCatalog.publish.missingCurrent')
                : count ? t('windowsAppCatalog.publish.summary', { count, total: rows.length })
                : t('windowsAppCatalog.publish.catalogOnly')}
            </p>
          </>
        )}
        {progress && <AppUploadProgress progress={progress} />}
        <DialogFooter>
          <Button variant="outline" disabled={busy} onClick={onCancel}>{t('common.cancel')}</Button>
          <Button disabled={!app || missingCurrent || preview.isError || preview.isFetching || busy} onClick={() => publish.mutate(plan)}>
            {busy ? t('windowsAppCatalog.form.uploading') : t('windowsAppCatalog.form.addVersionConfirm')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
