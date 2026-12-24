import { Combobox } from '@base-ui/react/combobox'
import { Check, ChevronDown, Search } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { selectOptionClass, selectPopupClass, selectTriggerClass } from '@/components/ui/flat-select'
import { cn } from '@/lib/utils'
import { Label } from '@/components/ui/label'
import { sanitizeAssignmentIds } from '@/features/windows/configurations/utils/windows-config-form'
import { formatDisplayText } from '@/features/windows/configurations/utils/profile-app-assignments'

export interface AssignmentOption {
  value: number
  label: string
}

interface WindowsAssignmentMultiSelectProps {
  id: string
  label: string
  options: AssignmentOption[]
  selectedIds: number[]
  onChange: (selectedIds: number[]) => void
  disabled?: boolean
  emptyLabel?: string
}

export function WindowsAssignmentMultiSelect({
  id,
  label,
  options,
  selectedIds,
  onChange,
  disabled = false,
  emptyLabel,
}: WindowsAssignmentMultiSelectProps) {
  const { t } = useTranslation()
  const labels = useMemo(
    () => new Map(options.map((option) => [option.value, formatDisplayText(option.label)])),
    [options],
  )
  const ids = sanitizeAssignmentIds(selectedIds)
  const displayName = (value: number) => labels.get(value) ?? '#' + value

  return (
    <div className="space-y-2">
      <Label htmlFor={id}>{label}</Label>
      <Combobox.Root
        multiple
        autoHighlight
        items={Array.from(labels.keys())}
        itemToStringLabel={displayName}
        value={ids}
        onValueChange={onChange}
        disabled={disabled}
      >
        <Combobox.Trigger id={id} className={selectTriggerClass}>
          <span className="truncate">
            {ids.length ? ids.map(displayName).join(', ') : t('windowsConfigurations.assignments.noneSelected')}
          </span>
          <ChevronDown className="size-4 shrink-0 text-muted-foreground" />
        </Combobox.Trigger>
        <Combobox.Portal>
          <Combobox.Positioner sideOffset={4} className="z-50">
            <Combobox.Popup className={cn(selectPopupClass, 'flex flex-col overflow-hidden')}>
              <div className="flex shrink-0 items-center gap-2 border-b bg-popover px-2">
                <Search className="size-4 shrink-0 text-muted-foreground" />
                <Combobox.Input
                  aria-label={label}
                  placeholder={t('windowsConfigurations.assignments.search')}
                  className="h-9 min-w-0 flex-1 outline-none"
                />
              </div>
              <Combobox.Empty className="p-3 text-center text-muted-foreground empty:hidden">
                {options.length ? t('windowsConfigurations.assignments.empty') : (emptyLabel ?? t('windowsConfigurations.assignments.empty'))}
              </Combobox.Empty>
              <Combobox.List className="min-h-0 overflow-y-auto overscroll-contain">
                {(value: number) => (
                  <Combobox.Item key={value} value={value} className={selectOptionClass}>
                    {displayName(value)}
                    <Combobox.ItemIndicator className="absolute right-2">
                      <Check className="size-4" />
                    </Combobox.ItemIndicator>
                  </Combobox.Item>
                )}
              </Combobox.List>
            </Combobox.Popup>
          </Combobox.Positioner>
        </Combobox.Portal>
      </Combobox.Root>
      {ids.length > 0 && (
        <p className="text-xs text-muted-foreground">
          {t('windowsConfigurations.assignments.selectedCount', { count: ids.length })}
        </p>
      )}
    </div>
  )
}
