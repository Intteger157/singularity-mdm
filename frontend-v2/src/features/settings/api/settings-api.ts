import { api } from '@/shared/api/client'
import { consoleAdminApi, shouldFallbackFromGo } from '@/features/auth/api/console-admin-api'
import type { ApiResponse } from '@/shared/api/types/api-response'
import { unwrapApiResponse } from '@/shared/api/types/api-response'

export interface LauncherDesignDefaults {
  backgroundColor?: string
  textColor?: string
  backgroundImageUrl?: string
  iconSize?: string
  desktopHeader?: string
  desktopHeaderTemplate?: string
}

export interface AndroidEnrollmentDefaults {
  createNewDevices: boolean
  newDeviceGroupId: number | null
  newDeviceConfigurationId: number | null
  language: '' | 'en_US' | 'ru_RU'
}

export interface Settings extends LauncherDesignDefaults {
  useDefaultLanguage?: boolean
  language?: string | null
  createNewDevices?: boolean
  newDeviceGroupId?: number | null
  newDeviceConfigurationId?: number | null
  passwordReset?: boolean
}

export async function fetchSettings(): Promise<Settings> {
  try {
    const response = await consoleAdminApi.get<Settings>('/console/settings')
    return response.data
  } catch (error) {
    if (!shouldFallbackFromGo(error)) {
      throw error
    }
    const response = await api.get<ApiResponse<Settings>>('/private/settings')
    return unwrapApiResponse(response.data)
  }
}

export async function updateDesignSettings(settings: LauncherDesignDefaults): Promise<void> {
  const response = await api.post<ApiResponse<unknown>>('/private/settings/design', settings)
  unwrapApiResponse(response.data)
}

export async function updateAndroidEnrollmentDefaults(settings: AndroidEnrollmentDefaults): Promise<void> {
  const response = await api.post<ApiResponse<unknown>>('/private/settings/android-enrollment', settings)
  unwrapApiResponse(response.data)
}

export async function updateConsoleSecurity(passwordReset: boolean): Promise<void> {
  const response = await api.post<ApiResponse<unknown>>('/private/settings/security', { passwordReset })
  unwrapApiResponse(response.data)
}
