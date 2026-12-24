import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { FormSelect } from '@/shared/components/FormSelect'

interface RecipientSelectProps {
  id: string
  label: string
  placeholder: string
  value: number
  onChange: (value: number) => void
  query: {
    data?: { id?: number; name: string }[]
    isLoading: boolean
    error: unknown
    refetch: () => void
  }
}

export function RecipientSelect({ id, label, placeholder, value, onChange, query }: RecipientSelectProps) {
  const { t } = useTranslation()
  const options = (query.data ?? []).flatMap((item) =>
    item.id ? [{ value: item.id, label: item.name }] : [],
  )

  if (query.error) {
    return (
      <div role="alert" className="flex items-center justify-between gap-2 text-destructive">
        {t('common.loadError')}
        <Button type="button" variant="outline" onClick={() => query.refetch()}>{t('common.retry')}</Button>
      </div>
    )
  }

  return (
    <FormSelect
      id={id}
      label={label}
      value={value}
      onChange={(next) => onChange(Number(next))}
      options={options}
      disabled={query.isLoading || !options.length}
      placeholder={query.isLoading ? t('common.loading') : options.length ? placeholder : t('common.emptyList')}
    />
  )
}
