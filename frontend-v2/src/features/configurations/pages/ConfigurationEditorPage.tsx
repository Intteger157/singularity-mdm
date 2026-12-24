import { useEffect, useState } from 'react'
import { Link, useNavigate } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { ArrowLeft, FolderOpen, Package, Palette, Settings2, Shield, SlidersHorizontal } from 'lucide-react'
import { ConfigurationAppSettingsTab } from '@/features/configurations/components/editor/ConfigurationAppSettingsTab'
import { ConfigurationApplicationsTab } from '@/features/configurations/components/editor/ConfigurationApplicationsTab'
import { ConfigurationCommonTab } from '@/features/configurations/components/editor/ConfigurationCommonTab'
import { ConfigurationDesignTab } from '@/features/configurations/components/editor/ConfigurationDesignTab'
import { ConfigurationFilesTab } from '@/features/configurations/components/editor/ConfigurationFilesTab'
import { ConfigurationMdmTab } from '@/features/configurations/components/editor/ConfigurationMdmTab'
import {
  useConfigurationApplicationsQuery,
  useConfigurationQuery,
  useUpsertConfigurationMutation,
} from '@/features/configurations/hooks/use-configurations'
import type { ConfigurationEditorDraft } from '@/features/configurations/types/configuration'
import type { ConfigurationApplication } from '@/features/configurations/types/configuration'
import {
  findConfigAppByUsedVersionId,
  isAssignedConfigurationApp,
} from '@/features/configurations/utils/configuration-app-utils'
import {
  createEmptyConfigurationDraft,
  normalizeConfigurationFromApi,
  prepareConfigurationForSave,
  validateConfigurationDraft,
} from '@/features/configurations/utils/configuration-normalize'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent } from '@/components/ui/tabs'
import { ManagementTabs } from '@/shared/components/ManagementTabs'
import { PageContainer } from '@/shared/layout/page-layout'
import { toast } from 'sonner'

interface ConfigurationEditorPageProps {
  configId?: number
  isNew?: boolean
}

export function ConfigurationEditorPage({ configId, isNew = false }: ConfigurationEditorPageProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { data: configuration, isLoading, error } = useConfigurationQuery(isNew ? undefined : configId)
  const { data: configurationApplications, isLoading: appsLoading, error: appsError, refetch: refetchApps } =
    useConfigurationApplicationsQuery(isNew ? undefined : configId)
  const upsertMutation = useUpsertConfigurationMutation()

  const [draft, setDraft] = useState<ConfigurationEditorDraft | null>(isNew ? createEmptyConfigurationDraft() : null)
  const [applications, setApplications] = useState<ConfigurationApplication[]>([])

  useEffect(() => {
    if (isNew) {
      setDraft(createEmptyConfigurationDraft())
      setApplications([])
      return
    }

    if (configuration) {
      setDraft(normalizeConfigurationFromApi(configuration))
    }
  }, [configuration, isNew])

  useEffect(() => {
    if (isNew) {
      return
    }

    if (configurationApplications) {
      setApplications(configurationApplications)
    }
  }, [configurationApplications, isNew])

  const handleChange = (patch: Partial<ConfigurationEditorDraft>) => {
    setDraft((prev) => (prev ? { ...prev, ...patch } : prev))
  }

  const handleApplicationsChange = (nextApplications: ConfigurationApplication[]) => {
    setApplications(nextApplications)
    setDraft((prev) => (prev ? { ...prev, applications: nextApplications } : prev))
  }

  const handleSave = async () => {
    if (!draft) {
      return
    }

    const mainAppSelected =
      draft.mainAppId != null && draft.mainAppId > 0
    const contentAppSelected =
      draft.contentAppId != null && draft.contentAppId > 0

    const validationError = validateConfigurationDraft(draft, {
      mainAppSelected,
      contentAppSelected,
    })
    if (validationError) {
      toast.error(t(validationError))
      return
    }

    const payload = prepareConfigurationForSave(
      {
        ...draft,
        applications,
      },
      { mainAppSelected, contentAppSelected }
    )

    if (
      mainAppSelected &&
      !payload.applications?.some(
        (app) => app.action === 1 && app.usedVersionId === payload.mainAppId
      )
    ) {
      toast.error(t('configurations.editor.invalidMainApp'))
      return
    }

    if (
      contentAppSelected &&
      !payload.applications?.some(
        (app) => app.action === 1 && app.usedVersionId === payload.contentAppId
      )
    ) {
      toast.error(t('configurations.editor.invalidContentApp'))
      return
    }

    try {
      const saved = await upsertMutation.mutateAsync(payload)
      setDraft(normalizeConfigurationFromApi(saved))
      toast.success(t('configurations.editor.saved'))

      if (isNew && saved.id) {
        void navigate({
          to: '/configurations/$configId',
          params: { configId: String(saved.id) },
          replace: true,
        })
      }
    } catch {
      toast.error(t('configurations.editor.saveError'))
    }
  }

  if (!isNew && (isLoading || appsLoading)) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="h-64 w-full" />
      </div>
    )
  }

  if (!isNew && (error != null || appsError != null || !configuration || !draft)) {
    return (
      <div className="rounded-lg border border-destructive/40 bg-card p-8 text-center">
        <p className="text-sm text-destructive">{t('common.loadError')}</p>
        <Button type="button" variant="outline" className="mt-3" nativeButton={false} render={<Link to="/configurations" />}>
          {t('configurations.editor.backToList')}
        </Button>
      </div>
    )
  }

  if (!draft) {
    return null
  }

  const mainApp = findConfigAppByUsedVersionId(applications, draft.mainAppId ?? undefined)
  const pageTitle = isNew
    ? t('configurations.editor.newTitle')
    : draft.name.trim() || t('configurations.editor.newTitle')

  return (
    <PageContainer>
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div className="flex min-w-0 items-center gap-3">
          <Button type="button" variant="ghost" size="icon-sm" aria-label={t('configurations.editor.backToList')} nativeButton={false} render={<Link to="/configurations" />}>
            <ArrowLeft className="size-4" />
          </Button>
          <div className="min-w-0 wrap-anywhere">
            <h1 className="text-xl font-semibold tracking-tight">{pageTitle}</h1>
            <p className="mt-0.5 text-sm text-muted-foreground">
              {isNew ? t('configurations.editor.newSubtitle') : t('configurations.editor.subtitle')}
            </p>
            {!mainApp && (
              <p className="text-xs text-amber-700 dark:text-amber-300">
                {t('configurations.editor.noMainAppWarning')}
              </p>
            )}
          </div>
        </div>
        <Button
          type="button"
          disabled={upsertMutation.isPending || !draft.name.trim()}
          onClick={() => void handleSave()}
        >
          {upsertMutation.isPending ? t('common.saving') : t('common.save')}
        </Button>
      </div>

      <Tabs defaultValue="common">
        <ManagementTabs
          label={pageTitle}
          tabs={[
            { value: 'common', label: t('configurations.editor.tabs.common'), icon: SlidersHorizontal },
            { value: 'design', label: t('configurations.editor.tabs.design'), icon: Palette },
            {
              value: 'applications', label: t('configurations.editor.tabs.applications'), icon: Package,
              count: applications.filter(isAssignedConfigurationApp).length,
            },
            { value: 'mdm', label: t('configurations.editor.tabs.mdm'), icon: Shield },
            {
              value: 'appSettings', label: t('configurations.editor.tabs.appSettings'), icon: Settings2,
              count: draft.applicationSettings?.length,
            },
            { value: 'files', label: t('configurations.editor.tabs.files'), icon: FolderOpen, count: draft.files?.length },
          ]}
        />

        <TabsContent value="common">
          <ConfigurationCommonTab draft={draft} onChange={handleChange} />
        </TabsContent>
        <TabsContent value="design">
          <ConfigurationDesignTab draft={draft} onChange={handleChange} />
        </TabsContent>
        <TabsContent value="applications">
          <ConfigurationApplicationsTab
            configId={draft.id}
            draft={draft}
            applications={applications}
            onChange={handleChange}
            onApplicationsChange={handleApplicationsChange}
            onApplicationsReload={() => void refetchApps()}
          />
        </TabsContent>
        <TabsContent value="mdm">
          <ConfigurationMdmTab
            draft={draft}
            applications={applications}
            onChange={handleChange}
            onApplicationsChange={handleApplicationsChange}
          />
        </TabsContent>
        <TabsContent value="appSettings">
          <ConfigurationAppSettingsTab
            draft={draft}
            applications={applications}
            onChange={handleChange}
          />
        </TabsContent>
        <TabsContent value="files">
          <ConfigurationFilesTab draft={draft} onChange={handleChange} />
        </TabsContent>
      </Tabs>
    </PageContainer>
  )
}
