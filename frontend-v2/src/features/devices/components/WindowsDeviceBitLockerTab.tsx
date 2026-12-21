import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Eye, EyeOff, Key, Shield } from 'lucide-react'
import { toast } from 'sonner'
import { usePermissions } from '@/features/auth/hooks/use-permissions'
import { revealWindowsBitLockerRecovery } from '@/features/windows/api/windows-api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import type { DeviceView } from '@/shared/api/types/device'

interface WindowsDeviceBitLockerTabProps {
  device: DeviceView
}

export function WindowsDeviceBitLockerTab({ device }: WindowsDeviceBitLockerTabProps) {
  const { t } = useTranslation()
  const { canUsePrivilegedTools } = usePermissions()
  const [recoveryKey, setRecoveryKey] = useState('')
  const [loading, setLoading] = useState(false)

  async function toggleRecoveryKey() {
    if (recoveryKey) {
      setRecoveryKey('')
      return
    }

    setLoading(true)
    try {
      setRecoveryKey(await revealWindowsBitLockerRecovery(device.number))
    } catch {
      toast.error(t('deviceDetail.actions.error'))
    } finally {
      setLoading(false)
    }
  }

  return (
    <Card className="w-full">
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <Shield className="size-4" />
          {t('deviceDetail.bitlocker.title')}
        </CardTitle>
        <CardDescription>{t('deviceDetail.bitlocker.description')}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-sm text-muted-foreground">{t('deviceDetail.bitlocker.statusLabel')}</span>
          <Badge variant={device.bitlockerStatus === 'on' ? 'default' : 'outline'}>
            {t(`deviceDetail.bitlocker.status.${device.bitlockerStatus ?? 'unknown'}`)}
          </Badge>
        </div>

        {device.hasBitLockerRecovery && canUsePrivilegedTools ? (
          <div className="space-y-3 rounded-lg border p-4">
            <div className="flex items-center gap-2 text-sm font-medium">
              <Key className="size-4 text-muted-foreground" />
              {t('deviceDetail.bitlocker.recoveryKey')}
            </div>
            <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              {recoveryKey && (
                <p className="font-mono text-sm leading-relaxed break-all">{recoveryKey}</p>
              )}
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="shrink-0"
                disabled={loading}
                onClick={() => void toggleRecoveryKey()}
              >
                {recoveryKey ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
                {recoveryKey ? t('deviceDetail.bitlocker.hideKey') : t('deviceDetail.bitlocker.showKey')}
              </Button>
            </div>
          </div>
        ) : !device.hasBitLockerRecovery ? (
          <p className="text-sm text-muted-foreground">{t('deviceDetail.bitlocker.noKey')}</p>
        ) : null}
      </CardContent>
    </Card>
  )
}
