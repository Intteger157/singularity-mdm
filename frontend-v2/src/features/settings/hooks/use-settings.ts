import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  fetchSettings,
  updateAndroidEnrollmentDefaults,
  updateConsoleSecurity,
  updateDesignSettings,
} from '@/features/settings/api/settings-api'

const settingsQueryKey = ['settings', 'main'] as const

export function useSettingsQuery() {
  return useQuery({
    queryKey: settingsQueryKey,
    queryFn: fetchSettings,
  })
}

export function useUpdateDesignSettingsMutation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: updateDesignSettings,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: settingsQueryKey }),
  })
}

export function useUpdateAndroidEnrollmentMutation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: updateAndroidEnrollmentDefaults,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: settingsQueryKey }),
  })
}

export function useUpdateConsoleSecurityMutation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: updateConsoleSecurity,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: settingsQueryKey }),
  })
}
