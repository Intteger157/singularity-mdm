import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { ArrowLeft, Palette, QrCode } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import {
  type AndroidEnrollmentDefaults,
  type LauncherDesignDefaults,
  type Settings,
} from '@/features/settings/api/settings-api'
import {
  useSettingsQuery,
  useUpdateAndroidEnrollmentMutation,
  useUpdateDesignSettingsMutation,
} from '@/features/settings/hooks/use-settings'
import { useConfigurationsQuery } from '@/features/configurations/hooks/use-configurations'
import { ConfigurationDesignTab } from '@/features/configurations/components/editor/ConfigurationDesignTab'
import { useGroupsQuery } from '@/features/groups/hooks/use-groups'
import { PageContainer, PageHeader, PAGE_FLAT_CARD_CLASS } from '@/shared/layout/page-layout'
import { BoolField } from '@/shared/components/BoolField'
import { FormSelect } from '@/shared/components/FormSelect'
import { ManagementTabs } from '@/shared/components/ManagementTabs'
import { Tabs, TabsContent } from '@/components/ui/tabs'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'

export function AndroidDefaultsPage() {
  const { t } = useTranslation()
  const settings = useSettingsQuery()

  return (
    <PageContainer>
      <PageHeader
        title={t('configurations.defaults.title')}
        description={t('configurations.defaults.description')}
      >
        <Button type="button" variant="outline" nativeButton={false} render={<Link to="/configurations" />}>
          <ArrowLeft className="size-4" />
          {t('configurations.title')}
        </Button>
      </PageHeader>
      {settings.data ? (
        <AndroidDefaultsForms settings={settings.data} />
      ) : settings.isPending ? (
        <p className="text-sm text-muted-foreground">{t('common.loading')}</p>
      ) : (
        <div className="space-y-2">
          <p className="text-sm text-destructive">{t('common.loadError')}</p>
          <Button type="button" variant="outline" onClick={() => void settings.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      )}
    </PageContainer>
  )
}

function AndroidDefaultsForms({ settings }: { settings: Settings }) {
  const { t } = useTranslation()
  const designMutation = useUpdateDesignSettingsMutation()
  const enrollmentMutation = useUpdateAndroidEnrollmentMutation()
  const configurations = useConfigurationsQuery()
  const groups = useGroupsQuery()
  const [designDraft, setDesignDraft] = useState<LauncherDesignDefaults>({})
  const [enrollmentDraft, setEnrollmentDraft] = useState<Partial<AndroidEnrollmentDefaults>>({})

  const baseLanguage = !settings.useDefaultLanguage &&
    (settings.language === 'en_US' || settings.language === 'ru_RU') ? settings.language : ''
  const enrollment: AndroidEnrollmentDefaults = {
    createNewDevices: settings.createNewDevices === true,
    newDeviceConfigurationId: settings.newDeviceConfigurationId ?? null,
    newDeviceGroupId: settings.newDeviceGroupId ?? null,
    language: baseLanguage,
    ...enrollmentDraft,
  }

  async function saveDesign() {
    const design = { ...settings, ...designDraft }
    try {
      await designMutation.mutateAsync({
        backgroundColor: design.backgroundColor,
        textColor: design.textColor,
        backgroundImageUrl: design.backgroundImageUrl,
        iconSize: design.iconSize ?? 'SMALL',
        desktopHeader: design.desktopHeader ?? 'NO_HEADER',
        desktopHeaderTemplate: design.desktopHeaderTemplate,
      })
      setDesignDraft({})
      toast.success(t('settings.design.saved'))
    } catch {
      toast.error(t('settings.saveError'))
    }
  }

  async function saveEnrollment() {
    try {
      await enrollmentMutation.mutateAsync(enrollment)
      setEnrollmentDraft({})
      toast.success(t('configurations.defaults.enrollmentSaved'))
    } catch {
      toast.error(t('settings.saveError'))
    }
  }

  return (
    <Tabs defaultValue="design">
      <ManagementTabs
        label={t('configurations.defaults.title')}
        tabs={[
          { value: 'design', label: t('configurations.editor.tabs.design'), icon: Palette },
          { value: 'enrollment', label: t('configurations.defaults.enrollment'), icon: QrCode },
        ]}
      />
      <TabsContent value="design">
        <ConfigurationDesignTab
          draft={{ iconSize: 'SMALL', ...settings, ...designDraft }}
          onChange={(patch) => setDesignDraft((previous) => ({ ...previous, ...patch }))}
          defaults
          saving={designMutation.isPending}
        >
          <Button
            type="button"
            size="sm"
            disabled={designMutation.isPending || !Object.keys(designDraft).length}
            onClick={() => void saveDesign()}
          >
            {t('common.save')}
          </Button>
        </ConfigurationDesignTab>
      </TabsContent>
      <TabsContent value="enrollment">
        <Card size="sm" className={PAGE_FLAT_CARD_CLASS}>
          <CardHeader>
            <CardTitle>{t('configurations.defaults.enrollment')}</CardTitle>
            <CardDescription>{t('configurations.defaults.enrollmentHint')}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <FormSelect
              id="enrollment-language"
              label={t('configurations.defaults.language')}
              hint={t('configurations.defaults.languageHint')}
              value={enrollment.language}
              disabled={enrollmentMutation.isPending}
              options={[
                { value: '', label: t('configurations.defaults.keepLanguage') },
                { value: 'ru_RU', label: t('language.ru') },
                { value: 'en_US', label: t('language.en') },
              ]}
              onChange={(value) => setEnrollmentDraft((previous) => ({
                ...previous,
                language: value === 'en_US' || value === 'ru_RU' ? value : '',
              }))}
            />
            <BoolField
              id="allow-automatic-android-enrollment"
              label={t('configurations.defaults.automaticEnrollment')}
              checked={enrollment.createNewDevices}
              disabled={enrollmentMutation.isPending}
              onCheckedChange={(createNewDevices) => setEnrollmentDraft((previous) => ({ ...previous, createNewDevices }))}
            />
            {enrollment.createNewDevices && (
              <div className="grid gap-4 sm:grid-cols-2">
                <FormSelect
                  id="enrollment-configuration"
                  label={t('configurations.defaults.defaultConfiguration')}
                  value={enrollment.newDeviceConfigurationId ?? 0}
                  disabled={!configurations.data || enrollmentMutation.isPending}
                  options={[
                    { value: 0, label: t('configurations.defaults.noDefaultConfiguration') },
                    ...configurations.data?.filter((item) => item.id != null)
                      .map((item) => ({ value: item.id!, label: item.name })) ?? [],
                  ]}
                  onChange={(value) => setEnrollmentDraft((previous) => ({
                    ...previous, newDeviceConfigurationId: Number(value) || null,
                  }))}
                />
                <FormSelect
                  id="enrollment-group"
                  label={t('configurations.defaults.defaultGroup')}
                  value={enrollment.newDeviceGroupId ?? 0}
                  disabled={!groups.data || enrollmentMutation.isPending}
                  options={[
                    { value: 0, label: t('configurations.defaults.noDefaultGroup') },
                    ...groups.data?.filter((item) => item.id != null && !item.common)
                      .map((item) => ({ value: item.id!, label: item.name })) ?? [],
                  ]}
                  onChange={(value) => setEnrollmentDraft((previous) => ({
                    ...previous, newDeviceGroupId: Number(value) || null,
                  }))}
                />
                {(configurations.isError || groups.isError) && (
                  <p className="text-sm text-destructive sm:col-span-2">{t('common.loadError')}</p>
                )}
              </div>
            )}
            <Button
              type="button"
              size="sm"
              disabled={enrollmentMutation.isPending || !Object.keys(enrollmentDraft).length}
              onClick={() => void saveEnrollment()}
            >
              {t('common.save')}
            </Button>
          </CardContent>
        </Card>
      </TabsContent>
    </Tabs>
  )
}
