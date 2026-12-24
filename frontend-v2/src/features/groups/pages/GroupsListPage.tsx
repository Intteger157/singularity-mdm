import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Users, Plus } from 'lucide-react'
import { GroupFormDialog } from '@/features/groups/components/GroupFormDialog'
import { useDeleteGroupMutation, useGroupsQuery } from '@/features/groups/hooks/use-groups'
import type { DeviceGroup } from '@/features/groups/api/groups-api'
import { Button } from '@/components/ui/button'
import { ConfirmDeleteDialog } from '@/shared/components/ConfirmDeleteDialog'
import { ManagementList } from '@/shared/components/ManagementList'
import { PageContainer, PageHeader } from '@/shared/layout/page-layout'
import { toast } from 'sonner'

const matchGroup = (group: DeviceGroup, query: string): boolean =>
  group.name.toLowerCase().includes(query)

export function GroupsListPage() {
  const { t } = useTranslation()
  const { data, isLoading, error, refetch } = useGroupsQuery()
  const deleteMutation = useDeleteGroupMutation()

  const [formOpen, setFormOpen] = useState(false)
  const [editTarget, setEditTarget] = useState<DeviceGroup | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<DeviceGroup | null>(null)

  const openAdd = () => {
    setEditTarget(null)
    setFormOpen(true)
  }

  const openEdit = (group: DeviceGroup) => {
    setEditTarget(group)
    setFormOpen(true)
  }

  const handleDelete = async () => {
    if (!deleteTarget?.id) {
      return
    }

    try {
      await deleteMutation.mutateAsync(deleteTarget.id)
      toast.success(t('groups.delete.success'))
      setDeleteTarget(null)
    } catch {
      toast.error(t('groups.delete.error'))
    }
  }

  return (
    <PageContainer size="wide">
      <PageHeader title={t('groups.title')} description={t('groups.subtitle')}>
        <Button type="button" onClick={openAdd}>
          <Plus />
          {t('groups.add')}
        </Button>
      </PageHeader>

      <ManagementList
        title={t('groups.title')}
        icon={Users}
        items={data}
        isLoading={isLoading}
        error={error}
        errorLabel={t('common.loadError')}
        retry={refetch}
        emptyLabel={t('common.emptyList')}
        searchPlaceholder={t('groups.searchPlaceholder')}
        match={matchGroup}
        columns={[{ label: t('groups.columns.name'), render: (group) => group.name }]}
        onOpen={openEdit}
        onEdit={openEdit}
        onDelete={setDeleteTarget}
      />

      <GroupFormDialog open={formOpen} onOpenChange={setFormOpen} group={editTarget} />

      <ConfirmDeleteDialog
        open={deleteTarget != null}
        onOpenChange={(open) => {
          if (!open) {
            setDeleteTarget(null)
          }
        }}
        title={t('groups.delete.title')}
        description={t('groups.delete.confirm', { name: deleteTarget?.name ?? '' })}
        isPending={deleteMutation.isPending}
        onConfirm={() => void handleDelete()}
      />
    </PageContainer>
  )
}
