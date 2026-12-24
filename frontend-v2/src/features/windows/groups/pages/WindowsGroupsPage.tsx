import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Plus, Star, UsersRound } from 'lucide-react'
import { WindowsGroupFormDialog } from '@/features/windows/groups/components/WindowsGroupFormDialog'
import {
  useDeleteWindowsGroupMutation,
  useWindowsGroupsQuery,
} from '@/features/windows/groups/hooks/use-windows-groups'
import type { WindowsGroup } from '@/features/windows/groups/types/windows-group'
import { Badge } from '@/components/ui/badge'
import { WindowsDataList } from '@/features/windows/components/WindowsDataList'
import { Button } from '@/components/ui/button'
import { ConfirmDeleteDialog } from '@/shared/components/ConfirmDeleteDialog'
import { usePermissions } from '@/features/auth/hooks/use-permissions'
import { PageContainer, PageHeader } from '@/shared/layout/page-layout'
import { toast } from 'sonner'

function matchGroup(group: WindowsGroup, query: string): boolean {
  return (
    group.name.toLowerCase().includes(query) ||
    (group.description ?? '').toLowerCase().includes(query) ||
    (group.configurationName ?? '').toLowerCase().includes(query)
  )
}

export function WindowsGroupsPage() {
  const { t } = useTranslation()
  const { canMutate } = usePermissions()
  const { data, isLoading, error, refetch } = useWindowsGroupsQuery()
  const deleteMutation = useDeleteWindowsGroupMutation()

  const [formOpen, setFormOpen] = useState(false)
  const [editTarget, setEditTarget] = useState<WindowsGroup | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<WindowsGroup | null>(null)

  const openCreate = () => {
    setEditTarget(null)
    setFormOpen(true)
  }

  const openEdit = (group: WindowsGroup) => {
    setEditTarget(group)
    setFormOpen(true)
  }

  const handleDelete = async () => {
    if (!deleteTarget?.id) {
      return
    }

    try {
      await deleteMutation.mutateAsync(deleteTarget.id)
      toast.success(t('windowsGroups.delete.success'))
      setDeleteTarget(null)
    } catch {
      toast.error(t('windowsGroups.delete.error'))
    }
  }

  return (
    <PageContainer size="wide">
      <PageHeader title={t('windowsGroups.title')} description={t('windowsGroups.subtitle')}>
        {canMutate && (
          <Button type="button" onClick={openCreate}>
            <Plus className="size-4" />
            {t('windowsGroups.create')}
          </Button>
        )}
      </PageHeader>

      <WindowsDataList
        title={t('windowsGroups.title')}
        icon={UsersRound}
        items={data}
        isLoading={isLoading}
        error={error}
        errorLabel={t('windowsGroups.loadError')}
        retry={() => void refetch()}
        emptyLabel={t('windowsGroups.empty')}
        searchPlaceholder={t('windowsGroups.searchPlaceholder')}
        match={matchGroup}
        onEdit={canMutate ? openEdit : undefined}
        onDelete={canMutate ? setDeleteTarget : undefined}
        columns={[
          {
            label: t('windowsGroups.columns.name'),
            render: (group) => (
              <div className="flex flex-wrap items-center gap-2">
                {group.name}
                {group.isDefault && (
                  <Badge variant="secondary">
                    <Star className="size-3 fill-current" />
                    {t('windowsGroups.badge.default')}
                  </Badge>
                )}
              </div>
            ),
          },
          {
            label: t('windowsGroups.columns.description'),
            render: (group) => <p className="line-clamp-2">{group.description?.trim() || '—'}</p>,
          },
          { label: t('windowsGroups.columns.devices'), compact: true, render: (group) => group.deviceCount },
          {
            label: t('windowsGroups.columns.configuration'),
            render: (group) => group.configurationName?.trim() || t('windowsGroups.noConfiguration'),
          },
        ]}
      />

      <WindowsGroupFormDialog open={formOpen} onOpenChange={setFormOpen} group={editTarget} />

      <ConfirmDeleteDialog
        open={deleteTarget != null}
        onOpenChange={(open) => {
          if (!open) {
            setDeleteTarget(null)
          }
        }}
        title={t('windowsGroups.delete.title')}
        description={t('windowsGroups.delete.confirm', { name: deleteTarget?.name ?? '' })}
        isPending={deleteMutation.isPending}
        onConfirm={() => void handleDelete()}
      />
    </PageContainer>
  )
}
