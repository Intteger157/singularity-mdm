import type { LucideIcon } from 'lucide-react'
import { TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'

interface ManagementTabsProps {
  label: string
  tabs: readonly {
    value: string
    label: string
    icon: LucideIcon
    count?: number
  }[]
}

export function ManagementTabs({ label, tabs }: ManagementTabsProps) {
  return (
    <div className="@container shrink-0">
      <TabsList
        aria-label={label}
        className={cn(
          'grid w-full gap-1 p-1 group-data-horizontal/tabs:h-auto',
          tabs.length === 7
            ? 'grid-cols-2 @sm:grid-cols-4 @4xl:grid-cols-7'
            : tabs.length === 6
              ? 'grid-cols-2 @sm:grid-cols-3 @4xl:grid-cols-6'
              : 'grid-flow-col auto-cols-fr',
        )}
      >
        {tabs.map(({ value, label, icon: Icon, count }) => (
          <TabsTrigger
            key={value}
            value={value}
            className={cn(
              'group/section min-h-9 min-w-0 px-1 py-1 text-xs leading-tight whitespace-normal @xl:text-sm dark:data-active:bg-card',
              tabs.length === 7 && 'last:col-span-2 @sm:last:col-span-1',
            )}
          >
            <Icon className="hidden text-muted-foreground group-data-active/section:text-violet-700 @xl:block dark:group-data-active/section:text-violet-400" />
            <span className="min-w-0 wrap-anywhere">{label}</span>
            {count != null && count > 0 && (
              <span className="rounded-full bg-foreground/10 px-1.5 py-0.5 text-xs tabular-nums">
                {count}
              </span>
            )}
          </TabsTrigger>
        ))}
      </TabsList>
    </div>
  )
}
