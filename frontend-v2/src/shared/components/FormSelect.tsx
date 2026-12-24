import { cn } from '@/lib/utils'
import { Label } from '@/components/ui/label'
import { FlatSelect } from '@/components/ui/flat-select'

interface FormSelectOption {
  value: string | number
  label: string
}

interface FormSelectProps {
  id: string
  label: string
  value: string | number
  options: FormSelectOption[]
  onChange: (value: string) => void
  disabled?: boolean
  placeholder?: string
  hint?: string
  className?: string
}

export function FormSelect({
  id,
  label,
  value,
  options,
  onChange,
  disabled = false,
  placeholder,
  hint,
  className,
}: FormSelectProps) {
  return (
    <div className={cn('space-y-2', className)}>
      <Label htmlFor={id}>{label}</Label>
      <FlatSelect
        id={id}
        value={String(value)}
        disabled={disabled}
        placeholder={placeholder}
        onChange={onChange}
        aria-describedby={hint ? id + '-hint' : undefined}
        options={options.map((option) => ({ ...option, value: String(option.value) }))}
      />
      {hint ? <p id={id + '-hint'} className="text-xs text-muted-foreground">{hint}</p> : null}
    </div>
  )
}
