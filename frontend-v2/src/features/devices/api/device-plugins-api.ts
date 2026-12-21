import { api } from '@/shared/api/client'
import type { ApplicationSetting } from '@/features/configurations/types/configuration'
import type { ApiResponse } from '@/shared/api/types/api-response'
import { unwrapApiResponse } from '@/shared/api/types/api-response'
import type { PaginatedData } from '@/shared/api/types/device'

export interface DeviceLogRecord {
  id: number
  deviceId: number
  deviceNumber?: string
  createTime?: number
  applicationPkg?: string
  severity?: string
  message?: string
}

export interface DeviceInfoDetails {
  [key: string]: unknown
}

export interface InstalledAppEntry {
  pkg?: string
  name?: string
  version?: string
  system?: boolean
}

export interface DeviceInventoryView {
  deviceNumber?: string
  lastUpdate?: number
  applications?: InstalledAppEntry[]
}

export interface LocationPoint {
  lat?: number
  lon?: number
  ts?: number
  source?: string
}

export interface DeviceLocationView {
  deviceNumber?: string
  lat?: number
  lon?: number
  ts?: number
  source?: string
  history?: LocationPoint[]
}

export interface DeviceResetStatus {
  lock?: boolean
  lockMessage?: string
  factoryReset?: boolean
  reboot?: boolean
  passwordReset?: string
}

export async function fetchDeviceApplicationSettings(deviceId: number): Promise<ApplicationSetting[]> {
  const response = await api.get<ApiResponse<ApplicationSetting[]>>(
    `/private/devices/${deviceId}/applicationSettings`,
  )
  return unwrapApiResponse(response.data) ?? []
}

export async function saveDeviceApplicationSettings(
  deviceId: number,
  settings: ApplicationSetting[],
): Promise<void> {
  const response = await api.post<ApiResponse<unknown>>(
    `/private/devices/${deviceId}/applicationSettings`,
    settings,
  )
  unwrapApiResponse(response.data)
}

export async function notifyDeviceApplicationSettings(deviceId: number): Promise<void> {
  const response = await api.post<ApiResponse<unknown>>(
    `/private/devices/${deviceId}/applicationSettings/notify`,
    {},
  )
  unwrapApiResponse(response.data)
}

export interface LauncherLogCollection {
  enabled: boolean
  collecting: boolean
  available: boolean
}

export async function fetchLauncherLogCollection(deviceId: number): Promise<LauncherLogCollection> {
  const response = await api.get<ApiResponse<LauncherLogCollection>>(
    `/plugins/devicelog/log/private/devices/${deviceId}/collection`,
  )
  return unwrapApiResponse(response.data)
}

export async function setLauncherLogCollection(deviceId: number, enabled: boolean): Promise<void> {
  const response = await api.put<ApiResponse<unknown>>(
    `/plugins/devicelog/log/private/devices/${deviceId}/collection`,
    { enabled },
  )
  unwrapApiResponse(response.data)
}

export async function searchDeviceLogs(
  deviceId: number,
  deviceNumber: string,
  pageNum = 1,
  pageSize = 50,
): Promise<PaginatedData<DeviceLogRecord>> {
  const response = await api.post<ApiResponse<PaginatedData<DeviceLogRecord>>>(
    '/plugins/devicelog/log/private/search',
    {
      deviceId,
      deviceFilter: deviceNumber,
      pageNum,
      pageSize,
    },
  )
  const page = unwrapApiResponse(response.data)
  return {
    items: (page?.items ?? []).filter((log) => log.deviceId === deviceId),
    totalItemsCount: page?.totalItemsCount ?? 0,
  }
}

export async function fetchDeviceDetailedInfo(deviceNumber: string): Promise<DeviceInfoDetails> {
  const response = await api.get<ApiResponse<DeviceInfoDetails>>(
    `/plugins/deviceinfo/deviceinfo/private/${encodeURIComponent(deviceNumber)}`,
  )
  return unwrapApiResponse(response.data) ?? {}
}

export async function fetchDeviceInventory(deviceNumber: string): Promise<DeviceInventoryView> {
  const response = await api.get<ApiResponse<DeviceInventoryView>>(
    `/plugins/deviceinventory/private/${encodeURIComponent(deviceNumber)}`,
  )
  const data = unwrapApiResponse(response.data)
  return normalizeDeviceInventoryView(data)
}

function normalizeDeviceInventoryView(raw: DeviceInventoryView | null | undefined): DeviceInventoryView {
  const applications = Array.isArray(raw?.applications) ? raw.applications : []

  return {
    deviceNumber: raw?.deviceNumber,
    lastUpdate: raw?.lastUpdate,
    applications: applications.filter((app) => Boolean(app?.pkg?.trim())),
  }
}

export async function requestDeviceInventoryScan(deviceNumber: string): Promise<void> {
  const response = await api.get<ApiResponse<unknown>>(
    `/plugins/deviceinventory/private/scan/${encodeURIComponent(deviceNumber)}`,
  )
  unwrapApiResponse(response.data)
}

export async function fetchDeviceLocation(deviceNumber: string): Promise<DeviceLocationView> {
  const response = await api.get<ApiResponse<DeviceLocationView>>(
    `/plugins/devicelocation/private/${encodeURIComponent(deviceNumber)}`,
  )
  return unwrapApiResponse(response.data) ?? {}
}

export async function fetchDeviceResetStatus(deviceId: number): Promise<DeviceResetStatus> {
  const response = await api.get<ApiResponse<DeviceResetStatus>>(
    `/plugins/devicereset/private/status/${deviceId}`,
  )
  return unwrapApiResponse(response.data) ?? {}
}

export async function requestDeviceLock(deviceId: number, lockMessage?: string): Promise<void> {
  const response = await api.put<ApiResponse<unknown>>('/plugins/devicereset/private/lock', {
    deviceId,
    lockMessage,
  })
  unwrapApiResponse(response.data)
}

export async function requestDeviceUnlock(deviceId: number): Promise<void> {
  const response = await api.put<ApiResponse<unknown>>('/plugins/devicereset/private/unlock', {
    deviceId,
  })
  unwrapApiResponse(response.data)
}

export async function requestDevicePasswordReset(
  deviceId: number,
  password: string,
): Promise<void> {
  const response = await api.put<ApiResponse<unknown>>('/plugins/devicereset/private/password', {
    deviceId,
    password,
  })
  unwrapApiResponse(response.data)
}
