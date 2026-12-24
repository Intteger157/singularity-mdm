import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import axios from 'axios'
import { FolderOpen, Loader2, TriangleAlert, Upload } from 'lucide-react'
import { formatUploadBytes } from '@/features/windows/applications/utils/installer-upload'
import {
  useDeleteStoredFileMutation,
  useStoredFilesQuery,
} from '@/features/windows/files/hooks/use-windows-files'
import {
  selectIsGlobalUploading,
  useGlobalUploadStore,
} from '@/features/upload/store/global-upload-store'
import type { StoredFile } from '@/features/windows/files/types/stored-file'
import { WindowsDataList } from '@/features/windows/components/WindowsDataList'
import { formatWindowsTimestamp } from '@/features/windows/lib/format-windows-timestamp'
import { Button } from '@/components/ui/button'
import { ConfirmDeleteDialog } from '@/shared/components/ConfirmDeleteDialog'
import { getWindowsApiErrorMessage } from '@/features/windows/applications/utils/app-catalog-errors'
import { usePermissions } from '@/features/auth/hooks/use-permissions'
import { PageContainer, PageHeader } from '@/shared/layout/page-layout'
import { toast } from 'sonner'

function matchFile(file: StoredFile, query: string) {
  return file.originalName.toLowerCase().includes(query) || file.sha256.toLowerCase().includes(query)
}

export function WindowsFilesPage() {
  const { t, i18n } = useTranslation()
  const { canMutate } = usePermissions()
  const { data, isLoading, error, refetch } = useStoredFilesQuery()
  const deleteMutation = useDeleteStoredFileMutation()
  const fileInputRef = useRef<HTMLInputElement>(null)
  const startStoredFileUpload = useGlobalUploadStore((state) => state.startStoredFileUpload)
  const isUploading = useGlobalUploadStore(selectIsGlobalUploading)
  const [deleteTarget, setDeleteTarget] = useState<StoredFile | null>(null)
  const [isForceDeleteRequired, setIsForceDeleteRequired] = useState(false)

  const resetFileInput = () => {
    if (fileInputRef.current) {
      fileInputRef.current.value = ''
    }
  }

  const resetDeleteDialog = () => {
    setDeleteTarget(null)
    setIsForceDeleteRequired(false)
  }

  const isStoredFileInUseError = (error: unknown): boolean => {
    if (!axios.isAxiosError(error)) {
      return false
    }
    if (error.response?.status === 409) {
      return true
    }
    const message = getWindowsApiErrorMessage(error, '')
    return /configuration deployments?/i.test(message)
  }

  const handleDelete = async () => {
    if (!deleteTarget) {
      return
    }
    try {
      await deleteMutation.mutateAsync({
        id: deleteTarget.id,
        force: isForceDeleteRequired,
      })
      toast.success(
        isForceDeleteRequired
          ? t('windowsFiles.delete.forceSuccess')
          : t('windowsFiles.delete.success'),
      )
      resetDeleteDialog()
    } catch (error: unknown) {
      if (!isForceDeleteRequired && isStoredFileInUseError(error)) {
        setIsForceDeleteRequired(true)
        return
      }
      toast.error(getWindowsApiErrorMessage(error, t('windowsFiles.delete.error')))
    }
  }

  return (
    <PageContainer size="wide">
      <PageHeader title={t('windowsFiles.title')} description={t('windowsFiles.description')}>
        <div className="flex items-center gap-2">
          <input
            ref={fileInputRef}
            type="file"
            className="hidden"
            disabled={isUploading}
            onChange={(event) => {
              const file = event.target.files?.[0]
              if (file) {
                startStoredFileUpload(file)
                resetFileInput()
              }
            }}
          />
          {canMutate && (
            <Button
              type="button"
              disabled={isUploading}
              onClick={() => fileInputRef.current?.click()}
            >
              {isUploading ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <Upload className="size-4" />
              )}
              {t('windowsFiles.upload.button')}
            </Button>
          )}
        </div>
      </PageHeader>

      <WindowsDataList
        title={t('windowsFiles.title')}
        icon={FolderOpen}
        items={data}
        isLoading={isLoading}
        error={error}
        errorLabel={t('windowsFiles.loadError')}
        retry={() => void refetch()}
        emptyLabel={t('windowsFiles.empty')}
        searchPlaceholder={t('windowsFiles.searchPlaceholder')}
        match={matchFile}
        onDelete={canMutate ? setDeleteTarget : undefined}
        columns={[
          { label: t('windowsFiles.columns.name'), render: (file) => file.originalName },
          { label: t('windowsFiles.columns.size'), compact: true, render: (file) => formatUploadBytes(file.sizeBytes) },
          {
            label: t('windowsFiles.columns.uploaded'),
            compact: true,
            render: (file) => formatWindowsTimestamp(file.uploadDate, i18n.language),
          },
          {
            label: t('windowsFiles.columns.sha256'),
            compact: true,
            render: (file) => <span className="font-mono text-xs" title={file.sha256}>{file.sha256.slice(0, 12)}…</span>,
          },
        ]}
      />

      <ConfirmDeleteDialog
        open={deleteTarget != null}
        onOpenChange={(open) => {
          if (!open) {
            resetDeleteDialog()
          }
        }}
        title={t('windowsFiles.delete.title')}
        description={
          isForceDeleteRequired
            ? t('windowsFiles.delete.forceConfirm')
            : t('windowsFiles.delete.confirm', { name: deleteTarget?.originalName ?? '' })
        }
        descriptionClassName={isForceDeleteRequired ? 'text-destructive' : undefined}
        leadingIcon={
          isForceDeleteRequired ? <TriangleAlert className="size-4 text-destructive" /> : undefined
        }
        confirmLabel={
          isForceDeleteRequired ? t('windowsFiles.delete.forceButton') : undefined
        }
        isPending={deleteMutation.isPending}
        onConfirm={() => void handleDelete()}
      />
    </PageContainer>
  )
}
