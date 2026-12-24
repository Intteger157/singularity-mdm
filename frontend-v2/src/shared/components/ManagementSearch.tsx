import { useRef, type RefObject } from 'react'
import { useTranslation } from 'react-i18next'
import { Loader2, Search, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'

interface ManagementSearchProps {
  value: string
  onChange: (value: string) => void
  placeholder: string
  className?: string
  busy?: boolean
  inputRef?: RefObject<HTMLInputElement | null>
}

export function ManagementSearch({ value, onChange, placeholder, className, inputRef, busy }: ManagementSearchProps) {
  const { t } = useTranslation()
  const ref = useRef<HTMLInputElement>(null)
  const search = inputRef ?? ref
  const clear = () => {
    onChange('')
    search.current?.focus()
  }

  return (
    <div className={cn('relative w-full min-w-0', className)}>
      {busy
        ? <Loader2 className="pointer-events-none absolute top-2 left-2.5 size-4 animate-spin text-muted-foreground" />
        : <Search className="pointer-events-none absolute top-2 left-2.5 size-4 text-muted-foreground" />}
      <Input
        ref={search}
        role="searchbox"
        aria-busy={busy}
        className="bg-background px-9"
        aria-label={placeholder}
        placeholder={placeholder}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        onKeyDown={(event) => {
          // Search filters as you type. Enter must not submit an enclosing form.
          if (event.key === 'Enter' && !event.nativeEvent.isComposing) event.preventDefault()
          if (event.key === 'Escape' && value) {
            event.stopPropagation()
            clear()
          }
        }}
      />
      {value && (
        <Button
          type="button" variant="ghost" size="icon-sm"
          className="absolute top-0.5 right-0.5"
          aria-label={t('common.clear')} onClick={clear}
        >
          <X />
        </Button>
      )}
    </div>
  )
}
