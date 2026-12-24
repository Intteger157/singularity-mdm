import { ArrowDownUp } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { FlatSelect } from '@/components/ui/flat-select'
import {
  DEVICE_LIST_SORT_PRESETS,
  type DeviceListSortPreset,
} from '@/features/devices/lib/device-list-sort'
import type { Platform } from '@/shared/api/types/platform'

interface DeviceListSortSelectProps {
  platform: Platform
  value: string
  onChange: (presetId: string) => void
}

export function DeviceListSortSelect({ platform, value, onChange }: DeviceListSortSelectProps) {
  const { t } = useTranslation()
  const presets = DEVICE_LIST_SORT_PRESETS[platform]
  const selectId = `device-list-sort-${platform}`

  return (
    <div className="relative w-full @2xl:w-72">
      <ArrowDownUp
        className="pointer-events-none absolute left-2.5 top-1/2 size-4 -translate-y-1/2 text-muted-foreground"
        aria-hidden="true"
      />
      <FlatSelect
        id={selectId}
        aria-label={t('devices.sort.label')}
        value={value}
        onChange={onChange}
        className="bg-background pl-9"
        options={presets.map((preset: DeviceListSortPreset) => ({ value: preset.id, label: t(preset.labelKey) }))}
      />
    </div>
  )
}
