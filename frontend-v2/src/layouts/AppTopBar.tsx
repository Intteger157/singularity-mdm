import { Link } from '@tanstack/react-router'
import { ChevronDown, Globe, LogOut, Menu, PanelLeftClose, PanelLeftOpen, UserRound } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Logo } from '@/components/Logo'
import { ThemeIconToggle } from '@/components/theme-toggle'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuRadioGroup,
  DropdownMenuRadioItem, DropdownMenuSeparator, DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { useSidebar } from '@/components/ui/sidebar'
import { NavigationSearch } from '@/layouts/NavigationSearch'
import type { AppNavigation } from '@/layouts/navigation'
import { cn } from '@/lib/utils'
import { setAppLanguage } from '@/shared/lib/i18n'
import type { User } from '@/shared/api/types/user'

type AppTopBarProps = {
  user: User | null
  onLogout: () => void
  navigation: AppNavigation
}

function LanguageMenu() {
  const { t, i18n } = useTranslation()
  const language = i18n.resolvedLanguage ?? 'en'
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={<Button type="button" variant="ghost" />}
        aria-label={t('nav.language')} title={t('nav.language')}
        className="h-9 gap-1.5 px-2.5 text-muted-foreground hover:text-foreground md:h-8"
      >
        <Globe />
        <span className="hidden text-xs sm:inline">{language.toUpperCase()}</span>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-40" aria-label={t('nav.language')}>
        <DropdownMenuRadioGroup
          value={language}
          onValueChange={(next) => {
            if (next === 'en' || next === 'ru') setAppLanguage(next)
          }}
        >
          <DropdownMenuRadioItem value="en">{t('language.en', { lng: 'en' })}</DropdownMenuRadioItem>
          <DropdownMenuRadioItem value="ru">{t('language.ru', { lng: 'ru' })}</DropdownMenuRadioItem>
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function AccountMenu({ user, onLogout }: Pick<AppTopBarProps, 'user' | 'onLogout'>) {
  const { t } = useTranslation()
  const name = user?.name?.trim() || user?.login || ''
  const initials = name.split(/\s+/).slice(0, 2).map((part) => Array.from(part)[0]).join('').toUpperCase()

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={<Button type="button" variant="ghost" />}
        aria-label={t('nav.account')} title={name || t('nav.account')}
        className="h-9 gap-2 px-1 lg:pr-2"
      >
        <span className="grid size-7 place-items-center rounded-full bg-violet-500/10 text-xs font-semibold text-violet-800 dark:bg-violet-400/15 dark:text-violet-300">
          {initials || <UserRound />}
        </span>
        <span className="hidden max-w-36 truncate lg:block">{name}</span>
        <ChevronDown className="hidden text-muted-foreground sm:block" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-60 max-w-[calc(100vw-2rem)]">
        <div className="space-y-1 px-2.5 py-2 text-sm wrap-anywhere">
          <p className="font-medium">{name || t('nav.account')}</p>
          {user?.login && user.login !== name && <p className="text-xs text-muted-foreground">{user.login}</p>}
          {user?.userRole?.name && <p className="text-xs text-muted-foreground">{user.userRole.name}</p>}
        </div>
        <DropdownMenuSeparator />
        <DropdownMenuItem className="gap-2 px-2.5 py-2" onClick={onLogout}>
          <LogOut />
          {t('nav.logout')}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export function AppTopBar({ user, onLogout, navigation }: AppTopBarProps) {
  const { t } = useTranslation()
  const { isMobile, open, openMobile, toggleSidebar } = useSidebar()
  const expanded = isMobile ? openMobile : open
  const ToggleIcon = isMobile ? Menu : open ? PanelLeftClose : PanelLeftOpen
  const toggleLabel = t(expanded ? 'nav.closeMenu' : 'nav.openMenu')

  return (
    <header className="relative z-20 flex h-14 shrink-0 items-center gap-1 border-b bg-card px-3 md:gap-5 md:pr-5 md:pl-0">
      <div className={cn(
        'flex min-w-0 items-center gap-2 md:flex-row-reverse md:justify-between md:px-3 md:pl-5',
        open && 'md:h-full md:w-(--sidebar-width) md:shrink-0 md:border-r md:bg-sidebar',
      )}>
        <Button
          type="button" variant="ghost" size="icon"
          className="text-muted-foreground hover:text-foreground max-md:size-9"
          onClick={toggleSidebar} aria-label={toggleLabel} aria-expanded={expanded}
          aria-keyshortcuts="Control+b Meta+b" title={toggleLabel}
        >
          <ToggleIcon />
        </Button>
        <Link
          {...navigation.dashboard.destination}
          aria-label={t('app.title')}
          className="flex min-w-0 items-center gap-2.5 rounded-md focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
        >
          <Logo size="sm" className="size-7 shrink-0 md:size-8" />
          <span className="hidden truncate font-semibold tracking-tight min-[420px]:block">{t('app.title')}</span>
        </Link>
      </div>
      <div className="flex min-w-0 flex-1 items-center justify-end md:justify-start">
        <NavigationSearch navigation={navigation} />
      </div>
      <div className="flex shrink-0 items-center gap-1">
        <ThemeIconToggle className="size-9 md:size-8" />
        <LanguageMenu />
        <span className="mx-1 h-5 w-px bg-border sm:mx-2" aria-hidden />
        <AccountMenu user={user} onLogout={onLogout} />
      </div>
    </header>
  )
}
