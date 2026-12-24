import { Link } from '@tanstack/react-router'
import { Box, ChevronDown, Folder, Monitor, Settings2, Users } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { usePermissions } from '@/features/auth/hooks/use-permissions'
import type { Platform } from '@/shared/api/types/platform'

export function DashboardQuickActions({ platform }: { platform: Platform }) {
  const { t } = useTranslation()
  const { canMutate, allowsPlatform } = usePermissions()
  if (!canMutate || !allowsPlatform(platform)) return null

  const windows = platform === 'windows'
  const actions = [
    windows
      ? { to: '/windows/enrollment', icon: Monitor, label: t('dashboard.quickActions.enrollDevice') }
      : { to: '/groups', icon: Users, label: t('groups.title') },
    {
      to: windows ? '/windows/configurations/new' : '/configurations/new',
      icon: Settings2,
      label: t('dashboard.quickActions.createConfiguration'),
    },
    { to: windows ? '/windows/applications' : '/applications', icon: Box, label: t('applications.title') },
    { to: windows ? '/windows/files' : '/files', icon: Folder, label: t('files.title') },
  ] as const

  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button type="button" />}>
        {t('dashboard.quickActions.title')}
        <ChevronDown />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-60 max-w-[calc(100vw-2rem)]">
        {actions.map(({ to, icon: Icon, label }) => (
          <DropdownMenuItem key={to} render={<Link to={to} />}>
            <Icon />
            {label}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
