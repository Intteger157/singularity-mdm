import { Copy, Eye, EyeOff, Link2, Loader2, MonitorCog, RefreshCw, ShieldCheck, Terminal, Upload } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { copyTextToClipboard } from '@/shared/lib/copy-to-clipboard'
import { generateEnrollmentSecret } from '@/shared/lib/generate-enrollment-secret'
import { WindowsStatusBadge } from '@/features/windows/components/WindowsStatusBadge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { Tabs, TabsContent } from '@/components/ui/tabs'
import { WindowsTabs } from '@/features/windows/components/WindowsTabs'
import { formatWindowsTimestamp } from '@/features/windows/lib/format-windows-timestamp'
import {
  PAGE_FLAT_CARD_CLASS,
  PageContainer,
  PageHeader,
} from '@/shared/layout/page-layout'
import {
  getWindowsAutopilotAgent,
  getWindowsEnrollmentProvisioning,
  getWindowsEnrollmentSecurity,
  updateWindowsEnrollmentProvisioning,
  updateWindowsEnrollmentSecurity,
  uploadWindowsAutopilotAgent,
  type WindowsEnrollmentMode,
  type WindowsEnrollmentProvisioningSettings,
  type WindowsEnrollmentSecuritySettings,
} from '@/features/windows/api/windows-api'
import { toast } from 'sonner'
import { usePermissions } from '@/features/auth/hooks/use-permissions'

const flatCardClassName = PAGE_FLAT_CARD_CLASS

function buildBootstrapCommand(
  origin: string,
  mode: WindowsEnrollmentMode,
  secret: string,
): string {
  const baseUrl = `${origin.replace(/\/+$/, '')}/api/windows/enroll`
  const enrollUrl =
    mode === 'token' && secret.trim()
      ? `${baseUrl}?token=${encodeURIComponent(secret.trim())}`
      : baseUrl
  return `powershell -NoProfile -ExecutionPolicy Bypass -Command "irm '${enrollUrl}' | iex"`
}

function formatFileSize(bytes?: number): string {
  if (bytes == null || bytes <= 0) {
    return '—'
  }
  if (bytes < 1024 * 1024) {
    return `${(bytes / 1024).toFixed(1)} KB`
  }
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

function EnrollmentError({ retry }: { retry: () => void }) {
  const { t } = useTranslation()
  return (
    <div role="alert" className="flex flex-wrap items-center gap-3 text-destructive">
      {t('common.loadError')}
      <Button variant="outline" className="text-foreground" onClick={retry}>{t('common.retry')}</Button>
    </div>
  )
}

export function WindowsEnrollmentPage() {
  const { t, i18n } = useTranslation()
  const { canMutate } = usePermissions()
  const queryClient = useQueryClient()
  const fileInputRef = useRef<HTMLInputElement>(null)
  const [showCommand, setShowCommand] = useState(false)
  const [revealSecret, setRevealSecret] = useState(false)
  const [uploading, setUploading] = useState(false)
  const [provisioningDraft, setProvisioningDraft] = useState<WindowsEnrollmentProvisioningSettings>({
    provisioningEnabled: false,
    adminUsername: 'Admin',
    adminPassword: '',
  })
  const [securityDraft, setSecurityDraft] = useState<WindowsEnrollmentSecuritySettings>({
    enrollmentMode: 'token',
    enrollmentSecret: '',
  })

  const agentQuery = useQuery({
    queryKey: ['windows', 'autopilot-agent'],
    queryFn: getWindowsAutopilotAgent,
  })

  const provisioningQuery = useQuery({
    queryKey: ['windows', 'enrollment-provisioning'],
    queryFn: getWindowsEnrollmentProvisioning,
  })

  const securityQuery = useQuery({
    queryKey: ['windows', 'enrollment-security'],
    queryFn: getWindowsEnrollmentSecurity,
  })

  const origin = typeof window !== 'undefined' ? window.location.origin : ''
  const savedSecurity = securityQuery.data ?? securityDraft
  const bootstrapCommand = useMemo(
    () =>
      buildBootstrapCommand(
        origin,
        savedSecurity.enrollmentMode,
        savedSecurity.enrollmentSecret,
      ),
    [origin, savedSecurity.enrollmentMode, savedSecurity.enrollmentSecret],
  )

  const securityIsDirty = useMemo(() => {
    if (!securityQuery.data) {
      return securityDraft.enrollmentSecret.trim() !== ''
    }

    return (
      securityDraft.enrollmentMode !== securityQuery.data.enrollmentMode ||
      securityDraft.enrollmentSecret !== securityQuery.data.enrollmentSecret
    )
  }, [securityDraft, securityQuery.data])

  useEffect(() => {
    if (provisioningQuery.data) {
      setProvisioningDraft(provisioningQuery.data)
    }
  }, [provisioningQuery.data])

  useEffect(() => {
    if (securityQuery.data) {
      setSecurityDraft(securityQuery.data)
    }
  }, [securityQuery.data])

  const uploadMutation = useMutation({
    mutationFn: uploadWindowsAutopilotAgent,
    onSuccess: (status) => {
      queryClient.setQueryData(['windows', 'autopilot-agent'], status)
      toast.success(t('windows.enrollmentPage.agentUploadSuccess'))
    },
    onError: () => {
      toast.error(t('windows.enrollmentPage.agentUploadError'))
    },
    onSettled: () => {
      setUploading(false)
    },
  })

  const provisioningMutation = useMutation({
    mutationFn: updateWindowsEnrollmentProvisioning,
    onSuccess: (settings) => {
      queryClient.setQueryData(['windows', 'enrollment-provisioning'], settings)
      setProvisioningDraft(settings)
      toast.success(t('windows.enrollmentPage.provisioningSaveSuccess'))
    },
    onError: () => {
      toast.error(t('windows.enrollmentPage.provisioningSaveError'))
    },
  })

  const securityMutation = useMutation({
    mutationFn: updateWindowsEnrollmentSecurity,
    onSuccess: (settings) => {
      queryClient.setQueryData(['windows', 'enrollment-security'], settings)
      setSecurityDraft(settings)
      toast.success(t('windows.enrollmentPage.securitySaveSuccess'))
    },
    onError: () => {
      toast.error(t('windows.enrollmentPage.securitySaveError'))
    },
  })

  const handleCopyCommand = async () => {
    try {
      await copyTextToClipboard(bootstrapCommand)
      toast.success(t('windows.enrollmentPage.copySuccess'))
    } catch {
      toast.error(t('windows.enrollment.copyFailed'))
    }
  }

  const handleCopyAgentUrl = async () => {
    const url = agent?.publicUrl?.trim()
    if (!url) {
      return
    }
    try {
      await copyTextToClipboard(url)
      toast.success(t('windows.enrollmentPage.copyUrlSuccess'))
    } catch {
      toast.error(t('windows.enrollment.copyFailed'))
    }
  }

  const handleFileSelected = async (file?: File | null) => {
    if (!file) {
      return
    }
    if (!file.name.toLowerCase().endsWith('.exe')) {
      toast.error(t('windows.enrollmentPage.agentUploadInvalidType'))
      return
    }
    setUploading(true)
    uploadMutation.mutate(file)
  }

  const handleSaveProvisioning = () => {
    if (provisioningDraft.provisioningEnabled) {
      if (!provisioningDraft.adminUsername.trim()) {
        toast.error(t('windows.enrollmentPage.provisioningUsernameRequired'))
        return
      }
      if (!provisioningDraft.adminPassword.trim()) {
        toast.error(t('windows.enrollmentPage.provisioningPasswordRequired'))
        return
      }
    }

    provisioningMutation.mutate({
      provisioningEnabled: provisioningDraft.provisioningEnabled,
      adminUsername: provisioningDraft.adminUsername.trim(),
      adminPassword: provisioningDraft.adminPassword,
    })
  }

  const handleSaveSecurity = () => {
    if (!securityDraft.enrollmentSecret.trim()) {
      toast.error(t('windows.enrollmentPage.securitySecretRequired'))
      return
    }

    securityMutation.mutate({
      enrollmentMode: securityDraft.enrollmentMode,
      enrollmentSecret: securityDraft.enrollmentSecret.trim(),
    })
  }

  const handleGenerateSecuritySecret = () => {
    setSecurityDraft((current) => ({
      ...current,
      enrollmentSecret: generateEnrollmentSecret(),
    }))
  }

  const agent = agentQuery.data
  const enrollmentInstructions =
    savedSecurity.enrollmentMode === 'password'
      ? t('windows.enrollmentPage.instructionsPassword')
      : t('windows.enrollmentPage.instructionsToken')
  const securityModeHint =
    securityDraft.enrollmentMode === 'password'
      ? t('windows.enrollmentPage.securityModePasswordHint')
      : t('windows.enrollmentPage.securityModeTokenHint')

  return (
    <TooltipProvider>
      <PageContainer>
        <PageHeader
          title={t('windows.enrollmentPage.title')}
          description={t('windows.enrollmentPage.subtitle')}
        />

        <Tabs
          defaultValue="install"
          onValueChange={() => {
            setRevealSecret(false)
            setShowCommand(false)
          }}
          className="gap-4"
        >
          <WindowsTabs
            label={t('windows.enrollmentPage.title')}
            tabs={[
              { value: 'install', label: t('windows.enrollmentPage.tabInstall'), icon: Terminal },
              { value: 'security', label: t('windows.enrollmentPage.tabSecurity'), icon: ShieldCheck },
              { value: 'setup', label: t('windows.enrollmentPage.tabSetup'), icon: MonitorCog },
            ]}
          />
          <TabsContent value="install" className="space-y-4">
            {agentQuery.isError ? (
              <EnrollmentError retry={() => void agentQuery.refetch()} />
            ) : agentQuery.isLoading ? (
              <p role="status" className="text-sm text-muted-foreground">{t('common.loading')}</p>
            ) : (
              <Card className={flatCardClassName}>
                <CardHeader>
                  <CardTitle>{t('windows.enrollmentPage.agentCardTitle')}</CardTitle>
                  <CardDescription>
                    {t('windows.enrollmentPage.agentCardDescription')}
                  </CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                  <div className="flex flex-wrap items-center gap-2">
                    <WindowsStatusBadge active={Boolean(agent?.configured)}>
                      {agent?.configured
                        ? t('windows.enrollmentPage.agentPublished')
                        : t('windows.enrollmentPage.agentMissing')}
                    </WindowsStatusBadge>
                  </div>

                  {agent?.configured ? (
                    <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 rounded-lg bg-muted/50 px-3 py-3 text-sm wrap-anywhere">
                      <span>
                        <span className="text-muted-foreground">{t('windows.enrollmentPage.agentFileName')}: </span>
                        <span className="font-medium">{agent.fileName ?? 'singularity-agent.exe'}</span>
                      </span>
                      <span>
                        <span className="text-muted-foreground">{t('windows.enrollmentPage.agentVersion')}: </span>
                        <span className="font-medium">
                          {agent.version?.trim() || t('windows.enrollmentPage.agentVersionUnknown')}
                        </span>
                      </span>
                      <span>
                        <span className="text-muted-foreground">{t('windows.enrollmentPage.agentFileSize')}: </span>
                        <span className="font-medium">{formatFileSize(agent.fileSize)}</span>
                      </span>
                      <span>
                        <span className="text-muted-foreground">{t('windows.enrollmentPage.agentUploadedAt')}: </span>
                        <span className="font-medium">{formatWindowsTimestamp(agent.uploadedAt, i18n.language)}</span>
                      </span>
                    </div>
                  ) : (
                    <p className="rounded-md border border-dashed border-border px-3 py-2 text-sm wrap-anywhere text-muted-foreground">
                      {t('windows.enrollmentPage.agentMissingHint')}
                    </p>
                  )}

                  <div className="flex flex-wrap items-center gap-2">
                    <input
                      ref={fileInputRef}
                      type="file"
                      accept=".exe,application/octet-stream"
                      className="hidden"
                      onChange={(event) => {
                        const file = event.target.files?.[0]
                        void handleFileSelected(file)
                        event.target.value = ''
                      }}
                    />
                    {canMutate && (
                      <Button
                        type="button"
                        variant="secondary"
                        className="h-auto min-h-8 max-w-full gap-2 whitespace-normal wrap-anywhere"
                        disabled={uploading}
                        onClick={() => fileInputRef.current?.click()}
                      >
                        {uploading ? <Loader2 className="size-4 animate-spin" /> : <Upload className="size-4" />}
                        {agent?.configured
                          ? t('windows.enrollmentPage.agentReplaceButton')
                          : t('windows.enrollmentPage.agentUploadButton')}
                      </Button>
                    )}
                    {agent?.publicUrl ? (
                      <Tooltip>
                        <TooltipTrigger
                          render={
                            <Button
                              type="button"
                              variant="outline"
                              size="icon-sm"
                              aria-label={t('windows.enrollmentPage.copyUrl')}
                              onClick={() => void handleCopyAgentUrl()}
                            >
                              <Link2 className="size-4" />
                            </Button>
                          }
                        />
                        <TooltipContent>{t('windows.enrollmentPage.copyUrl')}</TooltipContent>
                      </Tooltip>
                    ) : null}
                  </div>
                </CardContent>
              </Card>
            )}
            {securityIsDirty && (
              <p role="status" className="text-sm text-muted-foreground">{t('windows.enrollmentPage.unsaved')}</p>
            )}
            {securityQuery.isError ? (
              <EnrollmentError retry={() => void securityQuery.refetch()} />
            ) : securityQuery.isLoading ? (
              <p role="status" className="text-sm text-muted-foreground">{t('common.loading')}</p>
            ) : (
              <Card className={flatCardClassName}>
                <CardHeader className="flex flex-col items-start justify-between gap-3 sm:flex-row">
                  <div className="space-y-1">
                    <CardTitle>{t('windows.enrollmentPage.cardTitle')}</CardTitle>
                    <CardDescription>
                      {t('windows.enrollmentPage.cardDescription')}
                    </CardDescription>
                  </div>
                  <Button
                    type="button"
                    variant="secondary"
                    className="shrink-0 gap-1.5"
                    onClick={() => void handleCopyCommand()}
                  >
                    <Copy className="size-4" />
                    {t('windows.enrollmentPage.copyCommand')}
                  </Button>
                </CardHeader>
                <CardContent className="space-y-4">
                  {savedSecurity.enrollmentMode === 'token' && (
                    <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-muted/50 p-3">
                      <p className="text-sm">{t('windows.enrollmentPage.tokenNotice')}</p>
                      <Button
                        type="button"
                        variant="outline"
                        aria-expanded={showCommand}
                        onClick={() => setShowCommand((visible) => !visible)}
                      >
                        {showCommand ? <EyeOff /> : <Eye />}
                        {t(showCommand ? 'windows.enrollmentPage.hideCommand' : 'windows.enrollmentPage.showCommand')}
                      </Button>
                    </div>
                  )}
                  {(savedSecurity.enrollmentMode === 'password' || showCommand) && (
                    <pre className="rounded-lg border bg-muted/40 p-3 text-xs leading-relaxed sm:text-sm">
                      <code className="block wrap-anywhere whitespace-pre-wrap">{bootstrapCommand}</code>
                    </pre>
                  )}
                  <p className="text-sm">{enrollmentInstructions}</p>

                  <p className="text-xs wrap-anywhere text-muted-foreground">{t('windows.enrollmentPage.agentBinaryHint')}</p>
                </CardContent>
              </Card>
            )}
          </TabsContent>
          <TabsContent value="security">
            <Card className={flatCardClassName}>
              <CardHeader>
                <CardTitle>{t('windows.enrollmentPage.securityCardTitle')}</CardTitle>
                <CardDescription>
                  {t('windows.enrollmentPage.securityCardDescription')}
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-4">
                {securityQuery.isError ? (
                  <EnrollmentError retry={() => void securityQuery.refetch()} />
                ) : securityQuery.isLoading ? (
                  <div className="inline-flex items-center gap-2 text-sm text-muted-foreground">
                    <Loader2 className="size-4 animate-spin" />
                    {t('windows.enrollmentPage.securityLoading')}
                  </div>
                ) : (
                  <>
                    <div className="flex flex-col gap-2 lg:flex-row lg:items-center lg:justify-between">
                      <fieldset disabled={!canMutate || securityMutation.isPending} className="space-y-2">
                        <legend className="text-sm font-medium">{t('windows.enrollmentPage.securityModeLabel')}</legend>
                        <div className="flex flex-wrap gap-4">
                          {(['token', 'password'] as const).map((mode) => (
                            <label key={mode} className="flex items-center gap-2 text-sm">
                              <input
                                type="radio"
                                name="enrollment-mode"
                                className="size-4 accent-primary"
                                value={mode}
                                checked={securityDraft.enrollmentMode === mode}
                                onChange={() => setSecurityDraft((current) => ({ ...current, enrollmentMode: mode }))}
                              />
                              {t(mode === 'token' ? 'windows.enrollmentPage.securityModeToken' : 'windows.enrollmentPage.securityModePassword')}
                            </label>
                          ))}
                        </div>
                      </fieldset>
                      <p className="max-w-md text-xs text-muted-foreground lg:text-right">{securityModeHint}</p>
                    </div>

                    <div className="flex flex-col gap-2 lg:flex-row lg:items-end">
                      <div className="min-w-0 flex-1 space-y-1">
                        <Label htmlFor="windows-enrollment-secret" className="text-xs">
                          {t('windows.enrollmentPage.securitySecret')}
                        </Label>
                        <div className="relative">
                          <Input
                            id="windows-enrollment-secret"
                            type={revealSecret ? 'text' : 'password'}
                            readOnly={!canMutate || securityMutation.isPending}
                            className="pr-10 font-mono"
                            value={securityDraft.enrollmentSecret}
                            onChange={(event) =>
                              setSecurityDraft((current) => ({
                                ...current,
                                enrollmentSecret: event.target.value,
                              }))
                            }
                            autoComplete="off"
                            spellCheck={false}
                          />
                          <Button
                            type="button"
                            variant="ghost"
                            size="icon-sm"
                            className="absolute top-0.5 right-1"
                            aria-label={t(revealSecret ? 'login.hidePassword' : 'login.showPassword')}
                            onClick={() => setRevealSecret((visible) => !visible)}
                          >
                            {revealSecret ? <EyeOff /> : <Eye />}
                          </Button>
                        </div>
                      </div>
                      <Button
                        type="button"
                        variant="secondary"
                        className="shrink-0 gap-2"
                        disabled={!canMutate || securityMutation.isPending}
                        onClick={handleGenerateSecuritySecret}
                      >
                        <RefreshCw className="size-4" />
                        {t('windows.enrollmentPage.securityGenerate')}
                      </Button>
                      {canMutate && (
                        <Button
                          type="button"
                          className="shrink-0"
                          disabled={!securityIsDirty || securityMutation.isPending || securityQuery.isLoading}
                          onClick={handleSaveSecurity}
                        >
                          {securityMutation.isPending ? (
                            <>
                              <Loader2 className="mr-2 size-4 animate-spin" />
                              {t('windows.enrollmentPage.securitySaving')}
                            </>
                          ) : (
                            t('windows.enrollmentPage.securitySave')
                          )}
                        </Button>
                      )}
                    </div>
                  </>
                )}
              </CardContent>
            </Card>
          </TabsContent>
          <TabsContent value="setup">
            <Card className={flatCardClassName}>
              <CardHeader>
                <CardTitle>{t('windows.enrollmentPage.provisioningCardTitle')}</CardTitle>
                <CardDescription>
                  {t('windows.enrollmentPage.provisioningCardDescription')}
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-4">
                {provisioningQuery.isError ? (
                  <EnrollmentError retry={() => void provisioningQuery.refetch()} />
                ) : provisioningQuery.isLoading ? (
                  <div className="inline-flex items-center gap-2 text-sm text-muted-foreground">
                    <Loader2 className="size-4 animate-spin" />
                    {t('windows.enrollmentPage.provisioningLoading')}
                  </div>
                ) : (
                  <>
                    <div className="flex items-start justify-between gap-4 rounded-md border border-border px-3 py-2">
                      <div className="min-w-0 space-y-0.5">
                        <label
                          htmlFor="windows-enrollment-create-local-admin"
                          className="text-sm font-medium"
                        >
                          {t('windows.enrollmentPage.provisioningEnabled')}
                        </label>
                        <p className="text-xs text-muted-foreground">
                          {t('windows.enrollmentPage.provisioningEnabledHint')}
                        </p>
                      </div>
                      <Switch
                        id="windows-enrollment-create-local-admin"
                        disabled={!canMutate || provisioningMutation.isPending}
                        checked={provisioningDraft.provisioningEnabled}
                        onCheckedChange={(checked) =>
                          setProvisioningDraft((current) => ({ ...current, provisioningEnabled: checked }))
                        }
                        className="mt-0.5"
                      />
                    </div>

                    {provisioningDraft.provisioningEnabled ? (
                      <div className="grid gap-3 rounded-md border border-border px-3 py-3 sm:grid-cols-2">
                        <div className="space-y-1">
                          <Label htmlFor="windows-enrollment-admin-username" className="text-xs">
                            {t('windows.enrollmentPage.provisioningUsername')}
                          </Label>
                          <Input
                            id="windows-enrollment-admin-username"
                            readOnly={!canMutate}
                            value={provisioningDraft.adminUsername}
                            onChange={(event) =>
                              setProvisioningDraft((current) => ({
                                ...current,
                                adminUsername: event.target.value,
                              }))
                            }
                            autoComplete="off"
                          />
                        </div>
                        <div className="space-y-1">
                          <Label htmlFor="windows-enrollment-admin-password" className="text-xs">
                            {t('windows.enrollmentPage.provisioningPassword')}
                          </Label>
                          <Input
                            id="windows-enrollment-admin-password"
                            type="password"
                            readOnly={!canMutate}
                            value={provisioningDraft.adminPassword}
                            onChange={(event) =>
                              setProvisioningDraft((current) => ({
                                ...current,
                                adminPassword: event.target.value,
                              }))
                            }
                            autoComplete="new-password"
                          />
                        </div>
                      </div>
                    ) : null}

                    <div className="flex flex-wrap items-center gap-3">
                      {canMutate && (
                        <Button
                          type="button"
                          disabled={provisioningMutation.isPending || provisioningQuery.isLoading}
                          onClick={handleSaveProvisioning}
                        >
                          {provisioningMutation.isPending ? (
                            <>
                              <Loader2 className="mr-2 size-4 animate-spin" />
                              {t('windows.enrollmentPage.provisioningSaving')}
                            </>
                          ) : (
                            t('windows.enrollmentPage.provisioningSave')
                          )}
                        </Button>
                      )}
                      {provisioningDraft.provisioningEnabled ? (
                        <p className="text-xs text-muted-foreground">
                          {t('windows.enrollmentPage.provisioningRebootHint')}
                        </p>
                      ) : null}
                    </div>
                  </>
                )}
              </CardContent>
            </Card>
          </TabsContent>
        </Tabs>
      </PageContainer>
    </TooltipProvider>
  )
}
