import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { MessagesSquare, Plus } from 'lucide-react'
import { MessagingSendDialog } from '@/features/plugins/messaging/components/MessagingSendDialog'
import {
  useDeleteMessagingMutation,
  useMessagingMessagesQuery,
} from '@/features/plugins/messaging/hooks/use-messaging'
import type { MessagingMessage } from '@/features/plugins/messaging/api/messaging-api'
import { Button } from '@/components/ui/button'
import { ConfirmDeleteDialog } from '@/shared/components/ConfirmDeleteDialog'
import { formatTimestamp } from '@/shared/lib/format-timestamp'
import { ManagementList } from '@/shared/components/ManagementList'
import { PageContainer, PageHeader } from '@/shared/layout/page-layout'
import { toast } from 'sonner'

export function MessagingListPage() {
  const { t, i18n } = useTranslation()
  const [pageNum, setPageNum] = useState(1)
  const [searchDevice, setSearchDevice] = useState('')
  const [sendOpen, setSendOpen] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<MessagingMessage | null>(null)

  const { data, isLoading, error, refetch } = useMessagingMessagesQuery({
    pageNum,
    pageSize: 50,
    deviceFilter: searchDevice,
    sortValue: 'createTime',
  })
  const deleteMutation = useDeleteMessagingMutation()

  const handleSearch = useCallback((query: string) => {
    setPageNum(1)
    setSearchDevice(query)
  }, [])

  const handleDelete = async () => {
    if (!deleteTarget?.id) return
    try {
      await deleteMutation.mutateAsync(deleteTarget.id)
      toast.success(t('plugins.messaging.delete.success'))
      setDeleteTarget(null)
    } catch {
      toast.error(t('plugins.messaging.delete.error'))
    }
  }

  return (
    <PageContainer size="wide">
      <PageHeader title={t('plugins.messaging.title')} description={t('plugins.messaging.subtitle')}>
        <Button type="button" onClick={() => setSendOpen(true)}>
          <Plus className="mr-1 size-4" />
          {t('plugins.messaging.send')}
        </Button>
      </PageHeader>

      <ManagementList
        title={t('plugins.messaging.title')}
        icon={MessagesSquare}
        items={data?.items}
        isLoading={isLoading}
        error={error}
        errorLabel={t('common.loadError')}
        retry={refetch}
        emptyLabel={t('common.emptyList')}
        searchPlaceholder={t('plugins.messaging.filterDevice')}
        onSearch={handleSearch}
        pagination={{ pageNum, pageSize: 50, totalItems: data?.totalItemsCount ?? 0, onPageChange: setPageNum }}
        columns={[
          { label: t('plugins.messaging.columns.device'), render: (msg) => msg.deviceNumber ?? '—' },
          { label: t('plugins.messaging.columns.message'), render: (msg) => msg.message ?? '—' },
          { label: t('plugins.messaging.columns.time'), compact: true, render: (msg) => formatTimestamp(msg.createTime, i18n.language, true) },
        ]}
        deleteDisabled={(msg) => !msg.id}
        onDelete={setDeleteTarget}
      />

      <MessagingSendDialog open={sendOpen} onOpenChange={setSendOpen} />
      <ConfirmDeleteDialog
        open={deleteTarget != null}
        onOpenChange={(open) => !open && setDeleteTarget(null)}
        onConfirm={() => void handleDelete()}
        isPending={deleteMutation.isPending}
        title={t('plugins.messaging.delete.title')}
        description={t('plugins.messaging.delete.confirm')}
      />
    </PageContainer>
  )
}
