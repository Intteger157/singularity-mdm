import { Columns3 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { androidDeviceColumns, type AndroidDeviceColumn } from '@/features/devices/lib/android-device-columns'

interface DeviceColumnsMenuProps {
  hiddenColumns: AndroidDeviceColumn[]
  onChange: (columns: AndroidDeviceColumn[]) => void
}

export function DeviceColumnsMenu({ hiddenColumns, onChange }: DeviceColumnsMenuProps) {
  const { t } = useTranslation()

  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button type="button" variant="outline" />}>
        <Columns3 className="size-4" />
        {t('devices.columnPicker.title')}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto min-w-48">
        {androidDeviceColumns.map((column) => (
          <DropdownMenuCheckboxItem
            key={column}
            checked={!hiddenColumns.includes(column)}
            closeOnClick={false}
            onCheckedChange={(visible) => onChange(
              visible ? hiddenColumns.filter((hidden) => hidden !== column) : [...hiddenColumns, column],
            )}
          >
            {t(`devices.columns.${column}`)}
          </DropdownMenuCheckboxItem>
        ))}
        <DropdownMenuSeparator />
        <DropdownMenuItem disabled={hiddenColumns.length === 0} onClick={() => onChange([])}>
          {t('devices.columnPicker.reset')}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
