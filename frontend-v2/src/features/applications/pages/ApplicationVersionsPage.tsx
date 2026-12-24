import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { ArrowLeft, Layers, Plus } from 'lucide-react'
import { ApplicationFormDialog } from '@/features/applications/components/ApplicationFormDialog'
import { openAppVersionUpgradePrompt } from '@/features/applications/store/app-version-upgrade-store'
import {
  useApplicationQuery,
  useApplicationVersionsQuery,
  useDeleteApplicationVersionMutation,
} from '@/features/applications/hooks/use-applications'
import type { ApplicationVersion } from '@/features/applications/api/applications-api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ConfirmDeleteDialog } from '@/shared/components/ConfirmDeleteDialog'
import { ManagementList } from '@/shared/components/ManagementList'
import { PageContainer } from '@/shared/layout/page-layout'
import { toast } from 'sonner'

interface ApplicationVersionsPageProps {
  applicationId: number
}

function VersionUrlCell({ version }: { version: ApplicationVersion }) {
  const { t } = useTranslation()

  if (version.split) {
    return (
      <div className="space-y-1 text-xs">
        <div>
          <span className="text-muted-foreground">arm64:</span>{' '}
          {version.urlArm64 ?? (
            <span className="text-amber-700 dark:text-amber-300">
              {t('applications.versions.noApk')}
            </span>
          )}
        </div>
        <div>
          <span className="text-muted-foreground">armeabi:</span>{' '}
          {version.urlArmeabi ?? (
            <span className="text-amber-700 dark:text-amber-300">
              {t('applications.versions.noApk')}
            </span>
          )}
        </div>
      </div>
    )
  }

  return <span className="break-all text-xs">{version.url ?? '—'}</span>
}

export function ApplicationVersionsPage({ applicationId }: ApplicationVersionsPageProps) {
  const { t } = useTranslation()
  const { data: application, isLoading: appLoading, error: appError } =
    useApplicationQuery(applicationId)
  const {
    data: versions,
    isLoading: versionsLoading,
    error: versionsError,
    refetch,
  } = useApplicationVersionsQuery(applicationId)
  const deleteMutation = useDeleteApplicationVersionMutation(applicationId)

  const [addOpen, setAddOpen] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<ApplicationVersion | null>(null)

  const latestVersionId = application?.latestVersion

  const handleDeleteVersion = async () => {
    if (!deleteTarget?.id) {
      return
    }

    try {
      await deleteMutation.mutateAsync(deleteTarget.id)
      toast.success(t('applications.versions.deleteSuccess'))
      setDeleteTarget(null)
    } catch {
      toast.error(
        deleteTarget.deletionProhibited
          ? t('applications.versions.deleteInUse')
          : t('applications.versions.deleteError')
      )
    }
  }

  if (appLoading) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="h-48 w-full" />
      </div>
    )
  }

  if (appError != null || !application) {
    return (
      <div className="rounded-lg border border-destructive/40 bg-card p-8 text-center">
        <p className="text-sm text-destructive">{t('common.loadError')}</p>
        <Button type="button" variant="outline" className="mt-3" nativeButton={false} render={<Link to="/applications" />}>
          {t('applications.versions.backToList')}
        </Button>
      </div>
    )
  }

  const sortedVersions = [...(versions ?? [])].sort((a, b) => {
    const codeA = a.versionCode ?? 0
    const codeB = b.versionCode ?? 0
    if (codeA !== codeB) {
      return codeB - codeA
    }
    return (b.version ?? '').localeCompare(a.version ?? '')
  })

  return (
    <PageContainer size="wide">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div className="flex min-w-0 items-center gap-3">
          <Button type="button" variant="ghost" size="icon-sm" aria-label={t('applications.versions.backToList')} nativeButton={false} render={<Link to="/applications" />}>
            <ArrowLeft className="size-4" />
          </Button>
          <div className="min-w-0 wrap-anywhere">
            <h1 className="text-xl font-semibold tracking-tight">{application.name}</h1>
            <p className="mt-0.5 font-mono text-sm text-muted-foreground">{application.pkg ?? '—'}</p>
          </div>
        </div>
        {application.type !== 'web' && (
          <Button type="button" onClick={() => setAddOpen(true)}>
            <Plus className="size-4" />
            {t('applications.versions.addVersion')}
          </Button>
        )}
      </div>

      <p className="text-sm text-muted-foreground">{t('applications.versions.description')}</p>

      <ManagementList
        title={application.name}
        icon={Layers}
        items={sortedVersions}
        isLoading={versionsLoading}
        error={versionsError}
        errorLabel={t('common.loadError')}
        retry={refetch}
        emptyLabel={t('applications.versions.empty')}
        searchPlaceholder={t('applications.versions.search')}
        match={(version, query) => [version.version, version.versionCode, version.url, version.urlArm64, version.urlArmeabi]
          .some((value) => String(value ?? '').toLowerCase().includes(query))}
        columns={[
          {
            label: t('applications.columns.version'),
            render: (version) => (
              <>
                <div className="flex flex-wrap items-center gap-2">
                  {version.version ?? '—'}
                  {version.id != null && version.id === latestVersionId && (
                    <Badge variant="secondary">{t('applications.versions.latest')}</Badge>
                  )}
                </div>
                {version.id != null && (
                  <span className="text-xs text-muted-foreground">
                    {t('applications.versions.versionId', { id: version.id })}
                  </span>
                )}
              </>
            ),
          },
          { label: t('applications.versions.versionCode'), render: (version) => version.versionCode || '—' },
          { label: t('applications.versions.urlColumn'), render: (version) => <VersionUrlCell version={version} /> },
        ]}
        onDelete={setDeleteTarget}
        deleteDisabled={(version) => !version.id}
        deleteTitle={(version) => t(version.deletionProhibited ? 'applications.versions.deleteInUse' : 'common.delete')}
      />

      <ApplicationFormDialog
        open={addOpen}
        onOpenChange={setAddOpen}
        closeOnSave
        parentApplication={application}
        onSavedApplication={(app) => {
          void refetch()
          if (app.id != null) {
            openAppVersionUpgradePrompt({
              application: { ...application, ...app, id: app.id },
              versionLabel: app.version ?? '—',
            })
          }
        }}
      />

      <ConfirmDeleteDialog
        open={deleteTarget != null}
        onOpenChange={(open) => {
          if (!open) {
            setDeleteTarget(null)
          }
        }}
        title={t('applications.versions.deleteTitle')}
        description={
          deleteTarget?.deletionProhibited
            ? t('applications.versions.deleteInUseConfirm', {
                version: deleteTarget.version ?? '',
              })
            : t('applications.versions.deleteConfirm', { version: deleteTarget?.version ?? '' })
        }
        isPending={deleteMutation.isPending}
        onConfirm={() => void handleDeleteVersion()}
      />
    </PageContainer>
  )
}
