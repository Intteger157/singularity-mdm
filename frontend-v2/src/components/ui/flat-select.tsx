import { Select } from '@base-ui/react/select'
import { Check, ChevronDown } from 'lucide-react'
import { cn } from '@/lib/utils'

export interface FlatSelectOption {
  value: string
  label: string
  disabled?: boolean
}

interface FlatSelectProps {
  value: string
  onChange: (value: string) => void
  options: FlatSelectOption[]
  disabled?: boolean
  placeholder?: string
  className?: string
  id?: string
  'aria-label'?: string
  'aria-describedby'?: string
}

export const selectTriggerClass =
  'flex h-8 w-full min-w-0 items-center justify-between gap-2 rounded-lg border border-input bg-transparent px-2.5 text-left text-sm text-foreground outline-none transition-colors hover:border-ring focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50 dark:bg-input/30'

export const selectPopupClass =
  'max-h-[min(18rem,var(--available-height))] w-(--anchor-width) max-w-(--available-width) overflow-y-auto overscroll-contain rounded-lg border bg-popover p-1 text-sm text-popover-foreground shadow-md'

export const selectOptionClass =
  'relative flex cursor-pointer items-center rounded-md py-2 pr-8 pl-2.5 wrap-anywhere outline-none select-none data-highlighted:bg-accent data-highlighted:text-accent-foreground data-disabled:cursor-not-allowed data-disabled:opacity-50'

export function FlatSelect({
  value, onChange, options, disabled, placeholder, className, id,
  'aria-label': ariaLabel, 'aria-describedby': describedBy,
}: FlatSelectProps) {
  const selected = options.find((option) => option.value === value)

  return (
    <Select.Root
      id={id}
      items={options}
      value={selected?.value ?? null}
      disabled={disabled}
      onValueChange={(next) => {
        if (next != null) onChange(next)
      }}
    >
      <Select.Trigger aria-label={ariaLabel} aria-describedby={describedBy} className={cn(selectTriggerClass, className)}>
        <span className={cn('truncate', !selected && 'text-muted-foreground')} title={selected?.label}>
          {selected?.label ?? placeholder ?? '—'}
        </span>
        <ChevronDown className="size-4 shrink-0 text-muted-foreground" />
      </Select.Trigger>
      <Select.Portal>
        <Select.Positioner alignItemWithTrigger={false} sideOffset={4} className="z-50">
          <Select.Popup className={selectPopupClass}>
            <Select.List>
              {options.map((option) => (
                <Select.Item
                  key={option.value}
                  value={option.value}
                  label={option.label}
                  disabled={option.disabled}
                  className={selectOptionClass}
                >
                  <Select.ItemText>{option.label}</Select.ItemText>
                  <Select.ItemIndicator className="absolute right-2">
                    <Check className="size-4" />
                  </Select.ItemIndicator>
                </Select.Item>
              ))}
            </Select.List>
          </Select.Popup>
        </Select.Positioner>
      </Select.Portal>
    </Select.Root>
  )
}
