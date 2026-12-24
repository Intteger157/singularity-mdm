import { useEffect, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import type { ProfileAppAssignment, SoftwareApp } from '@/features/windows/applications/types/software-app'
import {
  formatDisplayText,
  formatLatestVersionOptionLabel,
  normalizeProfileAppAssignments,
  resolveVersionSelectValue,
} from '@/features/windows/configurations/utils/profile-app-assignments'
import i18n from '@/shared/lib/i18n'
import { Label } from '@/components/ui/label'
import { FlatSelect } from '@/components/ui/flat-select'

interface WindowsProfileAppsSelectorProps {
  apps: SoftwareApp[]
  assignments: ProfileAppAssignment[]
  onChange: (assignments: ProfileAppAssignment[]) => void
  disabled?: boolean
}

export function WindowsProfileAppsSelector({
  apps,
  assignments,
  onChange,
  disabled = false,
}: WindowsProfileAppsSelectorProps) {
  const { t } = useTranslation()
  const normalizedAssignments = useMemo(
    () => normalizeProfileAppAssignments(assignments),
    [assignments],
  )

  useEffect(() => {
    const serializedCurrent = JSON.stringify(assignments)
    const serializedNormalized = JSON.stringify(normalizedAssignments)
    if (serializedCurrent !== serializedNormalized) {
      onChange(normalizedAssignments)
    }
  }, [assignments, normalizedAssignments, onChange])

  const selectedIds = normalizedAssignments.map((item) => item.appId)

  const toggleApp = (appId: number) => {
    if (selectedIds.includes(appId)) {
      onChange(normalizedAssignments.filter((item) => item.appId !== appId))
      return
    }
    onChange([...normalizedAssignments, { appId }])
  }

  const setVersion = (appId: number, versionId: number | null) => {
    onChange(
      normalizedAssignments.map((item) =>
        item.appId === appId ? { ...item, versionId: versionId ?? undefined } : item,
      ),
    )
  }

  return (
    <div className="space-y-4">
      <div className="space-y-2">
        <Label>{t('windowsConfigurations.requiredApps.apps')}</Label>
        <div className="max-h-48 space-y-2 overflow-y-auto rounded-lg border p-3">
          {apps.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t('windowsConfigurations.requiredApps.noApps')}</p>
          ) : (
            apps.map((app) => (
              <label key={app.id} className="flex cursor-pointer items-center gap-2 text-sm wrap-anywhere">
                <input
                  type="checkbox"
                  checked={selectedIds.includes(app.id)}
                  disabled={disabled}
                  onChange={() => toggleApp(app.id)}
                />
                <span>{formatDisplayText(app.name)}</span>
                <span className="text-xs text-muted-foreground">
                  ({formatDisplayText(app.latestVersion)})
                </span>
              </label>
            ))
          )}
        </div>
      </div>

      {normalizedAssignments.length > 0 ? (
        <div className="space-y-3">
          <Label>{t('windowsConfigurations.requiredApps.versionPolicy')}</Label>
          {normalizedAssignments.map((assignment) => {
            const app = apps.find((item) => item.id === assignment.appId)
            if (!app) {
              return null
            }
            const value = resolveVersionSelectValue(assignment)
            const latestOptionLabel = formatLatestVersionOptionLabel(app, i18n.language)
            return (
              <div key={assignment.appId} className="flex flex-col gap-1 sm:flex-row sm:items-center sm:gap-3">
                <Label htmlFor={`app-version-${app.id}`} className="min-w-32 wrap-anywhere">
                  {formatDisplayText(app.name)}
                </Label>
                <FlatSelect
                  id={`app-version-${app.id}`}
                  className="sm:max-w-xs"
                  value={value}
                  disabled={disabled}
                  onChange={(next) =>
                    setVersion(assignment.appId, next === 'latest' ? null : Number.parseInt(next, 10))
                  }
                  options={[
                    { value: 'latest', label: latestOptionLabel },
                    ...app.versions.map((version) => ({
                      value: String(version.id),
                      label: formatDisplayText(version.version, `#${version.id}`),
                    })),
                  ]}
                />
              </div>
            )
          })}
        </div>
      ) : null}
    </div>
  )
}
