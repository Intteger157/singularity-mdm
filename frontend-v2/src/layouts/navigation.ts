import {
  FolderOpen, LayoutDashboard, MessageSquare, Monitor, MonitorSmartphone, Package,
  Radio, Settings, Shield, SlidersHorizontal, Smartphone, Terminal, Users, UsersRound,
  type LucideIcon,
} from 'lucide-react'
import type { Permissions } from '@/features/auth/hooks/use-permissions'
import type { Platform } from '@/shared/api/types/platform'

const android = [
  { to: '/configurations', label: 'nav.configurations', icon: SlidersHorizontal },
  { to: '/applications', label: 'nav.applications', icon: Package },
  { to: '/files', label: 'nav.files', icon: FolderOpen },
  { to: '/groups', label: 'nav.groups', icon: UsersRound },
] as const

const plugins = [
  { to: '/plugins/remote-control', label: 'nav.remoteControl', icon: Monitor },
  { to: '/plugins/push', label: 'nav.push', icon: Radio },
  { to: '/plugins/messaging', label: 'nav.messaging', icon: MessageSquare },
] as const

const windows = [
  { to: '/windows/configurations', label: 'nav.windowsConfigurations', icon: SlidersHorizontal },
  { to: '/windows/enrollment', label: 'nav.windowsEnrollment', icon: MonitorSmartphone },
  { to: '/windows/scripts', label: 'nav.windowsScripts', icon: Terminal },
  { to: '/windows/applications', label: 'nav.windowsApplications', icon: Package },
  { to: '/windows/files', label: 'nav.windowsFiles', icon: FolderOpen },
  { to: '/windows/groups', label: 'nav.windowsGroups', icon: UsersRound },
] as const

const administration = [
  { to: '/users', label: 'nav.users', icon: Users },
  { to: '/roles', label: 'nav.roles', icon: Shield },
  { to: '/settings', label: 'nav.settings', icon: Settings },
] as const

type ManagementLink = (typeof android | typeof windows | typeof plugins | typeof administration)[number]

export interface NavigationItem {
  label: string
  icon: LucideIcon
  active: boolean
  destination:
    | { to: ManagementLink['to'] }
    | { to: '/devices' | '/dashboard'; search: { platform: Platform } }
}

export interface NavigationGroup {
  id: Platform | 'administration'
  label: string
  items: NavigationItem[]
  plugins?: NavigationItem[]
}

type NavigationPermissions = Pick<Permissions, 'allowsPlatform' | 'lockedPlatform' | 'isAdministrator'>

// Both the sidebar and the section finder consume the same permitted destinations.
export function buildNavigation(
  pathname: string,
  platformParam: unknown,
  { allowsPlatform, lockedPlatform, isAdministrator }: NavigationPermissions,
) {
  const matches = (path: string) => pathname === path || pathname.startsWith(path + '/')
  const sharedRoute = matches('/devices') || matches('/dashboard')
  const windowsRoute = matches('/windows') || (sharedRoute && platformParam === 'windows')
  const platform = lockedPlatform ?? (windowsRoute ? 'windows' : 'android')

  const dashboard: NavigationItem = {
    label: 'nav.dashboard',
    icon: LayoutDashboard,
    active: matches('/dashboard') || pathname === '/',
    destination: { to: '/dashboard', search: { platform } },
  }

  function devices(target: Platform): NavigationItem {
    return {
      icon: target === 'android' ? Smartphone : Monitor,
      label: 'nav.devices',
      active: matches('/devices') && platform === target,
      destination: { to: '/devices', search: { platform: target } },
    }
  }

  function link({ to, label, icon }: ManagementLink): NavigationItem {
    return { label, icon, active: matches(to), destination: { to } }
  }

  const groups: NavigationGroup[] = []
  if (allowsPlatform('android')) {
    groups.push({
      id: 'android', label: 'nav.androidManagement',
      items: [devices('android'), ...android.map(link)],
      plugins: plugins.map(link),
    })
  }
  if (allowsPlatform('windows')) {
    groups.push({
      id: 'windows', label: 'nav.windowsManagement',
      items: [devices('windows'), ...windows.map(link)],
    })
  }
  if (isAdministrator) {
    groups.push({ id: 'administration', label: 'nav.administration', items: administration.map(link) })
  }

  return { dashboard, groups }
}

export type AppNavigation = ReturnType<typeof buildNavigation>

export function filterNavigation(value: string, search: string, keywords: string[] = []) {
  const normalize = (text: string) => text.toLowerCase().replaceAll('ё', 'е')
  const haystack = normalize([value, ...keywords].join(' '))
  return normalize(search).trim().split(/\s+/).every((word) => haystack.includes(word)) ? 1 : 0
}
