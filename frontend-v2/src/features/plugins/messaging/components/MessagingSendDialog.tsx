import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useConfigurationsQuery } from '@/features/configurations/hooks/use-configurations'
import { useGroupsQuery } from '@/features/groups/hooks/use-groups'
import { useSendMessagingMutation } from '@/features/plugins/messaging/hooks/use-messaging'
import type { MessagingSendRequest } from '@/features/plugins/messaging/api/messaging-api'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { RecipientSelect } from '@/features/plugins/RecipientSelect'
import { Label } from '@/components/ui/label'
import { FormSelect } from '@/shared/components/FormSelect'
import { toast } from 'sonner'

interface MessagingSendDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  defaultDeviceNumber?: string
}

export function MessagingSendDialog({
  open,
  onOpenChange,
  defaultDeviceNumber,
}: MessagingSendDialogProps) {
  const { t } = useTranslation()
  const sendMutation = useSendMessagingMutation()
  const groupsQuery = useGroupsQuery()
  const configsQuery = useConfigurationsQuery()

  const [scope, setScope] = useState<MessagingSendRequest['scope']>('device')
  const [deviceNumber, setDeviceNumber] = useState('')
  const [groupId, setGroupId] = useState<number>(0)
  const [configurationId, setConfigurationId] = useState<number>(0)
  const [message, setMessage] = useState('')

  useEffect(() => {
    if (open) {
      setScope('device')
      setDeviceNumber(defaultDeviceNumber ?? '')
      setGroupId(0)
      setConfigurationId(0)
      setMessage('')
    }
  }, [open, defaultDeviceNumber])

  const handleSend = async () => {
    if (scope === 'device' && !deviceNumber.trim()) {
      toast.error(t('plugins.messaging.error.emptyDevice'))
      return
    }
    if (scope === 'group' && !groupId) {
      toast.error(t('plugins.messaging.error.emptyGroup'))
      return
    }
    if (scope === 'configuration' && !configurationId) {
      toast.error(t('plugins.messaging.error.emptyConfiguration'))
      return
    }
    if (!message.trim()) {
      toast.error(t('plugins.messaging.error.emptyMessage'))
      return
    }

    try {
      await sendMutation.mutateAsync({
        scope,
        deviceNumber: scope === 'device' ? deviceNumber.trim() : undefined,
        groupId: scope === 'group' ? groupId : undefined,
        configurationId: scope === 'configuration' ? configurationId : undefined,
        message: message.trim(),
      })
      toast.success(t('plugins.messaging.sendSuccess'))
      onOpenChange(false)
    } catch {
      toast.error(t('plugins.messaging.sendError'))
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto wrap-anywhere sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('plugins.messaging.sendTitle')}</DialogTitle>
          <DialogDescription>{t('plugins.messaging.sendDescription')}</DialogDescription>
        </DialogHeader>

        <div className="space-y-4">
          <FormSelect
            id="messaging-scope"
            label={t('plugins.messaging.scope')}
            value={scope}
            onChange={(v) => setScope(v as MessagingSendRequest['scope'])}
            options={[
              { value: 'device', label: t('plugins.messaging.scopeDevice') },
              { value: 'group', label: t('plugins.messaging.scopeGroup') },
              { value: 'configuration', label: t('plugins.messaging.scopeConfiguration') },
            ]}
          />

          {scope === 'device' && (
            <div className="space-y-2">
              <Label htmlFor="messaging-device">{t('plugins.messaging.columns.device')}</Label>
              <Input id="messaging-device" value={deviceNumber} onChange={(e) => setDeviceNumber(e.target.value)} />
            </div>
          )}

          {scope === 'group' && (
            <RecipientSelect
              id="messaging-group"
              label={t('plugins.messaging.group')}
              placeholder={t('plugins.messaging.error.emptyGroup')}
              value={groupId}
              onChange={setGroupId}
              query={groupsQuery}
            />
          )}

          {scope === 'configuration' && (
            <RecipientSelect
              id="messaging-config"
              label={t('plugins.messaging.configuration')}
              placeholder={t('plugins.messaging.error.emptyConfiguration')}
              value={configurationId}
              onChange={setConfigurationId}
              query={configsQuery}
            />
          )}

          <div className="space-y-2">
            <Label htmlFor="messaging-text">{t('plugins.messaging.columns.message')}</Label>
            <Textarea className="min-h-24" id="messaging-text" value={message} onChange={(e) => setMessage(e.target.value)} />
          </div>
        </div>

        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="button" disabled={sendMutation.isPending} onClick={() => void handleSend()}>
            {t('plugins.messaging.send')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
