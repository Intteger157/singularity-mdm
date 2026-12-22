import { Languages, LogOut, Menu } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Logo } from '@/components/Logo'
import { ThemeIconToggle } from '@/components/theme-toggle'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { setAppLanguage } from '@/shared/lib/i18n'
import { useSidebar } from '@/components/ui/sidebar'

type AppTopBarProps = {
  userLabel?: string
  onLogout: () => void
}

export function AppTopBar({ userLabel, onLogout }: AppTopBarProps) {
  const { t, i18n } = useTranslation()
  const { toggleSidebar } = useSidebar()

  return (
    <header className="relative z-20 flex h-16 shrink-0 items-center justify-between gap-3 border-b border-border bg-card px-4 sm:px-6">
      <div className="flex shrink-0 items-center gap-3">
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          className="shrink-0 md:hidden"
          onClick={toggleSidebar}
          aria-label={t('nav.openMenu')}
        >
          <Menu className="size-5" />
        </Button>
        <div className="flex shrink-0 items-center gap-3">
          <Logo size="sm" alt="" />
          <p className="hidden text-lg font-semibold leading-tight text-foreground min-[480px]:block">{t('app.title')}</p>
        </div>
      </div>

      <div className="flex min-w-0 items-center gap-3 sm:gap-4">
        <ThemeIconToggle />
        <DropdownMenu>
          <DropdownMenuTrigger
            render={<Button type="button" variant="ghost" size="icon-sm" />}
            aria-label={t('settings.profile.language')}
            title={t('settings.profile.language')}
            className="text-muted-foreground hover:text-foreground"
          >
            <Languages className="size-4" />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" aria-label={t('settings.profile.language')}>
            <DropdownMenuRadioGroup
              value={i18n.resolvedLanguage}
              onValueChange={(language) => {
                if (language === 'en' || language === 'ru') setAppLanguage(language)
              }}
            >
              <DropdownMenuRadioItem value="en">{t('language.en')}</DropdownMenuRadioItem>
              <DropdownMenuRadioItem value="ru">{t('language.ru', { lng: 'ru' })}</DropdownMenuRadioItem>
            </DropdownMenuRadioGroup>
          </DropdownMenuContent>
        </DropdownMenu>
        {userLabel && (
          <span className="hidden max-w-52 truncate text-sm text-muted-foreground sm:block" title={userLabel}>
            {userLabel}
          </span>
        )}
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="gap-2 text-muted-foreground hover:text-foreground"
          onClick={onLogout}
        >
          <LogOut />
          {t('nav.logout')}
        </Button>
      </div>
    </header>
  )
}
