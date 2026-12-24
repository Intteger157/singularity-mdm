import { zodResolver } from '@hookform/resolvers/zod'
import { useEffect, useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { useQuery } from '@tanstack/react-query'
import { z } from 'zod'
import {
  fetchConfigurationOptions,
  fetchGroupOptions,
} from '@/features/devices/api/devices-api'
import { getDeviceGroupOptions } from '@/features/devices/utils/device-group-options'
import { useUpsertDeviceMutation } from '@/features/devices/hooks/use-device-mutations'
import { ConfirmDeleteDialog } from '@/shared/components/ConfirmDeleteDialog'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { FlatSelect } from '@/components/ui/flat-select'
import { ManagementSearch } from '@/shared/components/ManagementSearch'
import { Textarea } from '@/components/ui/textarea'
import type { DeviceUpsertPayload, DeviceView, SelectOption } from '@/shared/api/types/device'
import { ApiError } from '@/shared/api/types/api-response'
import { toast } from 'sonner'

const deviceFormSchema = (required: string, invalidNumber: string) => z.object({
  number: z
    .string()
    .trim()
    .min(1, required)
    .regex(/^[^/?&]+$/, invalidNumber),
  description: z.string().optional(),
  configurationId: z.number().int().positive(required),
  groupIds: z.array(z.number()),
})

type DeviceFormValues = z.infer<ReturnType<typeof deviceFormSchema>>

interface DeviceFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  device?: DeviceView | null
  groupOptions?: SelectOption[]
}

function buildUpsertPayload(
  device: DeviceView | null | undefined,
  values: DeviceFormValues,
  groupOptions: SelectOption[],
  migrationOldNumber?: string,
): DeviceUpsertPayload {
  const groups = values.groupIds
    .map((id) => groupOptions.find((g) => Number(g.value) === id))
    .filter((g): g is SelectOption => g != null)
    .map((g) => ({ id: Number(g.value), name: g.label }))

  return {
    id: device?.id,
    number: values.number.trim(),
    description: values.description?.trim() || undefined,
    configurationId: values.configurationId,
    groups,
    oldNumber: migrationOldNumber ?? device?.oldNumber,
  }
}

export function DeviceFormDialog({
  open,
  onOpenChange,
  device,
  groupOptions: groupOptionsProp,
}: DeviceFormDialogProps) {
  const { t } = useTranslation()
  const isEdit = device != null
  const upsertMutation = useUpsertDeviceMutation()
  const saving = upsertMutation.isPending
  const [migrationConfirmOpen, setMigrationConfirmOpen] = useState(false)
  const [pendingValues, setPendingValues] = useState<DeviceFormValues | null>(null)

  const isMigrationInProgress = Boolean(device?.oldNumber)
  const isEnrolled = (device?.lastUpdate ?? 0) > 0

  const configurationsQuery = useQuery({
    queryKey: ['configurations', 'device-options'],
    queryFn: fetchConfigurationOptions,
    enabled: open,
  })

  const groupsQuery = useQuery({
    queryKey: ['groups', 'device-options'],
    queryFn: fetchGroupOptions,
    enabled: open && groupOptionsProp == null,
  })

  const [groupSearch, setGroupSearch] = useState('')
  const groupOptions = getDeviceGroupOptions(groupOptionsProp ?? groupsQuery.data, device?.groups)
  const visibleGroups = groupOptions.filter((option) =>
    option.label.toLowerCase().includes(groupSearch.trim().toLowerCase()),
  )

  const form = useForm<DeviceFormValues>({
    resolver: zodResolver(deviceFormSchema(t('devices.form.required'), t('devices.form.invalidNumber'))),
    defaultValues: {
      number: '',
      description: '',
      configurationId: 0,
      groupIds: [],
    },
  })

  useEffect(() => {
    if (!open) {
      setMigrationConfirmOpen(false)
      setPendingValues(null)
      return
    }

    setGroupSearch('')
    if (device) {
      form.reset({
        number: device.number,
        description: device.description ?? '',
        configurationId: device.configurationId,
        groupIds: device.groups?.map((g) => g.id) ?? [],
      })
    } else {
      form.reset({
        number: '',
        description: '',
        configurationId: 0,
        groupIds: [],
      })
    }
  }, [open, device, form])

  useEffect(() => {
    const first = configurationsQuery.data?.[0]
    if (open && !device && first && !form.getValues('configurationId')) {
      form.setValue('configurationId', Number(first.value))
    }
  }, [open, device, form, configurationsQuery.data])

  const configurations = configurationsQuery.data ?? []
  const groupsError = groupOptionsProp == null && groupsQuery.isError
  const optionsLoading = configurationsQuery.isLoading || (groupOptionsProp == null && groupsQuery.isLoading)
  let optionsError: string | null = null
  if (configurationsQuery.isError) optionsError = 'devices.form.configurationError'
  else if (groupsError) optionsError = 'devices.form.groupsError'
  else if (!optionsLoading && !configurations.length) optionsError = 'devices.form.noConfigurations'
  const ready = !optionsLoading && !optionsError

  const duplicateNumber = form.formState.errors.number?.type === 'duplicate'
  useEffect(() => {
    if (duplicateNumber && !saving && !migrationConfirmOpen) form.setFocus('number')
  }, [duplicateNumber, saving, migrationConfirmOpen, form])

  const saveDevice = async (values: DeviceFormValues, migrationOldNumber?: string) => {
    try {
      await upsertMutation.mutateAsync(
        buildUpsertPayload(device, values, groupOptions, migrationOldNumber),
      )
      toast.success(isEdit ? t('devices.form.updated') : t('devices.form.created'))
      onOpenChange(false)
    } catch (error) {
      const key = error instanceof ApiError ? error.messageKey : undefined
      if (key === 'error.duplicate.device') {
        setMigrationConfirmOpen(false)
        setPendingValues(null)
        form.setError('number', { type: 'duplicate', message: t('devices.form.duplicateNumber') })
      } else {
        toast.error(t(key === 'error.device.limit' ? 'devices.form.limitReached' : 'devices.form.error'))
      }
    }
  }

  const onSubmit = async (values: DeviceFormValues) => {
    if (!ready || saving) return
    if (!configurations.some((option) => Number(option.value) === values.configurationId)) {
      form.setError('configurationId', { type: 'required', message: t('devices.form.selectConfiguration') })
      return
    }

    if (device && isEnrolled && values.number !== device.number) {
      setPendingValues(values)
      setMigrationConfirmOpen(true)
      return
    }

    await saveDevice(values)
  }

  return (
    <>
      <Dialog open={open} onOpenChange={(next) => { if (!saving) onOpenChange(next) }}>
        <DialogContent
          showCloseButton={!saving}
          className="max-h-[calc(100dvh-2rem)] gap-0 overflow-hidden p-0 wrap-anywhere sm:max-w-xl"
        >
          <DialogHeader className="shrink-0 px-4 pt-4 pr-10 sm:px-6 sm:pt-6 sm:pr-10">
            <DialogTitle>
              {isEdit ? t('devices.form.editTitle') : t('devices.form.addTitle')}
            </DialogTitle>
            <DialogDescription>
              {isEdit ? t('devices.form.editDescription') : t('devices.form.addDescription')}
            </DialogDescription>
          </DialogHeader>

          <Form {...form}>
            <form
              id="device-form"
              onSubmit={form.handleSubmit(onSubmit)}
              className="min-h-0 space-y-4 overflow-y-auto p-4 sm:px-6"
            >
              {optionsError && (
                <div role="alert" className="flex flex-wrap items-center justify-between gap-2 text-sm text-destructive">
                  {t(optionsError)}
                  <Button type="button" variant="outline" onClick={() => {
                    void configurationsQuery.refetch()
                    if (groupOptionsProp == null) void groupsQuery.refetch()
                  }}>
                    {t('common.retry')}
                  </Button>
                </div>
              )}
              <div className="grid gap-4 sm:grid-cols-2">
                <FormField
                  control={form.control}
                  name="number"
                  render={({ field, fieldState }) => (
                    <FormItem>
                      <FormLabel htmlFor="device-number">{t('devices.form.number')}</FormLabel>
                      <FormControl>
                        <Input
                          id="device-number"
                          {...field}
                          autoComplete="off"
                          aria-required="true"
                          aria-invalid={fieldState.invalid}
                          aria-describedby={fieldState.error ? 'device-number-error' : undefined}
                          disabled={isMigrationInProgress || saving}
                          title={
                            isMigrationInProgress ? t('devices.form.numberLocked') : undefined
                          }
                        />
                      </FormControl>
                      {isMigrationInProgress && (
                        <p className="text-xs text-muted-foreground">{t('devices.form.numberLocked')}</p>
                      )}
                      <FormMessage id="device-number-error" role="alert" />
                    </FormItem>
                  )}
                />

                <FormField
                  control={form.control}
                  name="configurationId"
                  render={({ field, fieldState }) => (
                    <FormItem>
                      <FormLabel htmlFor="device-configuration">{t('devices.form.configuration')}</FormLabel>
                      <FormControl>
                        <FlatSelect
                          id="device-configuration"
                          value={String(field.value)}
                          disabled={configurationsQuery.isError || !configurations.length || saving}
                          aria-describedby={fieldState.error ? 'device-configuration-error' : undefined}
                          onChange={(value) => field.onChange(Number(value))}
                          options={configurations}
                          placeholder={t(configurationsQuery.isLoading ? 'devices.form.loadingOptions' : 'devices.form.selectConfiguration')}
                        />
                      </FormControl>
                      <FormMessage id="device-configuration-error" role="alert" />
                    </FormItem>
                  )}
                />
              </div>

              <FormField
                control={form.control}
                name="description"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel htmlFor="device-description">{t('devices.form.description')}</FormLabel>
                    <FormControl>
                      <Textarea disabled={saving} id="device-description" {...field} rows={3} className="resize-none" />
                    </FormControl>
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name="groupIds"
                render={({ field }) => (
                  <FormItem>
                    <fieldset disabled={saving} className="min-w-0 space-y-2">
                      <legend className="text-sm font-medium">
                        {t('devices.form.groups')} <span className="text-muted-foreground">({field.value.length})</span>
                      </legend>
                      {groupOptions.length > 6 && (
                        <ManagementSearch
                          value={groupSearch} onChange={setGroupSearch}
                          placeholder={t('groups.searchPlaceholder')}
                        />
                      )}
                      <div className="max-h-40 divide-y overflow-y-auto rounded-lg border border-input empty:hidden">
                        {!groupsError && visibleGroups.length === 0 && (
                          <p className="p-3 text-center text-sm text-muted-foreground">
                            {groupsQuery.isLoading
                              ? t('common.loading')
                              : t(groupSearch.trim() ? 'common.list.noMatches' : 'devices.form.noGroups')}
                          </p>
                        )}
                        {visibleGroups.map((group) => {
                          const groupId = Number(group.value)
                          const checked = field.value.includes(groupId)
                          return (
                            <label
                              key={group.value}
                              className="flex cursor-pointer items-center gap-2 px-3 py-2 text-sm hover:bg-muted/40"
                            >
                              <input
                                type="checkbox"
                                className="size-4 shrink-0 accent-primary"
                                checked={checked}
                                disabled={groupsQuery.isLoading || groupsError}
                                onChange={(e) => {
                                  if (e.target.checked) {
                                    field.onChange([...field.value, groupId])
                                  } else {
                                    field.onChange(field.value.filter((id) => id !== groupId))
                                  }
                                }}
                              />
                              {group.label}
                            </label>
                          )
                        })}
                      </div>
                    </fieldset>
                  </FormItem>
                )}
              />
            </form>
            <DialogFooter className="mt-0 flex-row justify-end p-4 sm:px-6 sm:pb-6">
              <Button type="button" variant="outline" disabled={saving} onClick={() => onOpenChange(false)}>
                {t('devices.form.cancel')}
              </Button>
              <Button type="submit" form="device-form" disabled={!ready || saving}>
                {saving ? t('devices.form.saving') : t(isEdit ? 'devices.form.save' : 'common.add')}
              </Button>
            </DialogFooter>
          </Form>
        </DialogContent>
      </Dialog>

      <ConfirmDeleteDialog
        open={migrationConfirmOpen}
        onOpenChange={(nextOpen) => {
          if (saving) return
          setMigrationConfirmOpen(nextOpen)
          if (!nextOpen) {
            setPendingValues(null)
          }
        }}
        title={t('devices.form.migrationTitle')}
        description={t('devices.form.migrationWarning')}
        confirmLabel={t('devices.form.migrationConfirm')}
        pendingLabel={t('devices.form.saving')}
        confirmVariant="default"
        isPending={saving}
        onConfirm={() => {
          if (pendingValues && device && !saving) void saveDevice(pendingValues, device.number)
        }}
      />
    </>
  )
}
