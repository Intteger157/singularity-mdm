import { ManagementSearch } from '@/shared/components/ManagementSearch'

interface DeviceSearchInputProps {
  value: string
  onChange: (value: string) => void
  placeholder: string
  isSearching?: boolean
}

export function DeviceSearchInput({ isSearching, ...props }: DeviceSearchInputProps) {
  return <ManagementSearch className="@2xl:max-w-sm @2xl:flex-1" busy={isSearching} {...props} />
}
