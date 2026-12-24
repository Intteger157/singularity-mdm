import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { ConfigurationApplication } from '@/features/configurations/types/configuration'
import {
  filterAvailableAppsForAdd,
  filterInstallableConfigApps,
  formatConfigurationAppLabel,
} from '@/features/configurations/utils/configuration-app-utils'
import { Combobox } from '@base-ui/react/combobox'
import { Check, ChevronDown, Search } from 'lucide-react'
import { selectOptionClass, selectPopupClass, selectTriggerClass } from '@/components/ui/flat-select'
import { cn } from '@/lib/utils'

function appKey(app: ConfigurationApplication) {
  return [app.id, app.pkg, app.usedVersionId ?? app.latestVersion, app.version].join('-')
}

interface ConfigurationAppSearchInputProps {
  apps: ConfigurationApplication[]
  selected?: ConfigurationApplication
  onSelect: (app: ConfigurationApplication) => void
  disabled?: boolean
  placeholder?: string
  id?: string
  /** installable = action Install (MDM tab); available = unassigned apps (Add dialog); repository = all app-type entries. */
  mode?: 'installable' | 'available' | 'repository'
  emptyMessageKey?: string
}

export function ConfigurationAppSearchInput({
  apps,
  selected,
  onSelect,
  disabled = false,
  placeholder,
  id,
  mode = 'installable',
  emptyMessageKey,
}: ConfigurationAppSearchInputProps) {
  const { t } = useTranslation()
  const [query, setQuery] = useState('')

  const filteredApps = useMemo(() => {
    if (mode === 'available') {
      return filterAvailableAppsForAdd(apps, query)
    }
    if (mode === 'repository') {
      const lower = query.trim().toLowerCase()
      const repoApps = apps.filter((app) => app.type === 'app')
      if (!lower) {
        return [...repoApps].sort((a, b) => a.name.localeCompare(b.name))
      }
      return repoApps
        .filter(
          (app) =>
            app.name.toLowerCase().includes(lower) ||
            (app.pkg?.toLowerCase().includes(lower) ?? false) ||
            (app.version?.toLowerCase().includes(lower) ?? false)
        )
        .sort((a, b) => a.name.localeCompare(b.name))
    }
    return filterInstallableConfigApps(apps, query)
  }, [apps, mode, query])

  const emptyMessage =
    emptyMessageKey ??
    (mode === 'available'
      ? 'configurations.editor.noAvailableApps'
      : mode === 'repository'
        ? 'configurations.editor.noAvailableApps'
        : 'configurations.editor.noInstallableApps')

  const searchLabel = placeholder ?? t('configurations.editor.searchApplication')
  return (
    <Combobox.Root
      autoHighlight
      items={filteredApps}
      filter={null}
      inputValue={query}
      onInputValueChange={setQuery}
      onOpenChange={(open) => {
        if (!open) setQuery('')
      }}
      value={selected ?? null}
      itemToStringLabel={formatConfigurationAppLabel}
      isItemEqualToValue={(a, b) => appKey(a) === appKey(b)}
      onValueChange={(app) => {
        if (app) onSelect(app)
      }}
      disabled={disabled}
    >
      <Combobox.Trigger id={id} className={selectTriggerClass}>
        <span className={cn('truncate', !selected && 'text-muted-foreground')}>
          {selected ? formatConfigurationAppLabel(selected) : searchLabel}
        </span>
        <ChevronDown className="size-4 shrink-0 text-muted-foreground" />
      </Combobox.Trigger>
      <Combobox.Portal>
        <Combobox.Positioner sideOffset={4} className="z-50">
          <Combobox.Popup className={cn(selectPopupClass, 'flex flex-col overflow-hidden')}>
            <div className="flex shrink-0 items-center gap-2 border-b px-2">
              <Search className="size-4 shrink-0 text-muted-foreground" />
              <Combobox.Input aria-label={searchLabel} placeholder={searchLabel} className="h-9 min-w-0 flex-1 outline-none" />
            </div>
            <Combobox.Empty className="p-3 text-center text-muted-foreground empty:hidden">
              {t(query.trim() ? 'common.list.noMatches' : emptyMessage)}
            </Combobox.Empty>
            <Combobox.List className="min-h-0 overflow-y-auto overscroll-contain">
              {(app: ConfigurationApplication) => (
                <Combobox.Item key={appKey(app)} value={app} className={selectOptionClass}>
                  <span className="min-w-0">
                    <span className="block font-medium">{formatConfigurationAppLabel(app)}</span>
                    {app.pkg && <span className="block font-mono text-xs text-muted-foreground">{app.pkg}</span>}
                  </span>
                  <Combobox.ItemIndicator className="absolute right-2">
                    <Check className="size-4" />
                  </Combobox.ItemIndicator>
                </Combobox.Item>
              )}
            </Combobox.List>
          </Combobox.Popup>
        </Combobox.Positioner>
      </Combobox.Portal>
    </Combobox.Root>
  )
}
