import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { SlidersHorizontal, Copy, Plus, Settings2 } from 'lucide-react'
import { ConfigurationCopyDialog } from '@/features/configurations/components/ConfigurationCopyDialog'
import {
  useConfigurationsQuery,
  useDeleteConfigurationMutation,
} from '@/features/configurations/hooks/use-configurations'
import type { Configuration } from '@/features/configurations/api/configurations-api'
import { Button } from '@/components/ui/button'
import { ConfirmDeleteDialog } from '@/shared/components/ConfirmDeleteDialog'
import { ManagementList } from '@/shared/components/ManagementList'
import { PageContainer, PageHeader } from '@/shared/layout/page-layout'
import { usePermissions } from '@/features/auth/hooks/use-permissions'
import { toast } from 'sonner'

const matchConfiguration = (configuration: Configuration, query: string): boolean =>
  configuration.name.toLowerCase().includes(query) ||
  (configuration.description ?? '').toLowerCase().includes(query)

export function ConfigurationsListPage() {
  const { t } = useTranslation()
  const { isAdministrator } = usePermissions()
  const { data, isLoading, error, refetch } = useConfigurationsQuery()
  const deleteMutation = useDeleteConfigurationMutation()

  const [copyTarget, setCopyTarget] = useState<Configuration | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<Configuration | null>(null)

  const handleDelete = async () => {
    if (!deleteTarget?.id) {
      return
    }

    try {
      await deleteMutation.mutateAsync(deleteTarget.id)
      toast.success(t('configurations.delete.success'))
      setDeleteTarget(null)
    } catch {
      toast.error(t('configurations.delete.error'))
    }
  }

  return (
    <PageContainer size="wide">
      <PageHeader
        title={t('configurations.title')} description={t('configurations.subtitle')}
        className="sm:flex-col sm:items-start lg:flex-row lg:items-end"
      >
        {isAdministrator && (
          <Button type="button" variant="outline" nativeButton={false} render={<Link to="/configurations/defaults" />}>
            <Settings2 />
            {t('configurations.defaults.action')}
          </Button>
        )}
        <Button type="button" nativeButton={false} render={<Link to="/configurations/new" />}>
          <Plus />
          {t('configurations.add')}
        </Button>
      </PageHeader>

      <ManagementList
        title={t('configurations.title')}
        icon={SlidersHorizontal}
        items={data}
        isLoading={isLoading}
        error={error}
        errorLabel={t('common.loadError')}
        retry={refetch}
        emptyLabel={t('common.emptyList')}
        searchPlaceholder={t('configurations.searchPlaceholder')}
        match={matchConfiguration}
        columns={[
          {
            label: t('configurations.columns.name'),
            render: (item) => (
              <Link className="hover:underline" to="/configurations/$configId" params={{ configId: String(item.id) }}>
                {item.name}
              </Link>
            ),
          },
          { label: t('configurations.columns.description'), render: (item) => item.description || '—' },
          { label: t('configurations.columns.qrCodeKey'), render: (item) => item.qrCodeKey ?? '—' },
        ]}
        editLink={(item) => <Link to="/configurations/$configId" params={{ configId: String(item.id) }} />}
        actions={(item) => (
          <Button
            type="button" variant="ghost" size="icon"
            title={t('configurations.copy.action')} aria-label={t('configurations.copy.action')}
            onClick={() => setCopyTarget(item)}
          >
            <Copy />
          </Button>
        )}
        onDelete={setDeleteTarget}
      />

      <ConfigurationCopyDialog
        open={copyTarget != null}
        onOpenChange={(open) => {
          if (!open) {
            setCopyTarget(null)
          }
        }}
        configuration={copyTarget}
      />

      <ConfirmDeleteDialog
        open={deleteTarget != null}
        onOpenChange={(open) => {
          if (!open) {
            setDeleteTarget(null)
          }
        }}
        title={t('configurations.delete.title')}
        description={t('configurations.delete.confirm', { name: deleteTarget?.name ?? '' })}
        isPending={deleteMutation.isPending}
        onConfirm={() => void handleDelete()}
      />
    </PageContainer>
  )
}
