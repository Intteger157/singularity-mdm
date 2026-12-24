import axios from 'axios'
import { WINDOWS_API_BASE } from '@/shared/api/config'
import { setupAuthInterceptors } from '@/shared/api/setup-auth-interceptors'
import type {
  UpsertWindowsConfigProfilePayload,
  WindowsConfigProfile,
  WindowsConfigProfileListResponse,
  WindowsConfigProfileAssignments,
  WindowsConfigurationPolicy,
  WindowsConfigurationPolicyListResponse,
  WindowsDeviceGroup,
  WindowsDeviceGroupListResponse,
  WindowsEffectiveConfig,
  WindowsDeviceOption,
} from '@/features/windows/configurations/types/config-profile'

const windowsApi = axios.create({
  baseURL: WINDOWS_API_BASE,
  headers: {
    'Content-Type': 'application/json',
  },
})

setupAuthInterceptors(windowsApi)

export async function fetchWindowsConfigProfiles(): Promise<WindowsConfigProfileListResponse> {
  const response = await windowsApi.get<WindowsConfigProfileListResponse>('/configurations')
  return response.data
}

export async function fetchWindowsConfigProfileById(id: number): Promise<WindowsConfigProfile> {
  const response = await windowsApi.get<WindowsConfigProfile>(`/configurations/${id}`)
  return response.data
}

export async function createWindowsConfigProfile(
  payload: UpsertWindowsConfigProfilePayload,
): Promise<WindowsConfigProfile> {
  const response = await windowsApi.post<WindowsConfigProfile>('/configurations', payload)
  return response.data
}

export async function updateWindowsConfigProfile(
  id: number,
  payload: UpsertWindowsConfigProfilePayload,
): Promise<WindowsConfigProfile> {
  const response = await windowsApi.put<WindowsConfigProfile>(`/configurations/${id}`, payload)
  return response.data
}

export async function deleteWindowsConfigProfile(id: number): Promise<void> {
  await windowsApi.delete(`/configurations/${id}`)
}

export async function fetchWindowsConfigProfileAssignments(
  profileId: number,
): Promise<WindowsConfigProfileAssignments> {
  const response = await windowsApi.get<WindowsConfigProfileAssignments>(
    `/configurations/${profileId}/assignments`,
  )
  return response.data
}

export async function assignWindowsConfigProfile(
  profileId: number,
  assignments: WindowsConfigProfileAssignments,
): Promise<WindowsConfigProfileAssignments> {
  const response = await windowsApi.post<WindowsConfigProfileAssignments>(
    `/configurations/${profileId}/assign`,
    assignments,
  )
  return response.data
}

export async function fetchWindowsDeviceGroups(): Promise<WindowsDeviceGroupListResponse> {
  const response = await windowsApi.get<WindowsDeviceGroupListResponse>('/groups')
  return response.data
}

export async function createWindowsDeviceGroup(name: string): Promise<WindowsDeviceGroup> {
  const response = await windowsApi.post<WindowsDeviceGroup>('/groups', { name })
  return response.data
}

export async function fetchWindowsDeviceOptions(): Promise<WindowsDeviceOption[]> {
  // The editor submits a complete selection, including devices beyond the first page.
  const options: WindowsDeviceOption[] = []
  for (let pageNum = 1; ; pageNum++) {
    const { data } = await windowsApi.get<{
      items: Array<{ id: number; hardwareId: string; hostname: string }>
      totalItemsCount: number
    }>('/devices', { params: { pageNum, pageSize: 200 } })
    for (const device of data.items) {
      options.push({
        id: device.id,
        hardwareId: device.hardwareId,
        label: device.hostname?.trim() ? `${device.hostname} (${device.hardwareId})` : device.hardwareId,
      })
    }
    if (!data.items.length || options.length >= data.totalItemsCount) return options
  }
}

export async function fetchWindowsDeviceEffectiveConfig(
  hardwareId: string,
): Promise<WindowsEffectiveConfig> {
  const encoded = encodeURIComponent(hardwareId)
  const response = await windowsApi.get<WindowsEffectiveConfig>(`/devices/${encoded}/effective-config`)
  return response.data
}

export async function fetchWindowsConfigProfilePolicies(
  profileId: number,
): Promise<WindowsConfigurationPolicyListResponse> {
  const response = await windowsApi.get<WindowsConfigurationPolicyListResponse>(
    `/configurations/${profileId}/policies`,
  )
  return response.data
}

export async function replaceWindowsConfigProfilePolicies(
  profileId: number,
  items: WindowsConfigurationPolicy[],
): Promise<WindowsConfigurationPolicyListResponse> {
  const response = await windowsApi.put<WindowsConfigurationPolicyListResponse>(
    `/configurations/${profileId}/policies`,
    { items },
  )
  return response.data
}
