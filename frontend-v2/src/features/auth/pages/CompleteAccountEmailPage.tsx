import { useState, type FormEvent } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useNavigate, useRouterState } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  accountEmailErrorKey,
  completeSignup,
  resetAccountPassword,
  verifyAccountEmailLink,
  type AccountEmailPurpose,
} from '@/features/auth/api/account-email-api'
import { AccountEmailCard } from '@/features/auth/components/AccountEmailCard'
import { readAccountEmailToken } from '@/features/auth/lib/account-email-link'

export function PasswordResetPage() {
  return <CompleteAccountEmailPage purpose="recovery" />
}

export function SignupCompletionPage() {
  return <CompleteAccountEmailPage purpose="signup" />
}

function CompleteAccountEmailPage({ purpose }: { purpose: AccountEmailPurpose }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const hash = useRouterState({ select: (state) => state.location.hash })
  const token = readAccountEmailToken(hash)
  const recovery = purpose === 'recovery'
  const title = t(recovery ? 'accountEmail.resetTitle' : 'accountEmail.completeSignupTitle')
  const [pending, setPending] = useState(false)
  const [finished, setFinished] = useState(false)
  const [error, setError] = useState('')
  const verification = useQuery({
    queryKey: ['account-email-verification', purpose, token],
    queryFn: ({ signal }) => verifyAccountEmailLink(purpose, token, signal),
    enabled: !!token && !finished,
    retry: false,
    gcTime: 0,
  })

  const account = verification.data
  const policy = account?.kind === 'recovery' ? account.policy : undefined
  const minimumLength = Math.max(1, policy?.passwordLength ?? 0)
  const strength = policy?.passwordStrength ?? 0

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!account || !token) return

    const form = event.currentTarget
    const fields = new FormData(form)
    const field = (name: string) => String(fields.get(name) ?? '').trim()
    const password = String(fields.get('password') ?? '')
    if (password.length < minimumLength) {
      setError('accountEmail.passwordLength')
      return
    }
    const lettersAndDigits = /[a-z]/.test(password) && /[A-Z]/.test(password) && /\d/.test(password)
    if (strength > 0 && (!lettersAndDigits || (strength === 2 && !/[^a-zA-Z0-9]/.test(password)))) {
      setError(strength === 2 ? 'accountEmail.passwordSymbols' : 'accountEmail.passwordLetters')
      return
    }
    if (password !== fields.get('confirmPassword')) {
      setError('accountEmail.passwordMismatch')
      return
    }
    const name = field('organization')
    const firstName = field('firstName')
    const lastName = field('lastName')
    if (account.kind === 'signup') {
      if (!name || !firstName || !lastName) {
        setError('accountEmail.signupFieldsRequired')
        return
      }
      if (new TextEncoder().encode(name).length > 50 || Array.from(firstName + ' ' + lastName).length > 50) {
        setError('accountEmail.signupNameTooLong')
        return
      }
    }

    setError('')
    setPending(true)
    try {
      if (account.kind === 'recovery') {
        await resetAccountPassword(token, password)
      } else {
        await completeSignup(token, {
          name, firstName, lastName, password,
          company: field('company'),
          description: field('description'),
        })
      }
      form.reset()
      setFinished(true)
      void navigate({ to: recovery ? '/password-reset' : '/signup/complete', hash: '', replace: true })
    } catch (failure) {
      setError(accountEmailErrorKey(failure))
    } finally {
      setPending(false)
    }
  }

  if (finished) {
    return (
      <AccountEmailCard title={title}>
        <p role="status" className="text-sm text-slate-300">
          {t(recovery ? 'accountEmail.resetComplete' : 'accountEmail.signupComplete')}
        </p>
      </AccountEmailCard>
    )
  }

  if (!token || verification.isError) {
    const key = token ? accountEmailErrorKey(verification.error) : 'accountEmail.invalidLink'
    return (
      <AccountEmailCard title={title}>
        <p role="alert" className="text-sm text-red-300">{t(key)}</p>
        {key !== 'accountEmail.invalidLink' && (
          <Button type="button" className="mt-4" onClick={() => void verification.refetch()}>
            {t('common.retry')}
          </Button>
        )}
      </AccountEmailCard>
    )
  }

  if (!account) {
    return <AccountEmailCard title={title}><p role="status">{t('common.loading')}</p></AccountEmailCard>
  }

  return (
    <AccountEmailCard title={title}>
      {account.kind === 'signup' && (
        <p className="mb-4 break-words text-sm text-slate-300">
          {t('accountEmail.verifiedEmail', { email: account.email })}
        </p>
      )}
      <form onSubmit={submit}>
        <fieldset disabled={pending} className="space-y-4">
          {account.kind === 'signup' && <SignupFields />}
          <div className="space-y-2">
            <Label htmlFor="account-new-password">{t('accountEmail.newPassword')}</Label>
            <Input id="account-new-password" name="password" type="password" autoComplete="new-password" required />
            {minimumLength > 1 && <p className="text-xs text-slate-400">{t('accountEmail.passwordLength', { count: minimumLength })}</p>}
            {strength > 0 && (
              <p className="text-xs text-slate-400">
                {t(strength === 2 ? 'accountEmail.passwordSymbols' : 'accountEmail.passwordLetters')}
              </p>
            )}
          </div>
          <div className="space-y-2">
            <Label htmlFor="account-confirm-password">{t('accountEmail.confirmPassword')}</Label>
            <Input id="account-confirm-password" name="confirmPassword" type="password" autoComplete="new-password" required />
          </div>
          {error && <p role="alert" className="text-sm text-red-300">{t(error, { count: minimumLength })}</p>}
          <Button type="submit" className="w-full">
            {t(pending ? 'common.loading' : recovery ? 'accountEmail.savePassword' : 'accountEmail.createAccount')}
          </Button>
        </fieldset>
      </form>
    </AccountEmailCard>
  )
}

function SignupFields() {
  const { t } = useTranslation()
  return (
    <>
      <div className="space-y-2">
        <Label htmlFor="signup-organization">{t('accountEmail.organization')}</Label>
        <Input id="signup-organization" name="organization" autoComplete="username" maxLength={30} required />
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <div className="space-y-2">
          <Label htmlFor="signup-first-name">{t('accountEmail.firstName')}</Label>
          <Input id="signup-first-name" name="firstName" autoComplete="given-name" maxLength={49} required />
        </div>
        <div className="space-y-2">
          <Label htmlFor="signup-last-name">{t('accountEmail.lastName')}</Label>
          <Input id="signup-last-name" name="lastName" autoComplete="family-name" maxLength={49} required />
        </div>
      </div>
      <div className="space-y-2">
        <Label htmlFor="signup-company">{t('accountEmail.company')}</Label>
        <Input id="signup-company" name="company" autoComplete="organization" />
      </div>
      <div className="space-y-2">
        <Label htmlFor="signup-description">{t('accountEmail.description')}</Label>
        <Input id="signup-description" name="description" />
      </div>
    </>
  )
}
