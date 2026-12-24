import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/features/auth/store/auth-store'
import { EntraIdSsoSettingsCard } from '@/features/settings/components/EntraIdSsoSettingsCard'
import { useSettingsQuery, useUpdateConsoleSecurityMutation } from '@/features/settings/hooks/use-settings'
import { getConsoleJwtExpiresAt } from '@/shared/lib/jwt-utils'
import { BoolField } from '@/shared/components/BoolField'
import { PageContainer, PageHeader, PAGE_FLAT_CARD_CLASS } from '@/shared/layout/page-layout'
import { KeyRound, ShieldCheck } from 'lucide-react'
import { ManagementTabs } from '@/shared/components/ManagementTabs'
import { Tabs, TabsContent } from '@/components/ui/tabs'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'

export function SettingsPage() {
  const { t, i18n } = useTranslation()
  const jwt = useAuthStore((state) => state.jwt)
  const expiresAt = jwt ? getConsoleJwtExpiresAt(jwt) : null
  const settings = useSettingsQuery()
  const updateSecurity = useUpdateConsoleSecurityMutation()
  const [resetDraft, setResetDraft] = useState<boolean>()
  const passwordReset = resetDraft ?? (settings.data?.passwordReset === true)

  async function saveSecurity() {
    try {
      await updateSecurity.mutateAsync(passwordReset)
      setResetDraft(undefined)
      toast.success(t('settings.security.saved'))
    } catch {
      toast.error(t('settings.saveError'))
    }
  }

  return (
    <PageContainer>
      <PageHeader title={t('settings.title')} description={t('settings.security.pageDescription')} />

      <Tabs defaultValue="sso">
        <ManagementTabs
          label={t('settings.title')}
          tabs={[
            { value: 'sso', label: t('settings.tabs.sso'), icon: KeyRound },
            { value: 'security', label: t('settings.tabs.security'), icon: ShieldCheck },
          ]}
        />
        <TabsContent value="sso" keepMounted>
          <EntraIdSsoSettingsCard />
        </TabsContent>
        <TabsContent value="security" className="space-y-4">
          <Card size="sm" className={PAGE_FLAT_CARD_CLASS}>
            <CardHeader>
              <CardTitle>{t('settings.security.sessionTitle')}</CardTitle>
            </CardHeader>
            <CardContent>
              <dl className="space-y-1">
                <dt className="text-sm font-medium">{t('settings.security.sessionExpiry')}</dt>
                <dd className="text-sm tabular-nums text-muted-foreground">
                  {expiresAt == null
                    ? t('settings.security.sessionUnknown')
                    : new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' }).format(expiresAt)}
                </dd>
              </dl>
            </CardContent>
          </Card>

          <Card size="sm" className={PAGE_FLAT_CARD_CLASS}>
            <CardHeader>
              <CardTitle>{t('settings.security.localAccounts')}</CardTitle>
              <CardDescription>{t('settings.security.localAccountsHint')}</CardDescription>
            </CardHeader>
            <CardContent className="space-y-4">
              {settings.isPending ? (
                <p className="text-sm text-muted-foreground">{t('common.loading')}</p>
              ) : !settings.data ? (
                <div className="space-y-2">
                  <p className="text-sm text-destructive">{t('common.loadError')}</p>
                  <Button variant="outline" type="button" onClick={() => void settings.refetch()}>
                    {t('common.retry')}
                  </Button>
                </div>
              ) : (
                <>
                  <BoolField
                    id="require-password-change"
                    label={t('settings.security.requirePasswordChange')}
                    checked={passwordReset}
                    onCheckedChange={setResetDraft}
                    disabled={updateSecurity.isPending}
                  />
                  <Button
                    size="sm"
                    type="button"
                    disabled={updateSecurity.isPending || passwordReset === (settings.data.passwordReset === true)}
                    onClick={() => void saveSecurity()}
                  >
                    {t('common.save')}
                  </Button>
                </>
              )}
            </CardContent>
          </Card>
        </TabsContent>
      </Tabs>
    </PageContainer>
  )
}
