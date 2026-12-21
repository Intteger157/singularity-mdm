import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  accountEmailErrorKey,
  requestPasswordRecovery,
  requestSignupVerification,
  type AccountEmailPurpose,
} from '@/features/auth/api/account-email-api'
import { AccountEmailCard } from '@/features/auth/components/AccountEmailCard'

export function ForgotPasswordPage() {
  return <RequestAccountEmailPage purpose="recovery" />
}

export function SignupPage() {
  return <RequestAccountEmailPage purpose="signup" />
}

function RequestAccountEmailPage({ purpose }: { purpose: AccountEmailPurpose }) {
  const { t, i18n } = useTranslation()
  const recovery = purpose === 'recovery'
  const [pending, setPending] = useState(false)
  const [submitted, setSubmitted] = useState(false)
  const [error, setError] = useState('')

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const identifier = String(new FormData(event.currentTarget).get('identifier') ?? '').trim()
    if (!identifier) {
      setError(recovery ? 'accountEmail.identifierRequired' : 'accountEmail.emailRequired')
      return
    }
    setError('')
    setPending(true)
    try {
      if (recovery) {
        await requestPasswordRecovery(identifier)
      } else {
        await requestSignupVerification(identifier, i18n.resolvedLanguage?.startsWith('ru') ? 'ru' : 'en')
      }
      setSubmitted(true)
    } catch (failure) {
      setError(accountEmailErrorKey(failure))
    } finally {
      setPending(false)
    }
  }

  return (
    <AccountEmailCard title={t(recovery ? 'accountEmail.recoverTitle' : 'accountEmail.signupTitle')}>
      {submitted ? (
        <p role="status" className="text-sm leading-relaxed text-slate-300">
          {t(recovery ? 'accountEmail.recoveryRequested' : 'accountEmail.signupRequested')}
        </p>
      ) : (
        <form onSubmit={submit}>
          <fieldset disabled={pending} className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="account-email-identifier">{t(recovery ? 'accountEmail.identifier' : 'accountEmail.email')}</Label>
              <Input
                id="account-email-identifier"
                name="identifier"
                type={recovery ? 'text' : 'email'}
                autoComplete={recovery ? 'username' : 'email'}
                maxLength={recovery ? 100 : 50}
                required
              />
            </div>
            {error && <p role="alert" className="text-sm text-red-300">{t(error)}</p>}
            <Button type="submit" className="w-full">{t(pending ? 'common.loading' : 'accountEmail.sendLink')}</Button>
          </fieldset>
        </form>
      )}
    </AccountEmailCard>
  )
}
