import { Link } from '@tanstack/react-router'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Package, Layers, List, Plus } from 'lucide-react'
import { ApplicationConfigurationsDialog } from '@/features/applications/components/ApplicationConfigurationsDialog'
import { ApplicationFormDialog } from '@/features/applications/components/ApplicationFormDialog'
import {
  useApplicationsQuery,
  useDeleteApplicationMutation,
} from '@/features/applications/hooks/use-applications'
import type { Application } from '@/features/applications/api/applications-api'
import {
  setShowSystemAppsPreference,
} from '@/features/configurations/utils/configuration-app-utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ConfirmDeleteDialog } from '@/shared/components/ConfirmDeleteDialog'
import { ManagementList } from '@/shared/components/ManagementList'
import { PageContainer, PageHeader } from '@/shared/layout/page-layout'
import { toast } from 'sonner'

const SHOW_SYSTEM_APPS_KEY = 'HMDM_showSystemApps'

function getApplicationsShowSystemAppsPreference(): boolean {
  if (typeof window === 'undefined') {
    return false
  }
  const stored = window.localStorage.getItem(SHOW_SYSTEM_APPS_KEY)
  if (stored == null) {
    return false
  }
  return stored === 'true'
}

const matchApplication = (application: Application, query: string): boolean =>
  application.name.toLowerCase().includes(query) ||
  (application.pkg ?? '').toLowerCase().includes(query)

function canManageApplication(application: Application): boolean {
  if (!application.commonApplication) {
    return true
  }
  return Boolean(application.customerId)
}

function versionLink(app: Application, label: string) {
  return app.id == null ? label : (
    <Link className="hover:underline" to="/applications/$applicationId" params={{ applicationId: String(app.id) }}>
      {label}
    </Link>
  )
}

export function ApplicationsListPage() {
  const { t } = useTranslation()
  const { data, isLoading, error, refetch } = useApplicationsQuery()
  const deleteMutation = useDeleteApplicationMutation()

  const [deleteTarget, setDeleteTarget] = useState<Application | null>(null)
  const [assignTarget, setAssignTarget] = useState<Application | null>(null)
  const [addOpen, setAddOpen] = useState(false)
  const [showSystemApps, setShowSystemApps] = useState(getApplicationsShowSystemAppsPreference)

  const filteredData = useMemo(() => {
    const apps = data ?? []
    if (showSystemApps) {
      return apps
    }
    return apps.filter((app) => !app.system)
  }, [data, showSystemApps])

  const handleShowSystemAppsChange = (checked: boolean) => {
    setShowSystemApps(checked)
    setShowSystemAppsPreference(checked)
  }

  const handleDelete = async () => {
    if (!deleteTarget?.id) {
      return
    }

    try {
      await deleteMutation.mutateAsync(deleteTarget.id)
      toast.success(t('applications.delete.success'))
      setDeleteTarget(null)
    } catch {
      toast.error(
        deleteTarget.deletionProhibited
          ? t('applications.delete.inUse')
          : t('applications.delete.error')
      )
    }
  }

  return (
    <PageContainer size="wide">
      <PageHeader title={t('applications.title')} description={t('applications.subtitle')}>
        <Button type="button" onClick={() => setAddOpen(true)}>
          <Plus className="size-4" />
          {t('applications.add')}
        </Button>
      </PageHeader>

      <ManagementList
        title={t('applications.title')}
        icon={Package}
        items={filteredData}
        isLoading={isLoading}
        error={error}
        errorLabel={t('common.loadError')}
        retry={refetch}
        emptyLabel={t('common.emptyList')}
        searchPlaceholder={t('applications.searchPlaceholder')}
        match={matchApplication}
        toolbar={
          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox" className="size-4 accent-primary"
              checked={showSystemApps} onChange={(e) => handleShowSystemAppsChange(e.target.checked)}
            />
            {t('configurations.editor.showSystemApps')}
          </label>
        }
        columns={[
          { label: t('applications.columns.name'), render: (app) => versionLink(app, app.name) },
          { label: t('applications.columns.pkg'), render: (app) => <code className="text-xs">{app.pkg || '—'}</code> },
          { label: t('applications.columns.version'), render: (app) => versionLink(app, app.version ?? '—') },
          {
            label: t('applications.columns.type'),
            render: (app) => app.system || app.commonApplication ? (
              <Badge variant="secondary">{t(app.system ? 'applications.badges.system' : 'applications.badges.common')}</Badge>
            ) : '—',
          },
        ]}
        actions={(app) => app.id != null && (
          <>
            <Button
              type="button" variant="ghost" size="icon"
              title={t('applications.configurations.action')} aria-label={t('applications.configurations.action')}
              onClick={() => setAssignTarget(app)}
            >
              <List />
            </Button>
            <Button
              type="button" variant="ghost" size="icon" nativeButton={false}
              title={t('applications.versions.open')} aria-label={t('applications.versions.open')}
              render={<Link to="/applications/$applicationId" params={{ applicationId: String(app.id) }} />}
            >
              <Layers />
            </Button>
          </>
        )}
        deleteDisabled={(app) => !canManageApplication(app) || !app.id}
        deleteTitle={(app) => !canManageApplication(app)
          ? t('applications.delete.commonApp')
          : t(app.deletionProhibited ? 'applications.delete.inUse' : 'common.delete')
        }
        onDelete={setDeleteTarget}
      />

      <ApplicationFormDialog
        open={addOpen}
        onOpenChange={setAddOpen}
        closeOnSave
        onSavedApplication={() => {
          void refetch()
        }}
      />

      <ApplicationConfigurationsDialog
        open={assignTarget != null}
        onOpenChange={(open) => {
          if (!open) {
            setAssignTarget(null)
          }
        }}
        application={assignTarget}
      />

      <ConfirmDeleteDialog
        open={deleteTarget != null}
        onOpenChange={(open) => {
          if (!open) {
            setDeleteTarget(null)
          }
        }}
        title={t('applications.delete.title')}
        description={
          deleteTarget?.deletionProhibited
            ? t('applications.delete.inUseConfirm', { name: deleteTarget?.name ?? '' })
            : t('applications.delete.confirm', { name: deleteTarget?.name ?? '' })
        }
        isPending={deleteMutation.isPending}
        onConfirm={() => void handleDelete()}
      />
    </PageContainer>
  )
}
