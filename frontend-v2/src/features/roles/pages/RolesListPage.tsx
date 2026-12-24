import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Plus, ShieldCheck } from 'lucide-react'
import { RoleFormDialog } from '@/features/roles/components/RoleFormDialog'
import { AccessLevelBadge, PlatformScopeBadge } from '@/features/roles/components/RoleMatrixBadges'
import { useDeleteRoleMutation, useRolesWithMatrixQuery } from '@/features/roles/hooks/use-roles'
import type { RoleWithMatrix } from '@/features/roles/lib/role-matrix'
import { Button } from '@/components/ui/button'
import { ConfirmDeleteDialog } from '@/shared/components/ConfirmDeleteDialog'
import { ManagementList } from '@/shared/components/ManagementList'
import { PageContainer, PageHeader } from '@/shared/layout/page-layout'
import { toast } from 'sonner'

export function RolesListPage() {
  const { t } = useTranslation()
  const { roles, isLoading, error, matrixError, refetch } = useRolesWithMatrixQuery()
  const deleteMutation = useDeleteRoleMutation()

  const [formOpen, setFormOpen] = useState(false)
  const [editTarget, setEditTarget] = useState<RoleWithMatrix | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<RoleWithMatrix | null>(null)

  const openEdit = (role: RoleWithMatrix) => {
    setEditTarget(role)
    setFormOpen(true)
  }

  const handleDelete = async () => {
    if (!deleteTarget?.id) return
    try {
      await deleteMutation.mutateAsync(deleteTarget.id)
      toast.success(t('roles.delete.success'))
      setDeleteTarget(null)
    } catch {
      toast.error(t('roles.delete.error'))
    }
  }

  return (
    <PageContainer size="wide">
      <PageHeader title={t('roles.title')} description={t('roles.subtitle')}>
        <Button type="button" disabled={matrixError != null || isLoading} onClick={() => { setEditTarget(null); setFormOpen(true) }}>
          <Plus className="mr-1 size-4" />
          {t('roles.add')}
        </Button>
      </PageHeader>

      {matrixError != null && error == null && !isLoading && (
        <div role="alert" className="flex flex-wrap items-center gap-3 rounded-xl border border-amber-500/40 bg-amber-500/10 p-4">
          <p className="min-w-0 flex-1 text-sm text-amber-800 dark:text-amber-200">{t('roles.matrixLoadError')}</p>
          <Button type="button" variant="outline" onClick={() => void refetch()}>{t('common.retry')}</Button>
        </div>
      )}

      <ManagementList
        title={t('roles.title')}
        icon={ShieldCheck}
        items={roles}
        isLoading={isLoading}
        error={error}
        errorLabel={t('common.loadError')}
        retry={refetch}
        emptyLabel={t('common.emptyList')}
        searchPlaceholder={t('roles.searchPlaceholder')}
        match={(role, query) => [
          role.name, role.description, t(`roles.scope.${role.platformScope}`), t(`roles.level.${role.accessLevel}`),
        ].some((value) => value?.toLowerCase().includes(query))}
        columns={[
          { label: t('roles.columns.name'), render: (role) => role.name },
          { label: t('roles.columns.description'), render: (role) => role.description || '—' },
          { label: t('roles.columns.platform'), render: (role) => <PlatformScopeBadge scope={role.platformScope} /> },
          { label: t('roles.columns.accessLevel'), render: (role) => <AccessLevelBadge level={role.accessLevel} /> },
          { label: t('roles.columns.permissions'), compact: true, render: (role) => role.permissions?.length ?? 0 },
        ]}
        onOpen={matrixError ? undefined : openEdit}
        onEdit={matrixError ? undefined : openEdit}
        onDelete={setDeleteTarget}
        deleteDisabled={(role) => Boolean(role.superAdmin || !role.id)}
      />

      <RoleFormDialog matrixUnavailable={matrixError != null} open={formOpen} onOpenChange={setFormOpen} role={editTarget} onSaved={() => void refetch()} />
      <ConfirmDeleteDialog
        open={deleteTarget != null}
        onOpenChange={(open) => { if (!open) setDeleteTarget(null) }}
        title={t('roles.delete.title')}
        description={t('roles.delete.confirm', { name: deleteTarget?.name ?? '' })}
        isPending={deleteMutation.isPending}
        onConfirm={() => void handleDelete()}
      />
    </PageContainer>
  )
}
