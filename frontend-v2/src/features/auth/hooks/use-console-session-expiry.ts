import { useEffect } from 'react'
import { endConsoleSession, useAuthStore } from '@/features/auth/store/auth-store'
import { getConsoleJwtExpiresAt } from '@/shared/lib/jwt-utils'

const MAX_TIMEOUT_MS = 2_147_483_647

export function useConsoleSessionExpiry(): void {
  const jwt = useAuthStore((state) => state.jwt)

  useEffect(() => {
    const expiresAt = jwt ? getConsoleJwtExpiresAt(jwt) : null
    if (!jwt || expiresAt === null) {
      return
    }

    let timer: number
    const checkExpiry = () => {
      window.clearTimeout(timer)
      const remaining = expiresAt - Date.now()
      if (remaining <= 0) {
        endConsoleSession(jwt)
        return
      }
      timer = window.setTimeout(checkExpiry, Math.min(remaining, MAX_TIMEOUT_MS))
    }

    checkExpiry()
    window.addEventListener('focus', checkExpiry)
    window.addEventListener('pageshow', checkExpiry)
    document.addEventListener('visibilitychange', checkExpiry)

    return () => {
      window.clearTimeout(timer)
      window.removeEventListener('focus', checkExpiry)
      window.removeEventListener('pageshow', checkExpiry)
      document.removeEventListener('visibilitychange', checkExpiry)
    }
  }, [jwt])
}
