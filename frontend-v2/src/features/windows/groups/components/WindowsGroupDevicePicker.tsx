import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Check, Loader2, Search } from 'lucide-react'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { cn } from '@/lib/utils'

export interface WindowsGroupDeviceOption {
  id: number
  label: string
}

interface WindowsGroupDevicePickerProps {
  id: string
  label: string
  options: WindowsGroupDeviceOption[]
  selectedIds: number[]
  onChange: (selectedIds: number[]) => void
  isLoading?: boolean
}

export function WindowsGroupDevicePicker({
  id,
  label,
  options,
  selectedIds,
  onChange,
  isLoading = false,
}: WindowsGroupDevicePickerProps) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')

  const filteredOptions = useMemo(() => {
    const query = search.trim().toLowerCase()
    if (!query) {
      return options
    }
    return options.filter((option) => option.label.toLowerCase().includes(query))
  }, [options, search])

  const toggleDevice = (deviceId: number) => {
    if (selectedIds.includes(deviceId)) {
      onChange(selectedIds.filter((value) => value !== deviceId))
      return
    }
    onChange([...selectedIds, deviceId])
  }

  return (
    <div className="space-y-2">
      <Label htmlFor={id}>{label}</Label>
      <div className="rounded-lg border bg-background">
        <div className="border-b p-2">
          <div className="relative">
            <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              id={id}
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              placeholder={t('windowsGroups.form.devicesSearchPlaceholder')}
              className="pl-8"
              disabled={isLoading}
            />
          </div>
        </div>

        <div className="max-h-52 overflow-y-auto p-2">
          {isLoading ? (
            <div className="flex items-center justify-center gap-2 py-8 text-sm text-muted-foreground">
              <Loader2 className="size-4 animate-spin" />
              {t('common.loading')}
            </div>
          ) : filteredOptions.length === 0 ? (
            <p className="py-6 text-center text-sm text-muted-foreground">
              {t('windowsGroups.form.devicesEmpty')}
            </p>
          ) : (
            <ul className="space-y-1">
              {filteredOptions.map((option) => {
                const checked = selectedIds.includes(option.id)
                return (
                  <li key={option.id}>
                    <button
                      type="button"
                      aria-pressed={checked}
                      onClick={() => toggleDevice(option.id)}
                      className={cn(
                        'flex w-full items-start gap-2 rounded-md px-2 py-1.5 text-left text-sm transition-colors',
                        'hover:bg-muted',
                        checked && 'bg-accent/70',
                      )}
                    >
                      <span
                        className={cn(
                          'mt-0.5 flex size-4 shrink-0 items-center justify-center rounded border border-input',
                          checked && 'border-primary bg-primary text-primary-foreground',
                        )}
                        aria-hidden
                      >
                        {checked ? <Check className="size-3" /> : null}
                      </span>
                      <span className="min-w-0 leading-snug wrap-anywhere">{option.label}</span>
                    </button>
                  </li>
                )
              })}
            </ul>
          )}
        </div>
      </div>
      <p className="text-xs text-muted-foreground">
        {t('windowsGroups.form.devicesSelectedCount', { count: selectedIds.length })}
      </p>
    </div>
  )
}
