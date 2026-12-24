import { useQuery } from '@tanstack/react-query'
import { searchDevices } from '@/features/devices/api/devices-api'
import { searchWindowsDevices } from '@/features/windows/api/windows-api'
import type { DeviceSearchParams } from '@/shared/api/types/device'

export const deviceQueryKeys = {
  all: ['devices'] as const,
  list: (params: DeviceSearchParams) => [...deviceQueryKeys.all, 'list', params] as const,
}

const DEVICES_POLL_INTERVAL_MS = 60_000

export function useDevicesQuery(params: DeviceSearchParams) {
  const queryFn =
    params.platform === 'windows'
      ? () => searchWindowsDevices(params)
      : () => searchDevices(params)

  return useQuery({
    queryKey: deviceQueryKeys.list(params),
    queryFn,
    placeholderData: (previous, previousQuery) => {
      const last = previousQuery?.queryKey[2] as DeviceSearchParams | undefined
      return last?.platform === params.platform ? previous : undefined
    },
    refetchInterval: DEVICES_POLL_INTERVAL_MS,
  })
}
