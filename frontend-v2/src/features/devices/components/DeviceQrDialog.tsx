import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { AlertCircle, Copy, Loader2 } from 'lucide-react'
import { buildDeviceQrCodePublicUrl } from '@/features/devices/api/devices-api'
import { useDeviceQrCode } from '@/features/devices/hooks/use-device-qr-code'
import { DEVICE_ENROLLMENT_QR_SIZE } from '@/features/devices/lib/enrollment-qr-size'
import { copyTextToClipboard } from '@/shared/lib/copy-to-clipboard'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { toast } from 'sonner'

interface DeviceQrDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  deviceNumber: string
  deviceName?: string
  qrCodeKey?: string
}

function QrCallout({ message }: { message: string }) {
  return (
    <div
      className="flex gap-3 rounded-lg border border-amber-500/30 bg-amber-500/10 p-4 text-sm text-amber-950 dark:text-amber-100"
      role="alert"
    >
      <AlertCircle className="size-5 shrink-0 text-amber-600 dark:text-amber-400" />
      <p>{message}</p>
    </div>
  )
}

export function DeviceQrDialog({
  open,
  onOpenChange,
  deviceNumber,
  deviceName,
  qrCodeKey,
}: DeviceQrDialogProps) {
  const { t } = useTranslation()
  const hasQrCodeKey = qrCodeKey != null && qrCodeKey.length > 0

  const { data: blob, isLoading, isError } = useDeviceQrCode(
    qrCodeKey,
    deviceNumber,
    open,
    DEVICE_ENROLLMENT_QR_SIZE,
  )

  const [objectUrl, setObjectUrl] = useState<string | null>(null)

  useEffect(() => {
    if (!blob) {
      setObjectUrl(null)
      return undefined
    }

    const url = URL.createObjectURL(blob)
    setObjectUrl(url)

    return () => {
      URL.revokeObjectURL(url)
    }
  }, [blob])

  const handleCopyLink = async () => {
    if (!qrCodeKey) {
      return
    }

    const url = buildDeviceQrCodePublicUrl(qrCodeKey, deviceNumber, {
      size: DEVICE_ENROLLMENT_QR_SIZE,
      name: deviceName,
    })

    try {
      await copyTextToClipboard(url)
    } catch {
      // Best-effort copy; user still gets confirmation below.
    }

    toast.success(t('devices.qr.linkCopied'))
  }

  const copyButton = (
    <Button type="button" variant="outline" size="sm" onClick={() => void handleCopyLink()}>
      <Copy className="size-4" />
      {t('devices.qr.copyLink')}
    </Button>
  )

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] overflow-y-auto wrap-anywhere sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('devices.qr.title')}</DialogTitle>
          <DialogDescription>
            {t('devices.qr.description', { number: deviceNumber })}
          </DialogDescription>
        </DialogHeader>

        {!hasQrCodeKey ? (
          <QrCallout message={t('devices.qr.loadError')} />
        ) : isLoading ? (
          <div className="flex flex-col items-center gap-4 py-2">
            <div className="w-full max-w-[450px] rounded-lg border bg-white p-1.5">
              <Skeleton className="aspect-square w-full rounded-md" />
            </div>
            <div className="flex items-center gap-2 text-sm text-muted-foreground">
              <Loader2 className="size-4 animate-spin" />
              {t('devices.qr.loading')}
            </div>
          </div>
        ) : isError || !objectUrl ? (
          <div className="space-y-3">
            <QrCallout message={t('devices.qr.loadError')} />
            <div className="flex justify-center">{copyButton}</div>
          </div>
        ) : (
          <div className="flex flex-col items-center gap-4 py-2">
            <div className="w-full max-w-[450px] rounded-lg border bg-white p-1.5">
              <img
                src={objectUrl}
                alt={t('devices.qr.alt', { number: deviceNumber })}
                width={DEVICE_ENROLLMENT_QR_SIZE}
                height={DEVICE_ENROLLMENT_QR_SIZE}
                className="aspect-square w-full object-contain"
              />
            </div>
            {copyButton}
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}
