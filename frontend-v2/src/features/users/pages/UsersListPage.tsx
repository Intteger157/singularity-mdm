import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Plus, Users } from 'lucide-react'
import { UserFormDialog } from '@/features/users/components/UserFormDialog'
import { useDeleteUserMutation, useUsersQuery } from '@/features/users/hooks/use-users'
import type { UserAccount } from '@/features/users/api/users-api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ConfirmDeleteDialog } from '@/shared/components/ConfirmDeleteDialog'
import { ManagementList } from '@/shared/components/ManagementList'
import { PageContainer, PageHeader } from '@/shared/layout/page-layout'
import { toast } from 'sonner'

const matchUser = (user: UserAccount, query: string): boolean =>
  user.login.toLowerCase().includes(query) ||
  (user.name ?? '').toLowerCase().includes(query) ||
  (user.email ?? '').toLowerCase().includes(query) ||
  (user.userRole?.name ?? '').toLowerCase().includes(query)

export function UsersListPage() {
  const { t } = useTranslation()
  const { data, isLoading, error, refetch } = useUsersQuery()
  const deleteMutation = useDeleteUserMutation()

  const [formOpen, setFormOpen] = useState(false)
  const [editTarget, setEditTarget] = useState<UserAccount | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<UserAccount | null>(null)

  const openAdd = () => {
    setEditTarget(null)
    setFormOpen(true)
  }

  const openEdit = (user: UserAccount) => {
    setEditTarget(user)
    setFormOpen(true)
  }

  const handleDelete = async () => {
    if (!deleteTarget?.id) {
      return
    }

    try {
      await deleteMutation.mutateAsync(deleteTarget.id)
      toast.success(t('users.delete.success'))
      setDeleteTarget(null)
    } catch {
      toast.error(t('users.delete.error'))
    }
  }

  return (
    <PageContainer size="wide">
      <PageHeader title={t('users.title')} description={t('users.subtitle')}>
        <Button type="button" onClick={openAdd}>
          <Plus />
          {t('users.add')}
        </Button>
      </PageHeader>

      <ManagementList
        title={t('users.title')}
        icon={Users}
        items={data}
        isLoading={isLoading}
        error={error}
        errorLabel={t('common.loadError')}
        retry={refetch}
        emptyLabel={t('common.emptyList')}
        searchPlaceholder={t('users.searchPlaceholder')}
        match={matchUser}
        columns={[
          { label: t('users.columns.login'), render: (user) => user.login },
          { label: t('users.columns.name'), render: (user) => user.name || '—' },
          { label: t('users.columns.email'), render: (user) => user.email || '—' },
          {
            label: t('users.columns.role'),
            render: (user) => user.userRole?.name
              ? <Badge variant="secondary" className="max-w-full whitespace-normal">{user.userRole.name}</Badge>
              : '—',
          },
        ]}
        onOpen={openEdit}
        onEdit={openEdit}
        onDelete={setDeleteTarget}
        deleteDisabled={(user) => !user.id}
      />

      <UserFormDialog open={formOpen} onOpenChange={setFormOpen} user={editTarget} />

      <ConfirmDeleteDialog
        open={deleteTarget != null}
        onOpenChange={(open) => {
          if (!open) {
            setDeleteTarget(null)
          }
        }}
        title={t('users.delete.title')}
        description={t('users.delete.confirm', { login: deleteTarget?.login ?? '' })}
        isPending={deleteMutation.isPending}
        onConfirm={() => void handleDelete()}
      />
    </PageContainer>
  )
}
