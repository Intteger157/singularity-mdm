import axios, { type AxiosInstance } from 'axios'
import { endConsoleSession, useAuthStore } from '@/features/auth/store/auth-store'

/** Attach the console JWT and force re-login when the session is rejected. */
export function setupAuthInterceptors(instance: AxiosInstance): void {
  instance.interceptors.request.use((config) => {
    const jwt = useAuthStore.getState().jwt
    if (jwt) {
      config.headers.Authorization = `Bearer ${jwt}`
    }
    return config
  })

  instance.interceptors.response.use(
    (response) => response,
    (error: unknown) => {
      // An old request can finish after the user has signed in again.
      const jwt = useAuthStore.getState().jwt
      if (
        jwt &&
        axios.isAxiosError(error) &&
        error.response?.status === 401 &&
        error.config?.headers.get('Authorization') === `Bearer ${jwt}`
      ) {
        endConsoleSession(jwt)
      }
      return Promise.reject(error)
    },
  )
}
