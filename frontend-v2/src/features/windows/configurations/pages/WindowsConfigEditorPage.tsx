import { zodResolver } from '@hookform/resolvers/zod'
import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate } from '@tanstack/react-router'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { useQuery } from '@tanstack/react-query'
import { ArrowLeft, FolderOpen, FolderKey, Package, ShieldCheck, SlidersHorizontal, UsersRound } from 'lucide-react'
import { fetchWindowsDeviceOptions } from '@/features/windows/configurations/api/windows-configurations-api'
import { WindowsAssignmentMultiSelect } from '@/features/windows/configurations/components/WindowsAssignmentMultiSelect'
import { WindowsProfileAppsSelector } from '@/features/windows/configurations/components/WindowsProfileAppsSelector'
import { WindowsProfileFileDeploymentsEditor } from '@/features/windows/configurations/components/WindowsProfileFileDeploymentsEditor'
import {
  useAssignProfileFileDeploymentsMutation,
  useProfileFileDeploymentsQuery,
  useStoredFilesQuery,
} from '@/features/windows/files/hooks/use-windows-files'
import type { ProfileFileDeploymentRule } from '@/features/windows/files/types/stored-file'
import {
  useConfigProfileAppsQuery,
  useSoftwareAppsQuery,
} from '@/features/windows/applications/hooks/use-windows-software-apps'
import { WindowsDeviceRestrictionsEditor } from '@/features/windows/configurations/components/WindowsDeviceRestrictionsEditor'
import { WindowsTabs } from '@/features/windows/components/WindowsTabs'
import { WindowsRegistryPoliciesEditor } from '@/features/windows/configurations/components/WindowsRegistryPoliciesEditor'
import {
  applyMergedPresetsToPayload,
  countDeviceRestrictions,
  MERGED_PRESET_IDS,
  syncQuickPolicyIdsWithPayload,
} from '@/features/windows/configurations/constants/device-restrictions-groups'
import {
  buildRegistryPoliciesForSubmit,
  partitionPoliciesByPresets,
} from '@/features/windows/configurations/utils/quick-policies-utils'
import {
  useAssignWindowsConfigProfileMutation,
  useReplaceWindowsConfigProfilePoliciesMutation,
  useUpsertWindowsConfigProfileMutation,
  useWindowsConfigProfileAssignmentsQuery,
  useWindowsConfigProfilePoliciesQuery,
  useWindowsConfigProfileQuery,
  useWindowsDeviceGroupsQuery,
} from '@/features/windows/configurations/hooks/use-windows-config-profiles'
import type { WindowsConfigurationPolicy } from '@/features/windows/configurations/types/config-profile'
import {
  configProfileFormSchema,
  createEmptyConfigProfileFormValues,
  buildConfigProfileAssignmentsPayload,
  toConfigProfileFormValues,
  type ConfigProfileFormValues,
} from '@/features/windows/configurations/utils/windows-config-form'
import { buildRequiredAppsSubmitPayload } from '@/features/windows/configurations/utils/profile-app-assignments'
import { BoolField } from '@/shared/components/BoolField'
import { WindowsStatusBadge } from '@/features/windows/components/WindowsStatusBadge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { PageContainer } from '@/shared/layout/page-layout'
import { toast } from 'sonner'
import { getWindowsApiErrorMessage } from '@/features/windows/applications/utils/app-catalog-errors'
import { usePermissions } from '@/features/auth/hooks/use-permissions'

interface WindowsConfigEditorPageProps {
  profileId?: number
  isNew?: boolean
}

export function WindowsConfigEditorPage({ profileId, isNew = false }: WindowsConfigEditorPageProps) {
  const { t } = useTranslation()
  const { canMutate } = usePermissions()
  const navigate = useNavigate()
  const [activeTab, setActiveTab] = useState('general')

  const profileQuery = useWindowsConfigProfileQuery(isNew ? null : profileId ?? null, !isNew)
  const assignmentsQuery = useWindowsConfigProfileAssignmentsQuery(
    isNew ? null : profileId ?? null,
    !isNew,
  )
  const profileAppsQuery = useConfigProfileAppsQuery(isNew ? null : profileId ?? null, !isNew)
  const fileDeploymentsQuery = useProfileFileDeploymentsQuery(isNew ? null : profileId ?? null, !isNew)
  const policiesQuery = useWindowsConfigProfilePoliciesQuery(isNew ? null : profileId ?? null, !isNew)

  const upsertMutation = useUpsertWindowsConfigProfileMutation()
  const assignMutation = useAssignWindowsConfigProfileMutation()
  const replacePoliciesMutation = useReplaceWindowsConfigProfilePoliciesMutation()
  const assignFileDeploymentsMutation = useAssignProfileFileDeploymentsMutation()

  const [registryPolicies, setRegistryPolicies] = useState<WindowsConfigurationPolicy[]>([])
  const [enabledQuickPolicyIds, setEnabledQuickPolicyIds] = useState<string[]>([])
  const [fileDeploymentRules, setFileDeploymentRules] = useState<ProfileFileDeploymentRule[]>([])

  const softwareAppsQuery = useSoftwareAppsQuery(true)
  const storedFilesQuery = useStoredFilesQuery(true)
  const groupsQuery = useWindowsDeviceGroupsQuery(true)
  const devicesQuery = useQuery({
    queryKey: ['windows-device-options'],
    queryFn: fetchWindowsDeviceOptions,
  })

  const form = useForm<ConfigProfileFormValues>({
    resolver: zodResolver(configProfileFormSchema),
    defaultValues: createEmptyConfigProfileFormValues(),
  })

  const isEdit = !isNew && profileId != null && profileId > 0
  const isLoading =
    isEdit &&
    (profileQuery.isLoading || assignmentsQuery.isLoading || profileAppsQuery.isLoading ||
      policiesQuery.isLoading || fileDeploymentsQuery.isLoading)
  const loadError =
    groupsQuery.isError || devicesQuery.isError ||
    (isEdit &&
    (profileQuery.error != null ||
      assignmentsQuery.error != null ||
      profileAppsQuery.error != null ||
      fileDeploymentsQuery.error != null ||
      policiesQuery.error != null ||
      !profileQuery.data))

  useEffect(() => {
    if (policiesQuery.data?.items) {
      const { enabledQuickPolicyIds: loadedQuickPolicyIds, manualPolicies } =
        partitionPoliciesByPresets(policiesQuery.data.items)

      const payloadPatch = applyMergedPresetsToPayload(loadedQuickPolicyIds)
      if (Object.keys(payloadPatch).length > 0) {
        const currentPayload = form.getValues('payload')
        form.setValue('payload', { ...currentPayload, ...payloadPatch })
      }

      setEnabledQuickPolicyIds(loadedQuickPolicyIds.filter((id) => !MERGED_PRESET_IDS.has(id)))
      setRegistryPolicies(manualPolicies)
    }
  }, [policiesQuery.data, form])

  useEffect(() => {
    if (fileDeploymentsQuery.data) {
      setFileDeploymentRules(fileDeploymentsQuery.data)
    }
  }, [fileDeploymentsQuery.data])

  useEffect(() => {
    if (isNew) {
      form.reset(createEmptyConfigProfileFormValues())
      return
    }

    if (profileQuery.data) {
      form.reset(
        toConfigProfileFormValues(profileQuery.data, assignmentsQuery.data, profileAppsQuery.data),
      )
    }
  }, [isNew, profileQuery.data, assignmentsQuery.data, profileAppsQuery.data, form])

  const handleSubmit = form.handleSubmit(async (values) => {
    if (!canMutate || !groupsQuery.data || !devicesQuery.data) return
    const assignmentsPayload = buildConfigProfileAssignmentsPayload(values.groupIds, values.deviceIds, {
      allowedGroupIds: groupsQuery.data.map((group) => group.id),
      allowedDeviceIds: devicesQuery.data.map((device) => device.id),
    })

    const upsertPayload = {
      name: values.name.trim(),
      description: values.description?.trim() || undefined,
      isActive: values.isActive || values.isDefault || values.isPostEnrollmentDefault,
      isDefault: values.isDefault,
      isPostEnrollmentDefault: values.isPostEnrollmentDefault,
      payload: values.payload,
      requiredApps: buildRequiredAppsSubmitPayload(values.appAssignments),
    }

    try {
      const saved = await upsertMutation.mutateAsync({
        id: profileId,
        payload: upsertPayload,
      })

      const mergedPolicies = buildRegistryPoliciesForSubmit(
        registryPolicies,
        syncQuickPolicyIdsWithPayload(values.payload, enabledQuickPolicyIds),
      )
      const normalizedPolicies = mergedPolicies
        .map((policy) => ({
          policyPath: policy.policyPath.trim(),
          valueType: policy.valueType.trim(),
          value: policy.value.trim(),
        }))
        .filter((policy) => policy.policyPath.length > 0)

      await replacePoliciesMutation.mutateAsync({
        profileId: saved.id,
        items: normalizedPolicies,
      })

      await assignFileDeploymentsMutation.mutateAsync({
        profileId: saved.id,
        items: fileDeploymentRules.filter(
          (rule) => rule.fileId > 0 && rule.destinationPath.trim().length > 0,
        ),
      })

      // Apply the one-time replacement only after the profile's rules are saved.
      await assignMutation.mutateAsync({
        profileId: saved.id,
        assignments: {
          ...assignmentsPayload,
          replaceOtherDirectProfiles: upsertPayload.isActive && values.replaceOtherDirectProfiles,
        },
      })
      form.setValue('replaceOtherDirectProfiles', false)
      toast.success(isEdit ? t('windowsConfigurations.form.updated') : t('windowsConfigurations.form.created'))

      if (isNew && saved.id) {
        void navigate({
          to: '/windows/configurations/$profileId',
          params: { profileId: String(saved.id) },
          replace: true,
        })
      }
    } catch (error) {
      console.error('Configuration profile save failed:', error)
      toast.error(getWindowsApiErrorMessage(error, t('windowsConfigurations.form.error')))
    }
  })

  const isPending =
    upsertMutation.isPending ||
    assignMutation.isPending ||
    replacePoliciesMutation.isPending ||
    assignFileDeploymentsMutation.isPending
  const payload = form.watch('payload')
  const appAssignments = form.watch('appAssignments')
  const groupIds = form.watch('groupIds')
  const deviceIds = form.watch('deviceIds')
  const isDefault = form.watch('isDefault') || form.watch('isPostEnrollmentDefault')
  const isActive = form.watch('isActive') || isDefault

  const tabIndicators = useMemo(
    () => ({
      deviceRestrictions: countDeviceRestrictions(payload, enabledQuickPolicyIds),
      registryPolicies: registryPolicies.filter((policy) => policy.policyPath.trim().length > 0).length,
      apps: appAssignments.length,
      fileDeployments: fileDeploymentRules.length,
      assignments: groupIds.length + deviceIds.length,
    }),
    [payload, enabledQuickPolicyIds, registryPolicies, appAssignments, fileDeploymentRules, groupIds, deviceIds],
  )

  const editorTabs = [
    { value: 'general', icon: SlidersHorizontal, label: t('windowsConfigurations.form.general') },
    {
      value: 'deviceRestrictions',
      icon: ShieldCheck,
      label: t('windowsConfigurations.tabs.restrictions'),
      count: tabIndicators.deviceRestrictions,
    },
    {
      value: 'registryPolicies',
      icon: FolderKey,
      label: t('windowsConfigurations.tabs.registry'),
      count: tabIndicators.registryPolicies,
    },
    {
      value: 'apps',
      icon: Package,
      label: t('nav.windowsApplications'),
      count: tabIndicators.apps,
    },
    {
      value: 'fileDeployments',
      icon: FolderOpen,
      label: t('nav.windowsFiles'),
      count: tabIndicators.fileDeployments,
    },
    {
      value: 'assignments',
      icon: UsersRound,
      label: t('windowsConfigurations.form.assignments'),
      count: tabIndicators.assignments,
    },
  ] as const

  const profileName = form.watch('name')

  const groupOptions = (groupsQuery.data ?? []).map((group) => ({
    value: group.id,
    label: group.name,
  }))
  const deviceOptions = (devicesQuery.data ?? []).map((device) => ({
    value: device.id,
    label: device.label,
  }))

  if (isLoading) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="h-10 w-full max-w-3xl" />
        <Skeleton className="h-96 w-full" />
      </div>
    )
  }

  if (loadError) {
    return (
      <div className="rounded-lg border border-destructive/40 bg-card p-8 text-center">
        <p className="text-sm text-destructive">{t('common.loadError')}</p>
        <Button nativeButton={false} variant="outline" className="mt-3" render={<Link to="/windows/configurations" />}>
          {t('windowsConfigurations.editor.backToList')}
        </Button>
      </div>
    )
  }

  const pageTitle = isNew
    ? t('windowsConfigurations.editor.newTitle')
    : profileName.trim() || profileQuery.data?.name || t('windowsConfigurations.editor.newTitle')

  return (
    <PageContainer>
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div className="flex min-w-0 items-center gap-3">
          <Button
            nativeButton={false}
            aria-label={t('windowsConfigurations.editor.backToList')}
            variant="ghost"
            size="icon-sm"
            render={<Link to="/windows/configurations" />}
          >
            <ArrowLeft className="size-4" />
          </Button>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="text-xl font-semibold tracking-tight wrap-anywhere">{pageTitle}</h1>
              <WindowsStatusBadge active={isActive}>
                {t(isActive ? 'windowsConfigurations.status.active' : 'windowsConfigurations.status.draft')}
              </WindowsStatusBadge>
            </div>
            <p className="mt-0.5 text-sm text-muted-foreground">{t('windowsConfigurations.editor.subtitle')}</p>
          </div>
        </div>
        {canMutate && (
          <Button
            type="submit"
            form="config-form"
            disabled={!canMutate || isPending || !profileName.trim() || !groupsQuery.data || !devicesQuery.data}
          >
            {isPending ? t('common.saving') : t('common.save')}
          </Button>
        )}
      </div>

      <Form {...form}>
        <form id="config-form" onSubmit={(event) => void handleSubmit(event)} className="space-y-6">
          <Tabs
            value={activeTab}
            onValueChange={setActiveTab}
            className="gap-4"
          >
            <WindowsTabs label={t('windowsConfigurations.editor.subtitle')} tabs={editorTabs} />

            <TabsContent value="general" className="mt-0">
              <Card>
                <CardHeader>
                  <CardTitle>{t('windowsConfigurations.editor.generalTitle')}</CardTitle>
                  <CardDescription>{t('windowsConfigurations.editor.generalDescription')}</CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                  <FormField
                    control={form.control}
                    name="name"
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel htmlFor="config-name">{t('windowsConfigurations.form.name')}</FormLabel>
                        <FormControl>
                          <Input id="config-name" {...field} readOnly={!canMutate} autoComplete="off" />
                        </FormControl>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                  <FormField
                    control={form.control}
                    name="description"
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel htmlFor="config-description">{t('windowsConfigurations.form.descriptionField')}</FormLabel>
                        <FormControl>
                          <Textarea id="config-description" {...field} readOnly={!canMutate} rows={3} className="resize-none" />
                        </FormControl>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                  <FormField
                    control={form.control}
                    name="isActive"
                    render={({ field }) => (
                      <FormItem>
                        <FormControl>
                          <BoolField
                            id="windows-config-is-active"
                            label={t('windowsConfigurations.form.isActive')}
                            checked={isActive}
                            disabled={!canMutate || isDefault}
                            onCheckedChange={(checked) => {
                              field.onChange(checked)
                              if (!checked) form.setValue('replaceOtherDirectProfiles', false)
                            }}
                          />
                        </FormControl>
                      </FormItem>
                    )}
                  />
                  <FormField
                    control={form.control}
                    name="isDefault"
                    render={({ field }) => (
                      <FormItem>
                        <FormControl>
                          <BoolField
                            id="windows-config-is-default"
                            label={t('windowsConfigurations.form.isDefault')}
                            hint={t('windowsConfigurations.form.isDefaultHint')}
                            disabled={!canMutate}
                            checked={field.value}
                            onCheckedChange={(checked) => {
                              field.onChange(checked)
                              if (checked) {
                                form.setValue('isActive', true)
                              }
                            }}
                          />
                        </FormControl>
                      </FormItem>
                    )}
                  />
                  <FormField
                    control={form.control}
                    name="isPostEnrollmentDefault"
                    render={({ field }) => (
                      <FormItem>
                        <FormControl>
                          <BoolField
                            id="windows-config-is-post-enrollment-default"
                            label={t('windowsConfigurations.form.isPostEnrollmentDefault')}
                            hint={t('windowsConfigurations.form.isPostEnrollmentDefaultHint')}
                            disabled={!canMutate}
                            checked={field.value}
                            onCheckedChange={(checked) => {
                              field.onChange(checked)
                              if (checked) {
                                form.setValue('isActive', true)
                              }
                            }}
                          />
                        </FormControl>
                      </FormItem>
                    )}
                  />
                </CardContent>
              </Card>
            </TabsContent>

            <TabsContent value="deviceRestrictions" className="mt-0">
              <Card>
                <CardHeader>
                  <CardTitle>{t('windowsConfigurations.editor.deviceRestrictionsTitle')}</CardTitle>
                  <CardDescription>{t('windowsConfigurations.editor.deviceRestrictionsDescription')}</CardDescription>
                </CardHeader>
                <CardContent>
                  <WindowsDeviceRestrictionsEditor
                    control={form.control}
                    enabledPresetIds={enabledQuickPolicyIds}
                    onPresetsChange={setEnabledQuickPolicyIds}
                    disabled={!canMutate || isPending}
                  />
                </CardContent>
              </Card>
            </TabsContent>

            <TabsContent value="registryPolicies" className="mt-0">
              <Card>
                <CardHeader>
                  <CardTitle>{t('windowsConfigurations.editor.registryTitle')}</CardTitle>
                  <CardDescription>{t('windowsConfigurations.editor.registryDescription')}</CardDescription>
                </CardHeader>
                <CardContent>
                  <WindowsRegistryPoliciesEditor
                    policies={registryPolicies}
                    onChange={setRegistryPolicies}
                    disabled={!canMutate || isPending}
                  />
                </CardContent>
              </Card>
            </TabsContent>

            <TabsContent value="apps" className="mt-0">
              <Card>
                <CardHeader>
                  <CardTitle>{t('windowsConfigurations.form.requiredApps')}</CardTitle>
                  <CardDescription>{t('windowsConfigurations.requiredApps.hint')}</CardDescription>
                </CardHeader>
                <CardContent>
                  <FormField
                    control={form.control}
                    name="appAssignments"
                    render={({ field }) => (
                      <FormItem>
                        <FormControl>
                          <WindowsProfileAppsSelector
                            apps={softwareAppsQuery.data ?? []}
                            assignments={field.value}
                            onChange={field.onChange}
                            disabled={!canMutate || isPending || softwareAppsQuery.isLoading}
                          />
                        </FormControl>
                      </FormItem>
                    )}
                  />
                </CardContent>
              </Card>
            </TabsContent>

            <TabsContent value="fileDeployments" className="mt-0">
              <Card>
                <CardHeader>
                  <CardTitle>{t('windowsConfigurations.fileDeployments.title')}</CardTitle>
                  <CardDescription>{t('windowsConfigurations.fileDeployments.description')}</CardDescription>
                </CardHeader>
                <CardContent>
                  <WindowsProfileFileDeploymentsEditor
                    files={storedFilesQuery.data ?? []}
                    rules={fileDeploymentRules}
                    onChange={setFileDeploymentRules}
                    disabled={!canMutate || isPending || storedFilesQuery.isLoading}
                  />
                </CardContent>
              </Card>
            </TabsContent>

            <TabsContent value="assignments" className="mt-0">
              <Card>
                <CardHeader>
                  <CardTitle>{t('windowsConfigurations.form.assignments')}</CardTitle>
                  <CardDescription>
                    {t(isActive ? 'windowsConfigurations.assignments.hint' : 'windowsConfigurations.assignments.draft')}
                  </CardDescription>
                </CardHeader>
                <CardContent className="space-y-6">
                  <FormField
                    control={form.control}
                    name="groupIds"
                    render={({ field }) => (
                      <FormItem>
                        <FormControl>
                          <WindowsAssignmentMultiSelect
                            id="windows-config-groups"
                            label={t('windowsConfigurations.assignments.groups')}
                            options={groupOptions}
                            selectedIds={field.value}
                            onChange={field.onChange}
                            disabled={!canMutate || isPending || groupsQuery.isLoading}
                            emptyLabel={t('windowsConfigurations.assignments.noGroups')}
                          />
                        </FormControl>
                      </FormItem>
                    )}
                  />
                  <FormField
                    control={form.control}
                    name="deviceIds"
                    render={({ field }) => (
                      <FormItem>
                        <FormControl>
                          <WindowsAssignmentMultiSelect
                            id="windows-config-devices"
                            label={t('windowsConfigurations.assignments.devices')}
                            options={deviceOptions}
                            selectedIds={field.value}
                            onChange={(ids) => {
                              form.setValue('replaceOtherDirectProfiles', false)
                              field.onChange(ids)
                            }}
                            disabled={!canMutate || isPending || devicesQuery.isLoading}
                            emptyLabel={t('windowsConfigurations.assignments.noDevices')}
                          />
                        </FormControl>
                      </FormItem>
                    )}
                  />
                  {isActive && deviceIds.length > 0 && (
                    <BoolField
                      id="windows-config-replace-direct"
                      label={t('windowsConfigurations.assignments.replace')}
                      hint={t('windowsConfigurations.assignments.replaceHint', { count: deviceIds.length })}
                      checked={form.watch('replaceOtherDirectProfiles')}
                      onCheckedChange={(checked) => form.setValue('replaceOtherDirectProfiles', checked)}
                      disabled={!canMutate || isPending}
                    />
                  )}
                </CardContent>
              </Card>
            </TabsContent>
          </Tabs>
        </form>
      </Form>
    </PageContainer>
  )
}
