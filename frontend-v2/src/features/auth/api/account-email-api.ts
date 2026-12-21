import { isAxiosError } from 'axios'
import { publicApi } from '@/shared/api/client'
import { isMockApiEnabled } from '@/shared/api/mock-utils'
import { ApiError, unwrapApiResponse, type ApiResponse } from '@/shared/api/types/api-response'
import { hashPassword } from '@/shared/lib/password'

export type AccountEmailPurpose = 'recovery' | 'signup'

interface PasswordResetPolicy {
  passwordLength?: number
  passwordStrength?: number
}

interface SignupDetails {
  name: string
  firstName: string
  lastName: string
  company: string
  description: string
  password: string
}

export async function fetchAccountEmailCapabilities() {
  if (isMockApiEnabled()) {
    return { recovery: false, signup: false }
  }
  const [recovery, signup] = await Promise.allSettled([
    publicApi.get<ApiResponse>('/public/passwordReset/canRecover'),
    publicApi.get<ApiResponse>('/public/signup/canSignup'),
  ])
  return {
    recovery: recovery.status === 'fulfilled' && recovery.value.data?.status === 'OK',
    signup: signup.status === 'fulfilled' && signup.value.data?.status === 'OK',
  }
}

export async function requestPasswordRecovery(identifier: string) {
  const response = await publicApi.get<ApiResponse>(
    '/public/passwordReset/recover/' + encodeURIComponent(identifier),
  )
  unwrapApiResponse(response.data)
}

export async function requestSignupVerification(email: string, language: string) {
  const response = await publicApi.post<ApiResponse>('/public/signup/verifyEmail', { email, language })
  unwrapApiResponse(response.data)
}

export async function verifyAccountEmailLink(purpose: AccountEmailPurpose, token: string, signal: AbortSignal) {
  const path = encodeURIComponent(token)
  if (purpose === 'recovery') {
    const response = await publicApi.get<ApiResponse<PasswordResetPolicy>>(
      '/public/passwordReset/settings/' + path,
      { signal },
    )
    return { kind: 'recovery' as const, policy: unwrapApiResponse(response.data) }
  }
  const response = await publicApi.get<ApiResponse<{ email: string }>>('/public/signup/verifyToken/' + path, { signal })
  return { kind: 'signup' as const, email: unwrapApiResponse(response.data).email }
}

export async function resetAccountPassword(token: string, password: string) {
  const response = await publicApi.post<ApiResponse>('/public/passwordReset/reset', {
    passwordResetToken: token,
    newPassword: hashPassword(password),
  })
  unwrapApiResponse(response.data)
}

export async function completeSignup(token: string, { password, ...details }: SignupDetails) {
  const response = await publicApi.post<ApiResponse>('/public/signup/complete', {
    token,
    ...details,
    passwd: hashPassword(password),
  })
  unwrapApiResponse(response.data)
}

export function accountEmailErrorKey(error: unknown): string {
  if (isAxiosError(error) && error.response?.status === 429) {
    return 'accountEmail.rateLimited'
  }
  if (error instanceof ApiError) {
    switch (error.messageKey) {
      case 'error.user.not.found':
      case 'error.notfound.object':
        return 'accountEmail.invalidLink'
      case 'signup.email.used':
      case 'error.duplicate.email':
        return 'accountEmail.emailUnavailable'
      case 'error.duplicate.customer.name':
        return 'accountEmail.nameUnavailable'
    }
  }
  return 'accountEmail.requestFailed'
}
