import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { isAxiosError } from 'axios'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { FlatSelect } from '@/components/ui/flat-select'
import { Button } from '@/components/ui/button'
import { usePermissions } from '@/features/auth/hooks/use-permissions'
import {
  windowsConfigProfileQueryKeys,
  windowsEffectiveConfigQueryKeys,
} from '@/features/windows/configurations/hooks/use-windows-config-profiles'
import {
  formatDisplayText,
  formatLatestVersionOptionLabel,
} from '@/features/windows/configurations/utils/profile-app-assignments'
import {
  fetchApplicationProfiles,
  updateApplicationProfiles,
  type ApplicationProfileChange,
} from '../api/windows-applications-api'
import { windowsSoftwareAppQueryKeys } from '../hooks/use-windows-software-apps'
import type { SoftwareApp } from '../types/software-app'

export function ApplicationProfiles({ app }: { app: SoftwareApp }) {
  const { t, i18n } = useTranslation()
  const { atLeast } = usePermissions()
  const canEdit = atLeast('high')
  const client = useQueryClient()
  const [changes, setChanges] = useState<Record<number, ApplicationProfileChange>>({})
  const items = Object.values(changes)
  const profiles = useQuery({
    queryKey: [...windowsSoftwareAppQueryKeys.detail(app.id), 'profiles'],
    queryFn: () => fetchApplicationProfiles(app.id),
    staleTime: 0,
  })
  const save = useMutation({
    mutationFn: () => updateApplicationProfiles(app.id, items),
    onSuccess: async () => {
      await Promise.all([
        client.invalidateQueries({ queryKey: windowsSoftwareAppQueryKeys.all }),
        client.invalidateQueries({ queryKey: windowsConfigProfileQueryKeys.all }),
        client.invalidateQueries({ queryKey: windowsEffectiveConfigQueryKeys.all }),
      ])
      setChanges({})
      toast.success(t('windowsAppCatalog.profiles.saved'))
    },
    onError: (error) => {
      if (isAxiosError(error) && error.response?.status === 409) {
        toast.error(t('windowsAppCatalog.profiles.conflict'))
        void profiles.refetch()
      } else {
        toast.error(t('windowsAppCatalog.form.error'))
      }
    },
  })

  if (profiles.isError) {
    return (
      <div className="flex items-center gap-3">
        {t('windowsAppCatalog.profiles.loadError')}
        <Button variant="outline" onClick={() => void profiles.refetch()}>{t('common.retry')}</Button>
      </div>
    )
  }
  if (!profiles.data) return <p>{t('common.loading')}</p>
  if (!profiles.data.length) return <p>{t('windowsConfigurations.empty')}</p>

  const options = [
    { value: 'none', label: t('windowsAppCatalog.profiles.none') },
    { value: 'latest', label: formatLatestVersionOptionLabel(app, i18n.language) },
    ...app.versions.map((version) => ({
      value: String(version.id),
      label: formatDisplayText(version.version, `#${version.id}`),
    })),
  ]
  const conflict = items.some((item) =>
    profiles.data.find((row) => row.profileId === item.profileId)?.policy !== item.previous,
  )

  return (
    <div className="flex min-h-full flex-col gap-3">
      <p className="text-muted-foreground">{t('windowsAppCatalog.profiles.hint')}</p>
      <ul className="divide-y rounded-lg border">
        {profiles.data.map(({ profileId, name, isActive, policy }) => (
          <li key={profileId} className={changes[profileId] ? 'bg-muted/60' : undefined}>
            <div className="grid grid-cols-1 items-center gap-2 p-3 sm:grid-cols-2">
              <label htmlFor={`app-policy-${profileId}`} className="wrap-anywhere font-medium">
                {name}
                <span className="ml-2 text-xs font-normal text-muted-foreground">
                  #{profileId} {!isActive && t('windowsConfigurations.status.draft')}
                </span>
              </label>
              <FlatSelect
                id={`app-policy-${profileId}`}
                options={options}
                disabled={!canEdit || save.isPending}
                value={changes[profileId]?.policy ?? policy}
                onChange={(value) => {
                  const next = { ...changes }
                  if (value === policy) delete next[profileId]
                  else next[profileId] = { profileId, previous: policy, policy: value }
                  setChanges(next)
                }}
              />
            </div>
          </li>
        ))}
      </ul>
      <p className="text-xs text-muted-foreground">{t('windowsAppCatalog.profiles.priority')}</p>
      {conflict && <p role="alert">{t('windowsAppCatalog.profiles.conflict')}</p>}
      {canEdit && (
        <div className="sticky bottom-0 mt-auto flex flex-wrap justify-end bg-popover py-2 gap-2">
          <Button variant="outline" disabled={!items.length || save.isPending} onClick={() => setChanges({})}>
            {t('common.cancel')}
          </Button>
          <Button disabled={!items.length || conflict || save.isPending} onClick={() => save.mutate()}>
            {t('windowsAppCatalog.profiles.save', { count: items.length })}
          </Button>
        </div>
      )}
    </div>
  )
}
