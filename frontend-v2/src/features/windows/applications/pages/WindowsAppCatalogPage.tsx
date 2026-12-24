import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Package, Plus } from 'lucide-react'
import { ApplicationEditSheet } from '@/features/windows/applications/components/ApplicationEditSheet'
import { SoftwareAppFormSheet } from '@/features/windows/applications/components/SoftwareAppFormSheet'
import {
  useDeleteSoftwareAppMutation,
  useSoftwareAppsQuery,
} from '@/features/windows/applications/hooks/use-windows-software-apps'
import type { SoftwareApp } from '@/features/windows/applications/types/software-app'
import { getLatestVersion } from '@/features/windows/applications/types/software-app'
import { WindowsDataList } from '@/features/windows/components/WindowsDataList'
import { formatWindowsTimestamp } from '@/features/windows/lib/format-windows-timestamp'
import { Button } from '@/components/ui/button'
import { ConfirmDeleteDialog } from '@/shared/components/ConfirmDeleteDialog'
import { usePermissions } from '@/features/auth/hooks/use-permissions'
import { PageContainer, PageHeader } from '@/shared/layout/page-layout'
import { toast } from 'sonner'

function matchApp(app: SoftwareApp, query: string): boolean {
  const latest = getLatestVersion(app)
  return (
    app.name.toLowerCase().includes(query) ||
    (app.latestVersion ?? '').toLowerCase().includes(query) ||
    (app.publisher ?? '').toLowerCase().includes(query) ||
    (latest?.downloadUrl ?? '').toLowerCase().includes(query) ||
    (latest?.wingetId ?? '').toLowerCase().includes(query)
  )
}

export function WindowsAppCatalogPage() {
  const { t, i18n } = useTranslation()
  const { canMutate, canDeleteCritical } = usePermissions()
  const { data, isLoading, error, refetch } = useSoftwareAppsQuery()
  const deleteMutation = useDeleteSoftwareAppMutation()

  const [createOpen, setCreateOpen] = useState(false)
  const [editAppId, setEditAppId] = useState<number | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<SoftwareApp | null>(null)

  const handleDelete = async () => {
    if (!deleteTarget?.id) {
      return
    }

    try {
      await deleteMutation.mutateAsync(deleteTarget.id)
      toast.success(t('windowsAppCatalog.delete.success'))
      setDeleteTarget(null)
    } catch {
      toast.error(t('windowsAppCatalog.delete.error'))
    }
  }

  return (
    <PageContainer size="wide">
      <PageHeader title={t('windowsAppCatalog.title')} description={t('windowsAppCatalog.subtitle')}>
        {canMutate && (
          <Button type="button" onClick={() => setCreateOpen(true)}>
            <Plus className="size-4" />
            {t('windowsAppCatalog.createApp')}
          </Button>
        )}
      </PageHeader>

      <WindowsDataList
        title={t('windowsAppCatalog.title')}
        icon={Package}
        items={data}
        isLoading={isLoading}
        error={error}
        errorLabel={t('common.loadError')}
        retry={() => void refetch()}
        emptyLabel={t('windowsAppCatalog.empty')}
        searchPlaceholder={t('windowsAppCatalog.searchPlaceholder')}
        match={matchApp}
        onOpen={(app) => setEditAppId(app.id)}
        onEdit={canMutate ? (app) => setEditAppId(app.id) : undefined}
        onDelete={canMutate && canDeleteCritical ? setDeleteTarget : undefined}
        columns={[
          {
            label: t('windowsAppCatalog.columns.name'),
            render: (app) => {
              const latest = getLatestVersion(app)
              const publisher = app.publisher || (latest?.appType === 'winget' && latest.wingetId)
              return (
                <>
                  {app.name}
                  {publisher && <p className="mt-1 text-xs font-normal text-muted-foreground">{publisher}</p>}
                </>
              )
            },
          },
          { label: t('windowsAppCatalog.columns.version'), render: (app) => app.latestVersion || '—' },
          {
            label: t('windowsAppCatalog.columns.versionsCount'),
            compact: true,
            render: (app) => app.versions.length,
          },
          {
            label: t('windowsAppCatalog.columns.updated'),
            compact: true,
            render: (app) => formatWindowsTimestamp(getLatestVersion(app)?.uploadedAt ?? app.createdAt, i18n.language),
          },
        ]}
      />

      <SoftwareAppFormSheet
        open={createOpen}
        onOpenChange={setCreateOpen}
        onCreated={(appId) => setEditAppId(appId)}
      />
      <ApplicationEditSheet open={editAppId != null} onOpenChange={(open) => !open && setEditAppId(null)} appId={editAppId} />

      <ConfirmDeleteDialog
        open={deleteTarget != null}
        onOpenChange={(open) => {
          if (!open) {
            setDeleteTarget(null)
          }
        }}
        title={t('windowsAppCatalog.delete.title')}
        description={t('windowsAppCatalog.delete.description', { name: deleteTarget?.name ?? '' })}
        confirmLabel={t('common.delete')}
        confirmVariant="destructive"
        isPending={deleteMutation.isPending}
        onConfirm={() => void handleDelete()}
      />
    </PageContainer>
  )
}
