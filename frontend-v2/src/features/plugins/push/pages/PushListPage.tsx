import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Send, Plus } from 'lucide-react'
import { PushSendDialog } from '@/features/plugins/push/components/PushSendDialog'
import { useDeletePushMutation, usePushMessagesQuery } from '@/features/plugins/push/hooks/use-push'
import type { PushMessage } from '@/features/plugins/push/api/push-api'
import { Button } from '@/components/ui/button'
import { ConfirmDeleteDialog } from '@/shared/components/ConfirmDeleteDialog'
import { formatTimestamp } from '@/shared/lib/format-timestamp'
import { ManagementList } from '@/shared/components/ManagementList'
import { PageContainer, PageHeader } from '@/shared/layout/page-layout'
import { toast } from 'sonner'

export function PushListPage() {
  const { t, i18n } = useTranslation()
  const [pageNum, setPageNum] = useState(1)
  const [searchDevice, setSearchDevice] = useState('')
  const [sendOpen, setSendOpen] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<PushMessage | null>(null)

  const { data, isLoading, error, refetch } = usePushMessagesQuery({
    pageNum,
    pageSize: 50,
    deviceFilter: searchDevice,
    sortValue: 'createTime',
  })
  const deleteMutation = useDeletePushMutation()

  const handleSearch = useCallback((query: string) => {
    setPageNum(1)
    setSearchDevice(query)
  }, [])

  const handleDelete = async () => {
    if (!deleteTarget?.id) return
    try {
      await deleteMutation.mutateAsync(deleteTarget.id)
      toast.success(t('plugins.push.delete.success'))
      setDeleteTarget(null)
    } catch {
      toast.error(t('plugins.push.delete.error'))
    }
  }

  return (
    <PageContainer size="wide">
      <PageHeader title={t('plugins.push.title')} description={t('plugins.push.subtitle')}>
        <Button type="button" onClick={() => setSendOpen(true)}>
          <Plus className="mr-1 size-4" />
          {t('plugins.push.send')}
        </Button>
      </PageHeader>

      <ManagementList
        title={t('plugins.push.title')}
        icon={Send}
        items={data?.items}
        isLoading={isLoading}
        error={error}
        errorLabel={t('common.loadError')}
        retry={refetch}
        emptyLabel={t('common.emptyList')}
        searchPlaceholder={t('plugins.push.filterDevice')}
        onSearch={handleSearch}
        pagination={{ pageNum, pageSize: 50, totalItems: data?.totalItemsCount ?? 0, onPageChange: setPageNum }}
        columns={[
          { label: t('plugins.push.columns.device'), render: (msg) => msg.deviceNumber ?? '—' },
          { label: t('plugins.push.columns.type'), render: (msg) => msg.messageType ?? '—' },
          { label: t('plugins.push.columns.payload'), render: (msg) => msg.payload ?? '—' },
          { label: t('plugins.push.columns.time'), compact: true, render: (msg) => formatTimestamp(msg.createTime, i18n.language, true) },
        ]}
        deleteDisabled={(msg) => !msg.id}
        onDelete={setDeleteTarget}
      />

      <PushSendDialog open={sendOpen} onOpenChange={setSendOpen} />
      <ConfirmDeleteDialog
        open={deleteTarget != null}
        onOpenChange={(open) => !open && setDeleteTarget(null)}
        onConfirm={() => void handleDelete()}
        isPending={deleteMutation.isPending}
        title={t('plugins.push.delete.title')}
        description={t('plugins.push.delete.confirm')}
      />
    </PageContainer>
  )
}
