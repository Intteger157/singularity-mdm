import { useEffect, useState } from 'react'
import { SecretInput } from '@/shared/components/SecretInput'
import { useTranslation } from 'react-i18next'
import {
  useDeviceRemoteSettingsQuery,
  useUpdateDeviceRemoteSettingsMutation,
} from '@/features/plugins/deviceremote/hooks/use-deviceremote'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { PAGE_FLAT_CARD_CLASS, PageContainer, PageHeader } from '@/shared/layout/page-layout'
import { toast } from 'sonner'

export function RemoteControlSettingsPage() {
  const { t } = useTranslation()
  const { data, isLoading, error, refetch } = useDeviceRemoteSettingsQuery()
  const updateMutation = useUpdateDeviceRemoteSettingsMutation()
  const [serverUrl, setServerUrl] = useState('')
  const [serverSecret, setServerSecret] = useState('')

  useEffect(() => {
    if (data) {
      setServerUrl(data.serverUrl ?? '')
      setServerSecret(data.serverSecret ?? '')
    }
  }, [data])

  const handleSave = async () => {
    if (!serverUrl.trim()) {
      toast.error(t('plugins.deviceremote.settings.urlRequired'))
      return
    }
    try {
      await updateMutation.mutateAsync({ serverUrl: serverUrl.trim(), serverSecret })
      toast.success(t('plugins.deviceremote.settings.saved'))
    } catch {
      toast.error(t('plugins.deviceremote.settings.error'))
    }
  }

  if (error) {
    return (
      <PageContainer>
        <PageHeader title={t('nav.remoteControl')} />
        <div role="alert" className="space-y-3 rounded-xl border bg-card p-6 text-center">
          <p className="text-sm text-destructive">{t('common.loadError')}</p>
          <Button type="button" variant="outline" onClick={() => void refetch()}>{t('common.retry')}</Button>
        </div>
      </PageContainer>
    )
  }

  if (isLoading) {
    return (
      <PageContainer>
        <p className="text-sm text-muted-foreground">{t('common.loading')}</p>
      </PageContainer>
    )
  }

  return (
    <PageContainer>
      <PageHeader
        title={t('nav.remoteControl')}
        description={t('plugins.deviceremote.settings.subtitle')}
      />
      <Card className={PAGE_FLAT_CARD_CLASS}>
        <CardHeader><CardTitle>{t('plugins.deviceremote.settings.title')}</CardTitle></CardHeader>
        <CardContent className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="remote-server-url">{t('plugins.deviceremote.settings.serverUrl')}</Label>
            <Input id="remote-server-url" value={serverUrl} onChange={(e) => setServerUrl(e.target.value)} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="remote-server-secret">{t('plugins.deviceremote.settings.serverSecret')}</Label>
            <SecretInput
              id="remote-server-secret" value={serverSecret}
              autoComplete="off" onChange={(e) => setServerSecret(e.target.value)}
            />
          </div>
          <Button type="button" disabled={updateMutation.isPending || !serverUrl.trim()} onClick={() => void handleSave()}>
            {t('common.save')}
          </Button>
        </CardContent>
      </Card>
    </PageContainer>
  )
}
