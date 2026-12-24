import { useTranslation } from 'react-i18next'
import { ManagementSearch } from '@/shared/components/ManagementSearch'

interface DeviceTableSearchProps {
  query: string
  onChange: (value: string) => void
  placeholder: string
  count: number
}

export function DeviceTableSearch({ query, onChange, placeholder, count }: DeviceTableSearchProps) {
  const { t } = useTranslation()
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 border-b p-3">
      <ManagementSearch className="max-w-sm" value={query} onChange={onChange} placeholder={placeholder} />
      <span role="status" className="text-xs text-muted-foreground tabular-nums">
        {t('common.list.count', { count })}
      </span>
    </div>
  )
}
