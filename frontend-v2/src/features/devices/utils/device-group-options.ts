import type { LookupItem, SelectOption } from '@/shared/api/types/device'

// A filtered directory may omit groups that are still assigned to the device.
export function getDeviceGroupOptions(options: SelectOption[] = [], assigned: LookupItem[] = []) {
  const groups = new Map(options.map((option) => [Number(option.value), option]))
  for (const { id, name } of assigned) {
    if (!groups.has(id)) groups.set(id, { value: String(id), label: name })
  }
  return [...groups.values()]
}
