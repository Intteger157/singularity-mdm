import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { Plus, SlidersHorizontal, Star } from 'lucide-react'
import {
  useDeleteWindowsConfigProfileMutation,
  useWindowsConfigProfilesQuery,
} from '@/features/windows/configurations/hooks/use-windows-config-profiles'
import type { WindowsConfigProfile } from '@/features/windows/configurations/types/config-profile'
import { Badge } from '@/components/ui/badge'
import { WindowsStatusBadge } from '@/features/windows/components/WindowsStatusBadge'
import { WindowsDataList } from '@/features/windows/components/WindowsDataList'
import { formatWindowsTimestamp } from '@/features/windows/lib/format-windows-timestamp'
import { Button } from '@/components/ui/button'
import { ConfirmDeleteDialog } from '@/shared/components/ConfirmDeleteDialog'
import { usePermissions } from '@/features/auth/hooks/use-permissions'
import { PageContainer, PageHeader } from '@/shared/layout/page-layout'
import { toast } from 'sonner'

function matchProfile(profile: WindowsConfigProfile, query: string): boolean {
  return (
    profile.name.toLowerCase().includes(query) ||
    (profile.description ?? '').toLowerCase().includes(query)
  )
}

export function WindowsConfigurationsPage() {
  const { t, i18n } = useTranslation()
  const { canMutate, canDeleteCritical } = usePermissions()
  const { data, isLoading, error, refetch } = useWindowsConfigProfilesQuery()
  const deleteMutation = useDeleteWindowsConfigProfileMutation()

  const [deleteTarget, setDeleteTarget] = useState<WindowsConfigProfile | null>(null)

  const handleDelete = async () => {
    if (!deleteTarget?.id) {
      return
    }

    try {
      await deleteMutation.mutateAsync(deleteTarget.id)
      toast.success(t('windowsConfigurations.delete.success'))
      setDeleteTarget(null)
    } catch {
      toast.error(t('windowsConfigurations.delete.error'))
    }
  }

  return (
    <PageContainer size="wide">
      <PageHeader title={t('windowsConfigurations.title')} description={t('windowsConfigurations.subtitle')}>
        {canMutate && (
          <Button nativeButton={false} render={<Link to="/windows/configurations/new" />}>
            <Plus className="size-4" />
            {t('windowsConfigurations.createProfile')}
          </Button>
        )}
      </PageHeader>

      <WindowsDataList
        title={t('windowsConfigurations.title')}
        icon={SlidersHorizontal}
        items={data}
        isLoading={isLoading}
        error={error}
        errorLabel={t('common.loadError')}
        retry={() => void refetch()}
        emptyLabel={t('windowsConfigurations.empty')}
        searchPlaceholder={t('windowsConfigurations.searchPlaceholder')}
        match={matchProfile}
        editLink={canMutate ? (profile) => (
          <Link to="/windows/configurations/$profileId" params={{ profileId: String(profile.id) }} />
        ) : undefined}
        onDelete={canMutate && canDeleteCritical ? setDeleteTarget : undefined}
        columns={[
          {
            label: t('windowsConfigurations.columns.name'),
            render: (profile) => (
              <>
                <div className="flex flex-wrap items-center gap-2">
                  {profile.name}
                  {profile.isDefault && (
                    <Badge variant="secondary">
                      <Star className="size-3 fill-current" />
                      {t('windowsConfigurations.badge.default')}
                    </Badge>
                  )}
                  {profile.isPostEnrollmentDefault && (
                    <Badge variant="secondary">{t('windowsConfigurations.badge.postEnrollmentDefault')}</Badge>
                  )}
                </div>
                {profile.description && (
                  <p className="mt-1 line-clamp-2 text-xs font-normal text-muted-foreground">{profile.description}</p>
                )}
              </>
            ),
          },
          {
            label: t('windowsConfigurations.columns.status'),
            render: (profile) => (
              <WindowsStatusBadge active={profile.isActive}>
                {t(profile.isActive ? 'windowsConfigurations.status.active' : 'windowsConfigurations.status.draft')}
              </WindowsStatusBadge>
            ),
          },
          {
            label: t('windowsConfigurations.columns.lastUpdated'),
            compact: true,
            render: (profile) => formatWindowsTimestamp(profile.updatedAt, i18n.language),
          },
        ]}
      />

      <ConfirmDeleteDialog
        open={deleteTarget != null}
        onOpenChange={(open) => {
          if (!open) {
            setDeleteTarget(null)
          }
        }}
        title={t('windowsConfigurations.delete.title')}
        description={t('windowsConfigurations.delete.description', { name: deleteTarget?.name ?? '' })}
        confirmLabel={t('common.delete')}
        confirmVariant="destructive"
        isPending={deleteMutation.isPending}
        onConfirm={() => void handleDelete()}
      />
    </PageContainer>
  )
}
