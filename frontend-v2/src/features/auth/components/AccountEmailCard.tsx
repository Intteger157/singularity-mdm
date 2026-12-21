import type { ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

export function AccountEmailCard({ title, children }: { title: string; children: ReactNode }) {
  const { t } = useTranslation()

  return (
    <div className="login-card-enter w-full max-w-[420px] rounded-2xl border border-white/[0.08] bg-[#101010]/75 p-8 shadow-2xl backdrop-blur-xl sm:p-9">
      <h1 className="mb-5 text-xl font-semibold tracking-tight text-white">{title}</h1>
      {children}
      <Link to="/login" className="mt-6 inline-block text-sm text-slate-400 underline-offset-4 hover:text-white hover:underline">
        {t('accountEmail.backToLogin')}
      </Link>
    </div>
  )
}
