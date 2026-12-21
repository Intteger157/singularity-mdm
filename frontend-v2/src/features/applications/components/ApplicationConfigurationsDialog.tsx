import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { MoreHorizontal } from 'lucide-react'
import { ApplicationConfigurationDetailsDialog } from '@/features/applications/components/ApplicationConfigurationDetailsDialog'
import {
  isInstallOptionAvailable,
  isRemoveOptionAvailable,
  type Application,
  type ApplicationConfigurationLink,
} from '@/features/applications/api/applications-api'
import {
  useApplicationConfigurationsQuery,
  useUpdateApplicationConfigurationsMutation,
} from '@/features/applications/hooks/use-applications'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import { toast } from 'sonner'

interface ApplicationConfigurationsDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  application: Application | null
}

type ConfigurationRow = ApplicationConfigurationLink & { selected?: boolean }

const BULK_ACTION_NONE = -1

function getActionOptions(application: Application, t: (key: string) => string) {
  const installAvailable = isInstallOptionAvailable(application)
  const removeAvailable = isRemoveOptionAvailable(application)

  const options = [
    {
      value: 1,
      label: installAvailable
        ? t('configurations.editor.actionInstall')
        : t('configurations.editor.actionAllow'),
    },
    {
      value: 0,
      label: installAvailable
        ? t('configurations.editor.actionNotInstall')
        : t('configurations.editor.actionProhibit'),
    },
  ]

  if (removeAvailable) {
    options.push({
      value: 2,
      label: t('configurations.editor.actionRemove'),
    })
  }

  return options
}

function defaultShowIcon(application: Application | null, link: ApplicationConfigurationLink): boolean {
  if (link.showIcon != null) {
    return link.showIcon
  }
  if (application?.showIcon != null) {
    return application.showIcon
  }
  return true
}

export function ApplicationConfigurationsDialog({
  open,
  onOpenChange,
  application,
}: ApplicationConfigurationsDialogProps) {
  const { t } = useTranslation()
  const { data, isLoading, error, refetch } = useApplicationConfigurationsQuery(
    open ? application : null
  )
  const updateMutation = useUpdateApplicationConfigurationsMutation()
  const [links, setLinks] = useState<ConfigurationRow[]>([])
  const [bulkAction, setBulkAction] = useState(BULK_ACTION_NONE)
  const [selectAll, setSelectAll] = useState(false)
  const [detailsTarget, setDetailsTarget] = useState<ConfigurationRow | null>(null)

  useEffect(() => {
    if (data) {
      setLinks(
        data.map((link) => ({
          ...link,
          showIcon: defaultShowIcon(application, link),
          notify: false,
        }))
      )
      setBulkAction(BULK_ACTION_NONE)
      setSelectAll(false)
    }
  }, [data, application])

  const actionOptions = useMemo(
    () => (application ? getActionOptions(application, t) : []),
    [application, t]
  )

  const sortedLinks = useMemo(
    () =>
      [...links].sort((a, b) =>
        (a.configurationName ?? '').localeCompare(b.configurationName ?? '')
      ),
    [links]
  )

  const updateLink = (
    configurationId: number | undefined,
    patch: Partial<ConfigurationRow>
  ) => {
    if (configurationId == null) {
      return
    }

    setLinks((prev) =>
      prev.map((item) =>
        item.configurationId === configurationId
          ? { ...item, ...patch, notify: true }
          : item
      )
    )
  }

  const handleActionChange = (configurationId: number | undefined, action: number) => {
    setLinks((prev) =>
      prev.map((item) =>
        item.configurationId === configurationId
          ? {
              ...item,
              action,
              remove: action === 2,
              showIcon:
                action === 1 ? defaultShowIcon(application, item) : item.showIcon,
              notify: true,
            }
          : item
      )
    )
    setBulkAction(BULK_ACTION_NONE)
  }

  const handleSelectAllChange = (checked: boolean) => {
    setSelectAll(checked)
    setLinks((prev) => prev.map((item) => ({ ...item, selected: checked })))
  }

  const handleBulkActionChange = (action: number) => {
    setBulkAction(action)
    if (action === BULK_ACTION_NONE) {
      return
    }

    setLinks((prev) =>
      prev.map((item) =>
        item.selected && item.action !== action
          ? {
              ...item,
              action,
              remove: action === 2,
              showIcon: action === 1 ? defaultShowIcon(application, item) : item.showIcon,
              notify: true,
            }
          : item
      )
    )
  }

  const canInstallAndUpgrade = application != null && isInstallOptionAvailable(application)
  const selectedCount = links.filter((link) => link.selected).length

  const handleSave = async (installAndUpgrade = false) => {
    if (!application?.id || (installAndUpgrade && (!canInstallAndUpgrade || selectedCount === 0))) {
      return
    }

    const configurations = links
      .filter((link) => !installAndUpgrade || link.selected || link.notify)
      .map(({ selected, ...link }) => ({
        ...link,
        ...(installAndUpgrade && selected ? { action: 1, remove: false, upgrade: true } : {}),
        notify: true,
      }))

    try {
      await updateMutation.mutateAsync({ applicationId: application.id, configurations })
      toast.success(
        installAndUpgrade
          ? t('applications.versions.upgradeConfigurationsSuccess', { count: selectedCount })
          : t('applications.configurations.saved')
      )
      onOpenChange(false)
    } catch {
      toast.error(
        t(installAndUpgrade
          ? 'applications.versions.upgradeConfigurationsError'
          : 'applications.configurations.error')
      )
    }
  }

  return (
    <>
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-3xl">
          <DialogHeader>
            <DialogTitle>{t('applications.configurations.title')}</DialogTitle>
            <DialogDescription>{t('applications.configurations.description')}</DialogDescription>
          </DialogHeader>

          <div className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="app-config-name">{t('applications.configurations.application')}</Label>
              <Input
                id="app-config-name"
                disabled
                value={
                  application
                    ? `${application.name} (${application.version ?? '—'})`
                    : ''
                }
              />
            </div>

            {isLoading ? (
              <p className="text-sm text-muted-foreground">{t('common.loading')}</p>
            ) : error ? (
              <div className="space-y-2 rounded-lg border border-destructive/40 p-4">
                <p className="text-sm text-destructive">{t('applications.configurations.loadError')}</p>
                <Button type="button" variant="outline" size="sm" onClick={() => void refetch()}>
                  {t('common.retry')}
                </Button>
              </div>
            ) : sortedLinks.length === 0 ? (
              <p className="text-sm text-muted-foreground">{t('applications.configurations.empty')}</p>
            ) : (
              <div className="space-y-3">
                <div className="flex flex-wrap items-center gap-3 rounded-lg border bg-muted/20 p-3">
                  <label className="flex items-center gap-2 text-sm">
                    <input
                      type="checkbox"
                      checked={selectAll}
                      onChange={(e) => handleSelectAllChange(e.target.checked)}
                    />
                    {t('applications.configurations.selectAll')}
                  </label>
                  <NativeSelect
                    className="h-9 min-w-[180px] px-3"
                    value={bulkAction}
                    onChange={(e) => handleBulkActionChange(Number(e.target.value))}
                  >
                    <option value={BULK_ACTION_NONE}>
                      {t('applications.configurations.bulkAction')}
                    </option>
                    {actionOptions.map((option) => (
                      <option key={option.value} value={option.value}>
                        {option.label}
                      </option>
                    ))}
                  </NativeSelect>
                  {canInstallAndUpgrade && (
                    <p className="basis-full text-xs text-muted-foreground">
                      {t('applications.configurations.installAndUpgradeHint')}
                    </p>
                  )}
                </div>

                <div className="max-h-[min(24rem,55vh)] overflow-auto rounded-lg border">
                  <table className="w-full min-w-[640px] text-left text-sm">
                    <thead className="sticky top-0 border-b bg-muted/40 text-muted-foreground">
                      <tr>
                        <th className="w-10 px-3 py-3" />
                        <th className="px-4 py-3 font-medium">
                          {t('configurations.editor.actionColumn')}
                        </th>
                        <th className="px-4 py-3 font-medium">
                          {t('configurations.editor.iconColumn')}
                        </th>
                        <th className="px-4 py-3 font-medium">
                          {t('configurations.editor.orderColumn')}
                        </th>
                        <th className="px-4 py-3 font-medium w-16" />
                        <th className="px-4 py-3 font-medium">
                          {t('applications.configurations.configuration')}
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {sortedLinks.map((link) => {
                        const installActive = link.action === 1
                        const showIconActive = installActive && link.showIcon === true

                        return (
                          <tr key={link.configurationId} className="border-b last:border-b-0">
                            <td className="px-3 py-3 align-top">
                              <input
                                type="checkbox"
                                checked={link.selected === true}
                                aria-label={link.configurationName ?? String(link.configurationId)}
                                onChange={(e) => {
                                  setSelectAll(false)
                                  const selected = e.target.checked
                                  setLinks((prev) => prev.map((item) =>
                                    item.configurationId === link.configurationId
                                      ? { ...item, selected }
                                      : item
                                  ))
                                }}
                              />
                            </td>
                            <td className="px-4 py-3 align-top">
                              <NativeSelect
                                className="h-9 min-w-[140px]"
                                value={link.action ?? 0}
                                onChange={(e) =>
                                  handleActionChange(
                                    link.configurationId,
                                    Number(e.target.value)
                                  )
                                }
                              >
                                {actionOptions.map((option) => (
                                  <option key={option.value} value={option.value}>
                                    {option.label}
                                  </option>
                                ))}
                              </NativeSelect>
                              {link.outdated && installActive && (
                                <p className="mt-1 text-xs text-amber-700 dark:text-amber-300">
                                  {t('applications.configurations.outdatedVersion', {
                                    current: link.currentVersionText ?? '—',
                                    latest: link.latestVersionText ?? '—',
                                  })}
                                </p>
                              )}
                            </td>
                            <td className="px-4 py-3 align-top">
                              {installActive ? (
                                <NativeSelect
                                  className="h-9 min-w-[100px]"
                                  value={link.showIcon ? '1' : '0'}
                                  onChange={(e) =>
                                    updateLink(link.configurationId, {
                                      showIcon: e.target.value === '1',
                                    })
                                  }
                                >
                                  <option value="1">{t('configurations.editor.showIconOption')}</option>
                                  <option value="0">{t('configurations.editor.hideIconOption')}</option>
                                </NativeSelect>
                              ) : (
                                <span className="text-muted-foreground">—</span>
                              )}
                            </td>
                            <td className="px-4 py-3 align-top">
                              {showIconActive ? (
                                <Input
                                  className="w-20"
                                  type="number"
                                  value={link.screenOrder ?? ''}
                                  onChange={(e) =>
                                    updateLink(link.configurationId, {
                                      screenOrder:
                                        e.target.value.trim() === ''
                                          ? undefined
                                          : Number(e.target.value),
                                    })
                                  }
                                />
                              ) : (
                                <span className="text-muted-foreground">—</span>
                              )}
                            </td>
                            <td className="px-4 py-3 align-top">
                              {showIconActive ? (
                                <Button
                                  type="button"
                                  variant="ghost"
                                  size="icon-xs"
                                  title={t('configurations.editor.appDetails.action')}
                                  onClick={() => setDetailsTarget(link)}
                                >
                                  <MoreHorizontal className="size-3.5" />
                                </Button>
                              ) : (
                                <span className="text-muted-foreground">—</span>
                              )}
                            </td>
                            <td className="px-4 py-3 align-top">
                              {link.configurationName ?? link.configurationId}
                            </td>
                          </tr>
                        )
                      })}
                    </tbody>
                  </table>
                </div>
              </div>
            )}
          </div>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              {t('common.cancel')}
            </Button>
            {canInstallAndUpgrade && (
              <Button
                type="button"
                variant="outline"
                disabled={updateMutation.isPending || isLoading || error != null || selectedCount === 0}
                onClick={() => void handleSave(true)}
              >
                {t('applications.configurations.installAndUpgrade')}
              </Button>
            )}
            <Button
              type="button"
              disabled={updateMutation.isPending || !application?.id || sortedLinks.length === 0}
              onClick={() => void handleSave()}
            >
              {updateMutation.isPending ? t('common.saving') : t('common.save')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ApplicationConfigurationDetailsDialog
        open={detailsTarget != null}
        onOpenChange={(nextOpen) => {
          if (!nextOpen) {
            setDetailsTarget(null)
          }
        }}
        configurationName={detailsTarget?.configurationName}
        link={detailsTarget}
        onSave={(updated) => {
          updateLink(updated.configurationId, updated)
          setDetailsTarget(null)
        }}
      />
    </>
  )
}
