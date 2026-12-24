import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { isAxiosError } from 'axios'
import { AlertCircle, Copy, Eye, EyeOff, Loader2, RefreshCw } from 'lucide-react'
import { toast } from 'sonner'
import { usePermissions } from '@/features/auth/hooks/use-permissions'
import {
  getWindowsEnrollmentSetup,
  regenerateWindowsEnrollmentSecret,
} from '@/features/windows/api/windows-api'
import { copyTextToClipboard } from '@/shared/lib/copy-to-clipboard'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'

interface WindowsEnrollmentDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function WindowsEnrollmentDialog({ open, onOpenChange }: WindowsEnrollmentDialogProps) {
  const { t } = useTranslation()
  const { canUsePrivilegedTools } = usePermissions()
  const [secret, setSecret] = useState('')
  const [visible, setVisible] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [pending, setPending] = useState(false)
  const [loadAttempt, setLoadAttempt] = useState(0)
  const [error, setError] = useState('')

  const command = `.\\build-agent.ps1 -Release -ServerUrl "${window.location.origin}"`

  useEffect(() => {
    if (!open) {
      setSecret('')
      setVisible(false)
      setConfirming(false)
      setError('')
      return
    }

    setError('')
    setVisible(false)
    let cancelled = false
    getWindowsEnrollmentSetup().then(
      (setup) => {
        if (cancelled) return
        if (setup.orgEnrollmentSecret) setSecret(setup.orgEnrollmentSecret)
        else setError('windows.enrollment.loadError')
      },
      () => {
        if (!cancelled) setError('windows.enrollment.loadError')
      },
    )
    return () => { cancelled = true }
  }, [open, loadAttempt])

  const regenerate = async () => {
    if (!confirming || pending) return
    setPending(true)
    try {
      const setup = await regenerateWindowsEnrollmentSecret(secret)
      setSecret(setup.orgEnrollmentSecret)
      setVisible(false)
      toast.success(t('windows.enrollment.regenerated'))
    } catch (err) {
      // A lost response may follow a successful rotation. Never offer a stale secret for copying.
      setSecret('')
      setError(isAxiosError(err) && err.response?.status === 409
        ? 'windows.enrollment.changed'
        : 'windows.enrollment.regenerateFailed')
    } finally {
      setPending(false)
      setConfirming(false)
    }
  }

  const copy = async (text: string) => {
    try {
      await copyTextToClipboard(text)
      toast.success(t('windows.enrollment.copied'))
    } catch {
      toast.error(t('windows.enrollment.copyFailed'))
    }
  }

  const codeBlock = (text: string, isSecret = false) => (
    <div className="flex flex-wrap items-center justify-end gap-1 rounded-lg border bg-muted/40 p-2">
      <code
        className={cn(
          'min-w-0 basis-full px-2 py-1.5 text-xs leading-relaxed sm:flex-1 lg:text-sm',
          isSecret ? 'wrap-anywhere' : 'overflow-x-auto whitespace-nowrap',
        )}
      >
        {isSecret && !visible ? '••••••••••••' : text}
      </code>
      {isSecret && (
        <Button
          type="button" variant="ghost" size="icon-sm"
          aria-label={t(visible ? 'windows.enrollment.hide' : 'windows.enrollment.show')}
          onClick={() => setVisible(!visible)}
        >
          {visible ? <EyeOff /> : <Eye />}
        </Button>
      )}
      <Button
        type="button" variant="secondary" size="sm"
        aria-label={t(isSecret ? 'windows.enrollment.copySecret' : 'windows.enrollment.copyCommand')}
        onClick={() => void copy(text)}
      >
        <Copy />
        {t('windows.enrollment.copy')}
      </Button>
    </div>
  )

  return (
    <Dialog open={open} onOpenChange={(next) => { if (!pending) onOpenChange(next) }}>
      <DialogContent
        showCloseButton={!pending}
        className="max-h-[calc(100dvh-2rem)] overflow-y-auto p-4 wrap-anywhere sm:max-w-[min(48rem,calc(100%-2rem))] sm:p-6"
      >
        <DialogHeader className="pr-6">
          <DialogTitle>{t('windows.enrollment.title')}</DialogTitle>
        </DialogHeader>
        {error ? (
          <div className="flex flex-wrap items-center gap-3 rounded-lg border border-destructive/30 bg-destructive/10 p-4 text-sm" role="alert">
            <AlertCircle className="size-5 shrink-0 text-destructive" />
            <p className="flex-1 basis-44">{t(error)}</p>
            <Button type="button" variant="outline" onClick={() => setLoadAttempt((attempt) => attempt + 1)}>
              {t('common.retry')}
            </Button>
          </div>
        ) : !secret ? (
          <div role="status" className="flex items-center gap-2 py-6 text-sm text-muted-foreground">
            <Loader2 className="size-4 animate-spin" />
            {t('windows.enrollment.loading')}
          </div>
        ) : confirming ? (
          <section className="space-y-3" role="alert">
            <h3 className="font-medium">{t('windows.enrollment.regenerateTitle')}</h3>
            <p className="text-sm text-muted-foreground">{t('windows.enrollment.regenerateWarning')}</p>
            <div className="flex flex-wrap justify-end gap-2">
              <Button variant="outline" disabled={pending} onClick={() => setConfirming(false)}>
                {t('common.cancel')}
              </Button>
              <Button variant="destructive" disabled={pending} onClick={() => void regenerate()}>
                {pending ? <Loader2 className="animate-spin" /> : <RefreshCw />}
                {t('windows.enrollment.regenerate')}
              </Button>
            </div>
          </section>
        ) : (
          <div className="space-y-5">
            <section className="space-y-2">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h3 className="text-sm font-medium">{t('windows.enrollment.secretTitle')}</h3>
                {canUsePrivilegedTools && secret.startsWith('win-enroll-org-') && (
                  <Button size="sm" variant="outline" onClick={() => { setVisible(false); setConfirming(true) }}>
                    <RefreshCw />
                    {t('windows.enrollment.regenerate')}
                  </Button>
                )}
              </div>
              {codeBlock(secret, true)}
            </section>
            <section className="space-y-2">
              <h3 className="text-sm font-medium">{t('windows.enrollment.buildCommandTitle')}</h3>
              <p className="text-sm text-muted-foreground">{t('windows.enrollment.buildHelp')}</p>
              {codeBlock(command)}
            </section>
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}
