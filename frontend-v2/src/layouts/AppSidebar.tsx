import { useEffect, useRef, useState } from 'react'
import { Link } from '@tanstack/react-router'
import { ChevronRight, Puzzle, ShieldCheck, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { AndroidIcon, WindowsIcon } from '@/components/icons/platform-icons'
import { Logo } from '@/components/Logo'
import { Button } from '@/components/ui/button'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import {
  SidebarContent, SidebarMenu, SidebarMenuButton, SidebarMenuItem, useSidebar,
} from '@/components/ui/sidebar'
import type { AppNavigation, NavigationGroup, NavigationItem } from '@/layouts/navigation'
import { cn } from '@/lib/utils'

const itemClass =
  'h-10 gap-2.5 rounded-lg px-3 text-sidebar-foreground/85 md:h-8 hover:bg-sidebar-accent data-active:bg-violet-500/10 data-active:text-violet-800 dark:data-active:bg-violet-400/10 dark:data-active:text-violet-300'
const chevronClass = 'ml-auto size-3.5 text-muted-foreground motion-safe:transition-transform group-aria-expanded/disclosure:rotate-90'

function MenuLink({ item }: { item: NavigationItem }) {
  const { t } = useTranslation()
  const { isMobile, setOpenMobile } = useSidebar()
  const { icon: Icon, active, destination } = item

  return (
    <SidebarMenuItem>
      <SidebarMenuButton
        className={itemClass}
        isActive={active}
        render={
          <Link
            {...destination}
            aria-current={active ? 'page' : undefined}
            onClick={() => { if (isMobile) setOpenMobile(false) }}
          />
        }
      >
        <Icon aria-hidden className={cn(!active && 'text-muted-foreground')} />
        <span>{t(item.label)}</span>
      </SidebarMenuButton>
    </SidebarMenuItem>
  )
}

function PluginMenu({ items }: { items: NavigationItem[] }) {
  const { t } = useTranslation()
  const active = items.find((item) => item.active)

  return (
    <SidebarMenuItem>
      <Collapsible key={active?.label} defaultOpen={Boolean(active)}>
        <CollapsibleTrigger
          render={<SidebarMenuButton className={cn(itemClass, 'group/disclosure')} />}
        >
          <Puzzle className="text-muted-foreground" />
          <span>{t('nav.plugins')}</span>
          <ChevronRight className={chevronClass} />
        </CollapsibleTrigger>
        <CollapsibleContent className="ml-5 border-l border-sidebar-border pl-1">
          <SidebarMenu>
            {items.map((item) => <MenuLink key={item.label} item={item} />)}
          </SidebarMenu>
        </CollapsibleContent>
      </Collapsible>
    </SidebarMenuItem>
  )
}

function MenuSection({ group }: { group: NavigationGroup }) {
  const { t } = useTranslation()
  const label = t(group.label)
  const active = group.items.find((item) => item.active) ?? group.plugins?.find((item) => item.active)
  const [expanded, setExpanded] = useState(true)

  useEffect(() => {
    if (active) setExpanded(true)
  }, [active])

  return (
    <section aria-label={label} className="border-t border-sidebar-border py-2">
      <Collapsible open={expanded} onOpenChange={setExpanded}>
        <CollapsibleTrigger
          className="group/disclosure flex h-10 w-full items-center gap-2.5 rounded-lg px-3 text-[0.8125rem] font-semibold hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none md:h-8"
        >
          {group.id === 'android' && <AndroidIcon className="text-emerald-700 dark:text-emerald-400" />}
          {group.id === 'windows' && <WindowsIcon className="text-sky-700 dark:text-sky-400" />}
          {group.id === 'administration' && <ShieldCheck className="size-4 text-muted-foreground" />}
          {label}
          <ChevronRight className={chevronClass} />
        </CollapsibleTrigger>
        <CollapsibleContent>
          <SidebarMenu>
            {group.items.map((item) => <MenuLink key={item.label} item={item} />)}
            {group.plugins && <PluginMenu items={group.plugins} />}
          </SidebarMenu>
        </CollapsibleContent>
      </Collapsible>
    </section>
  )
}

export function AppSidebar({ navigation }: { navigation: AppNavigation }) {
  const { t } = useTranslation()
  const { isMobile, openMobile, setOpenMobile, open } = useSidebar()
  const nav = useRef<HTMLElement>(null)

  useEffect(() => {
    const frame = requestAnimationFrame(() => {
      nav.current?.querySelector('[aria-current="page"]')?.scrollIntoView({ block: 'nearest' })
    })
    return () => cancelAnimationFrame(frame)
  }, [navigation, openMobile, open])

  return (
    <>
      {isMobile && (
        <div className="flex h-14 shrink-0 items-center gap-2 border-b px-4 font-semibold">
          <Logo size="sm" className="size-7" />
          {t('app.title')}
          <Button
            type="button" size="icon" variant="ghost" className="ml-auto"
            aria-label={t('nav.closeMenu')} onClick={() => setOpenMobile(false)}
          >
            <X />
          </Button>
        </div>
      )}
      <SidebarContent className="overscroll-contain px-2">
        <nav ref={nav} aria-label={t('nav.navigation')}>
          <SidebarMenu className="py-2">
            <MenuLink item={navigation.dashboard} />
          </SidebarMenu>
          {navigation.groups.map((group) => <MenuSection key={group.id} group={group} />)}
        </nav>
      </SidebarContent>
    </>
  )
}
