import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { FolderOpen, Link2, List, Plus } from 'lucide-react'
import { FileConfigurationsDialog } from '@/features/files/components/FileConfigurationsDialog'
import { FileFormDialog } from '@/features/files/components/FileFormDialog'
import { formatFileSize } from '@/features/files/api/files-api'
import { useDeleteFileMutation, useFilesQuery } from '@/features/files/hooks/use-files'
import type { FileEntry } from '@/features/files/api/files-api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ConfirmDeleteDialog } from '@/shared/components/ConfirmDeleteDialog'
import { formatTimestamp } from '@/shared/lib/format-timestamp'
import { ManagementList } from '@/shared/components/ManagementList'
import { PageContainer, PageHeader } from '@/shared/layout/page-layout'
import { toast } from 'sonner'

const isFileInUse = (file: FileEntry) =>
  Boolean(file.usedByConfigurations?.length || file.usedByIcons?.length)

export function FilesListPage() {
  const { t, i18n } = useTranslation()
  const [searchValue, setSearchValue] = useState('')
  const { data, isLoading, error, refetch } = useFilesQuery(searchValue)
  const deleteMutation = useDeleteFileMutation()

  const [deleteTarget, setDeleteTarget] = useState<FileEntry | null>(null)
  const [formOpen, setFormOpen] = useState(false)
  const [editTarget, setEditTarget] = useState<FileEntry | null>(null)
  const [assignTarget, setAssignTarget] = useState<FileEntry | null>(null)

  const handleDelete = async () => {
    if (!deleteTarget) {
      return
    }

    try {
      await deleteMutation.mutateAsync(deleteTarget)
      toast.success(t('files.delete.success'))
      setDeleteTarget(null)
    } catch {
      toast.error(t('files.delete.error'))
    }
  }

  const handleCopyLink = async (file: FileEntry) => {
    if (!file.url) {
      return
    }
    try {
      await navigator.clipboard.writeText(file.url)
      toast.success(t('files.copyLink.success'))
    } catch {
      toast.error(t('files.copyLink.error'))
    }
  }

  return (
    <PageContainer size="wide">
      <PageHeader title={t('files.title')} description={t('files.subtitle')}>
        <Button
          type="button"
          onClick={() => {
            setEditTarget(null)
            setFormOpen(true)
          }}
        >
          <Plus className="mr-1 size-4" />
          {t('files.add')}
        </Button>
      </PageHeader>

      <ManagementList
        title={t('files.title')}
        icon={FolderOpen}
        items={data}
        isLoading={isLoading}
        error={error}
        errorLabel={t('common.loadError')}
        retry={refetch}
        emptyLabel={t('common.emptyList')}
        searchPlaceholder={t('files.searchPlaceholder')}
        onSearch={setSearchValue}
        columns={[
          { label: t('files.columns.path'), render: (file) => <code className="text-xs">{file.filePath ?? file.url ?? '—'}</code> },
          { label: t('files.columns.description'), render: (file) => file.description || '—' },
          { label: t('files.columns.size'), compact: true, render: (file) => formatFileSize(file.size) },
          { label: t('files.columns.uploaded'), compact: true, render: (file) => formatTimestamp(file.uploadTime, i18n.language) },
          {
            label: t('files.columns.type'),
            render: (file) => (
              <div className="flex flex-wrap gap-1">
                <Badge variant="secondary">{t(file.external ? 'files.badges.external' : 'files.badges.local')}</Badge>
                {isFileInUse(file) && <Badge variant="outline">{t('files.badges.inUse')}</Badge>}
              </div>
            ),
          },
        ]}
        onEdit={(file) => {
          setEditTarget(file)
          setFormOpen(true)
        }}
        actions={(file) => (
          <>
            {file.url && (
              <Button
                type="button" variant="ghost" size="icon"
                title={t('files.copyLink.action')} aria-label={t('files.copyLink.action')}
                onClick={() => void handleCopyLink(file)}
              >
                <Link2 />
              </Button>
            )}
            <Button
              type="button" variant="ghost" size="icon"
              title={t('files.configurations.action')} aria-label={t('files.configurations.action')}
              disabled={!file.id} onClick={() => setAssignTarget(file)}
            >
              <List />
            </Button>
          </>
        )}
        deleteDisabled={isFileInUse}
        onDelete={setDeleteTarget}
      />

      <FileFormDialog
        open={formOpen}
        onOpenChange={setFormOpen}
        file={editTarget}
        onSaved={() => void refetch()}
      />

      <FileConfigurationsDialog
        open={assignTarget != null}
        onOpenChange={(open) => {
          if (!open) {
            setAssignTarget(null)
          }
        }}
        file={assignTarget}
      />

      <ConfirmDeleteDialog
        open={deleteTarget != null}
        onOpenChange={(open) => {
          if (!open) {
            setDeleteTarget(null)
          }
        }}
        title={t('files.delete.title')}
        description={t('files.delete.confirm', {
          name: deleteTarget?.filePath ?? deleteTarget?.description ?? '',
        })}
        isPending={deleteMutation.isPending}
        onConfirm={() => void handleDelete()}
      />
    </PageContainer>
  )
}
