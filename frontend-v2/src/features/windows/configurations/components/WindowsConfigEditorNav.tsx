import type { ReactNode } from 'react'

interface WindowsConfigEditorEmptyStateProps {
  icon: ReactNode
  title: string
  description: string
  action: ReactNode
}

export function WindowsConfigEditorEmptyState({
  icon,
  title,
  description,
  action,
}: WindowsConfigEditorEmptyStateProps) {
  return (
    <div className="flex flex-col items-center justify-center rounded-lg border border-dashed px-3 py-10 text-center">
      <div className="mb-4 text-muted-foreground">{icon}</div>
      <p className="text-sm font-medium text-foreground">{title}</p>
      <p className="mt-1 max-w-md text-sm text-muted-foreground">{description}</p>
      <div className="mt-6 max-w-full [&_button]:h-auto [&_button]:min-h-8 [&_button]:whitespace-normal">{action}</div>
    </div>
  )
}
