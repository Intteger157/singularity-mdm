import { pageContainerClass } from '@/shared/layout/page-layout'
import { cn } from '@/lib/utils'

/** Shared geometry for Windows and Android device detail pages. */
export const DEVICE_DETAIL_CONTAINER_CLASS = pageContainerClass('detail')

export const deviceDetailSectionClass = (className?: string) =>
  cn(
    'min-w-0 rounded-xl border bg-card p-4 shadow-none wrap-anywhere',
    className,
  )

export const DEVICE_OVERVIEW_GRID_CLASS = 'grid gap-5 lg:grid-cols-2'

export const TAB_CONTENT_CLASS =
  'mt-0 h-auto w-full min-w-0 flex-none overflow-visible focus-visible:outline-none'
