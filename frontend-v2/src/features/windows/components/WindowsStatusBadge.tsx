import { Badge } from '@/components/ui/badge'

export function WindowsStatusBadge({ active, children }: { active: boolean; children: string }) {
  return (
    <Badge
      variant="secondary"
      className={active ? 'bg-emerald-500/10 text-emerald-800 dark:text-emerald-300' : 'text-muted-foreground'}
    >
      <span className="size-1.5 rounded-full bg-current" />
      {children}
    </Badge>
  )
}
