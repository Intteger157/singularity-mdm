import { useEffect, useMemo, useState } from 'react'
import { Copy } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { SecretInput } from '@/shared/components/SecretInput'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import {
  fetchEntraIdSsoSettings,
  getSsoSettingsErrorMessage,
  saveEntraIdSsoSettings,
  type EntraIdSsoSettings,
} from '@/features/settings/api/sso-settings-api'
import { buildMicrosoftSsoRedirectUri } from '@/features/settings/lib/microsoft-redirect-uri'
import { copyTextToClipboard } from '@/shared/lib/copy-to-clipboard'
import { PAGE_FLAT_CARD_CLASS } from '@/shared/layout/page-layout'

const defaultDraft: EntraIdSsoSettings = {
  enabled: false,
  tenantId: '',
  clientId: '',
  clientSecret: '',
}

export function EntraIdSsoSettingsCard() {
  const { t } = useTranslation()
  const [draft, setDraft] = useState<EntraIdSsoSettings>(defaultDraft)
  const [savedEnabled, setSavedEnabled] = useState<boolean>()
  const [loading, setLoading] = useState(true)
  const [retry, setRetry] = useState(0)
  const [saving, setSaving] = useState(false)

  const redirectUri = useMemo(() => buildMicrosoftSsoRedirectUri(), [])

  useEffect(() => {
    let cancelled = false

    async function loadSettings() {
      setLoading(true)
      try {
        const settings = await fetchEntraIdSsoSettings()
        if (!cancelled) {
          setDraft(settings)
          setSavedEnabled(settings.enabled)
        }
      } catch (error) {
        if (!cancelled) {
          const detail = getSsoSettingsErrorMessage(error)
          toast.error(detail ?? t('settings.sso.loadError'))
        }
      } finally {
        if (!cancelled) {
          setLoading(false)
        }
      }
    }

    void loadSettings()

    return () => {
      cancelled = true
    }
  }, [t, retry])

  const update = (patch: Partial<EntraIdSsoSettings>) => {
    setDraft((current) => ({ ...current, ...patch }))
  }

  const handleCopyRedirectUri = async () => {
    try {
      await copyTextToClipboard(redirectUri)
      toast.success(t('settings.sso.redirectUriCopied'))
    } catch {
      toast.error(t('settings.sso.redirectUriCopyError'))
    }
  }

  const handleSave = async () => {
    setSaving(true)
    try {
      const saved = await saveEntraIdSsoSettings(draft)
      setDraft(saved)
      setSavedEnabled(saved.enabled)
      toast.success(t('settings.sso.saved'))
    } catch (error) {
      const detail = getSsoSettingsErrorMessage(error)
      toast.error(detail ?? t('settings.sso.saveError'))
    } finally {
      setSaving(false)
    }
  }

  if (!loading && savedEnabled === undefined) {
    return (
      <div role="alert" className="space-y-3 rounded-xl border bg-card p-6 text-center">
        <p className="text-destructive">{t('settings.sso.loadError')}</p>
        <Button type="button" variant="outline" onClick={() => setRetry((value) => value + 1)}>
          {t('common.retry')}
        </Button>
      </div>
    )
  }

  return (
    <Card size="sm" className={PAGE_FLAT_CARD_CLASS}>
      <CardHeader className="pb-2">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <CardTitle>{t('settings.sso.entraTitle')}</CardTitle>
          {savedEnabled !== undefined && (
            <Badge variant={savedEnabled ? 'secondary' : 'outline'}>
              {t(savedEnabled ? 'settings.sso.statusEnabled' : 'settings.sso.statusDisabled')}
            </Badge>
          )}
        </div>
        <CardDescription className="text-xs">{t('settings.sso.entraDescription')}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4 pb-4">
        <div className="flex items-start justify-between gap-4 rounded-lg border border-border px-3 py-3">
          <div className="min-w-0 space-y-1">
            <Label htmlFor="sso-entra-enabled" className="text-sm font-medium">
              {t('settings.sso.enableLabel')}
            </Label>
            <p className="text-xs text-muted-foreground">{t('settings.sso.enableHint')}</p>
          </div>
          <Switch
            id="sso-entra-enabled"
            checked={draft.enabled}
            onCheckedChange={(checked) => update({ enabled: checked })}
            className="mt-0.5 shrink-0"
            disabled={loading || saving}
          />
        </div>

        <div className="grid gap-4 sm:grid-cols-2">
          <div className="space-y-2">
            <Label htmlFor="sso-tenant-id">{t('settings.sso.tenantId')}</Label>
            <Input
              id="sso-tenant-id"
              value={draft.tenantId}
              onChange={(e) => update({ tenantId: e.target.value })}
              placeholder="00000000-0000-0000-0000-000000000000"
              autoComplete="off"
              disabled={loading || saving || !draft.enabled}
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="sso-client-id">{t('settings.sso.clientId')}</Label>
            <Input
              id="sso-client-id"
              value={draft.clientId}
              onChange={(e) => update({ clientId: e.target.value })}
              placeholder="00000000-0000-0000-0000-000000000000"
              autoComplete="off"
              disabled={loading || saving || !draft.enabled}
            />
          </div>
          <div className="space-y-2 sm:col-span-2">
            <Label htmlFor="sso-client-secret">{t('settings.sso.clientSecret')}</Label>
            <SecretInput
              id="sso-client-secret"
              value={draft.clientSecret}
              onChange={(e) => update({ clientSecret: e.target.value })}
              autoComplete="new-password"
              disabled={loading || saving || !draft.enabled}
            />
          </div>
        </div>

        <div className="space-y-2">
          <Label htmlFor="sso-redirect-uri">{t('settings.sso.redirectUri')}</Label>
          <p className="text-xs text-muted-foreground">{t('settings.sso.redirectUriHint')}</p>
          <div className="flex flex-col gap-2 sm:flex-row">
            <Input
              id="sso-redirect-uri"
              readOnly
              value={redirectUri}
              className="font-mono text-xs sm:text-sm"
            />
            <Button
              type="button"
              variant="outline"
              className="shrink-0"
              onClick={() => void handleCopyRedirectUri()}
            >
              <Copy className="mr-1 size-4" />
              {t('settings.sso.copyRedirectUri')}
            </Button>
          </div>
        </div>

        <Button type="button" onClick={() => void handleSave()} disabled={loading || saving}>
          {t(saving ? 'common.saving' : 'settings.sso.saveConfiguration')}
        </Button>
      </CardContent>
    </Card>
  )
}
