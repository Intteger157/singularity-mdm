import { useEffect, useRef, useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { Search, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import {
  Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList,
} from '@/components/ui/command'
import { Button } from '@/components/ui/button'
import { Dialog, DialogClose, DialogContent, DialogTitle, DialogTrigger } from '@/components/ui/dialog'
import { filterNavigation, type AppNavigation, type NavigationItem } from '@/layouts/navigation'

export function NavigationSearch({ navigation }: { navigation: AppNavigation }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const title = t('nav.search')

  useEffect(() => {
    function handleShortcut(event: KeyboardEvent) {
      if (!(event.metaKey || event.ctrlKey) || event.altKey || event.shiftKey || event.defaultPrevented) return
      if (event.code !== 'KeyK' && event.key.toLowerCase() !== 'k') return
      if (event.repeat || document.querySelector('[role="dialog"], [role="alertdialog"], [role="menu"]')) return
      event.preventDefault()
      setOpen(true)
    }
    window.addEventListener('keydown', handleShortcut)
    return () => window.removeEventListener('keydown', handleShortcut)
  }, [])

  function result(item: NavigationItem, group: string, plugin = false) {
    const Icon = item.icon
    const label = t(item.label)
    const labels = [group, ...(plugin ? ['nav.plugins'] : []), item.label]
    const value = labels.map((key) => t(key)).join(' ')
    return (
      <CommandItem
        key={value} value={value}
        keywords={labels.flatMap((key) => [t(key, { lng: 'en' }), t(key, { lng: 'ru' })])}
        className="cursor-pointer gap-3 px-3 py-2 data-[selected=true]:bg-accent"
        onSelect={() => {
          setOpen(false)
          void navigate(item.destination)
        }}
      >
        <Icon className="text-muted-foreground" />
        {label}
      </CommandItem>
    )
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        aria-label={title} aria-keyshortcuts="Control+k Meta+k" title={title}
        className="flex h-9 w-9 shrink-0 items-center justify-center gap-2 rounded-lg text-sm text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none md:h-8 md:w-full md:max-w-sm md:shrink md:justify-start md:border md:border-input md:bg-muted/40 md:px-2.5"
      >
        <Search className="size-4 shrink-0" />
        <span className="hidden truncate md:block">{title}</span>
        <kbd className="ml-auto hidden shrink-0 rounded border bg-card px-1.5 py-0.5 font-sans text-[11px] leading-4 lg:block">
          Ctrl K
        </kbd>
      </DialogTrigger>
      <DialogContent
        initialFocus={input} showCloseButton={false}
        className="top-[12dvh] max-h-[76dvh] translate-y-0 gap-0 overflow-hidden p-0 sm:max-w-lg"
      >
        <DialogTitle className="sr-only">{title}</DialogTitle>
        <Command label={title} loop filter={filterNavigation}>
          <div className="grid grid-cols-[minmax(0,1fr)_auto] items-end gap-1 pr-1">
            <CommandInput ref={input} placeholder={title} />
            <DialogClose aria-label={t('common.close')} render={<Button type="button" size="icon" variant="ghost" />}>
              <X />
            </DialogClose>
          </div>
          <CommandList className="max-h-[min(55dvh,26rem)] overscroll-contain">
            <CommandEmpty>{t('common.list.noMatches')}</CommandEmpty>
            <CommandGroup heading={t('nav.general')}>
              {result(navigation.dashboard, 'nav.general')}
            </CommandGroup>
            {navigation.groups.map((group) => (
              <CommandGroup key={group.id} heading={t(group.label)}>
                {group.items.map((item) => result(item, group.label))}
                {group.plugins?.map((item) => result(item, group.label, true))}
              </CommandGroup>
            ))}
          </CommandList>
        </Command>
      </DialogContent>
    </Dialog>
  )
}
