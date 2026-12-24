import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Plus, Terminal } from 'lucide-react'
import { PowerShellScriptFormSheet } from '@/features/windows/scripts/components/PowerShellScriptFormSheet'
import {
  useDeletePowerShellScriptMutation,
  usePowerShellScriptsQuery,
} from '@/features/windows/scripts/hooks/use-windows-scripts'
import type { PowerShellScript } from '@/features/windows/scripts/types/powershell-script'
import { WindowsDataList } from '@/features/windows/components/WindowsDataList'
import { formatWindowsTimestamp } from '@/features/windows/lib/format-windows-timestamp'
import { Button } from '@/components/ui/button'
import { ConfirmDeleteDialog } from '@/shared/components/ConfirmDeleteDialog'
import { usePermissions } from '@/features/auth/hooks/use-permissions'
import { PageContainer, PageHeader } from '@/shared/layout/page-layout'
import { toast } from 'sonner'

function matchScript(script: PowerShellScript, query: string) {
  return script.name.toLowerCase().includes(query) || (script.description ?? '').toLowerCase().includes(query)
}

export function WindowsScriptsPage() {
  const { t, i18n } = useTranslation()
  const { canMutate, canDeleteCritical } = usePermissions()
  const { data, isLoading, error, refetch } = usePowerShellScriptsQuery()
  const deleteMutation = useDeletePowerShellScriptMutation()

  const [formOpen, setFormOpen] = useState(false)
  const [editTarget, setEditTarget] = useState<PowerShellScript | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<PowerShellScript | null>(null)

  const handleDelete = async () => {
    if (!deleteTarget) {
      return
    }
    try {
      await deleteMutation.mutateAsync(deleteTarget.id)
      toast.success(t('windowsScripts.delete.success'))
      setDeleteTarget(null)
    } catch {
      toast.error(t('windowsScripts.delete.error'))
    }
  }

  return (
    <PageContainer size="wide">
      <PageHeader title={t('windowsScripts.title')} description={t('windowsScripts.description')}>
        {canMutate && (
          <Button
            type="button"
            onClick={() => {
              setEditTarget(null)
              setFormOpen(true)
            }}
          >
            <Plus className="size-4" />
            {t('windowsScripts.create')}
          </Button>
        )}
      </PageHeader>

      <WindowsDataList
        title={t('windowsScripts.title')}
        icon={Terminal}
        items={data}
        isLoading={isLoading}
        error={error}
        errorLabel={t('windowsScripts.loadError')}
        retry={() => void refetch()}
        emptyLabel={t('windowsScripts.empty')}
        searchPlaceholder={t('windowsScripts.searchPlaceholder')}
        match={matchScript}
        onEdit={canMutate ? (script) => {
          setEditTarget(script)
          setFormOpen(true)
        } : undefined}
        onDelete={canMutate && canDeleteCritical ? setDeleteTarget : undefined}
        columns={[
          { label: t('windowsScripts.columns.name'), render: (script) => script.name },
          {
            label: t('windowsScripts.columns.description'),
            render: (script) => <p className="line-clamp-2">{script.description || '—'}</p>,
          },
          {
            label: t('windowsScripts.columns.context'),
            render: (script) => script.executionContext === 'User'
              ? t('windowsScripts.form.contextUser')
              : t('windowsScripts.form.contextSystem'),
          },
          {
            label: t('windowsScripts.columns.updated'),
            compact: true,
            render: (script) => formatWindowsTimestamp(script.updatedAt, i18n.language),
          },
        ]}
      />

      <PowerShellScriptFormSheet
        open={formOpen}
        onOpenChange={(open) => {
          setFormOpen(open)
          if (!open) {
            setEditTarget(null)
          }
        }}
        script={editTarget}
      />

      <ConfirmDeleteDialog
        open={deleteTarget != null}
        onOpenChange={(open) => {
          if (!open) {
            setDeleteTarget(null)
          }
        }}
        title={t('windowsScripts.delete.title')}
        description={t('windowsScripts.delete.confirm', { name: deleteTarget?.name ?? '' })}
        isPending={deleteMutation.isPending}
        onConfirm={() => void handleDelete()}
      />
    </PageContainer>
  )
}
