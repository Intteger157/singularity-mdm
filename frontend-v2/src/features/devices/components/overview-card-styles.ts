import {
  APP_PAGE_CONTAINER_CLASS,
  PAGE_FLAT_CARD_CLASS,
  pageContainerClass,
} from '@/shared/layout/page-layout'

export { APP_PAGE_CONTAINER_CLASS, PAGE_FLAT_CARD_CLASS, pageContainerClass }

export const OVERVIEW_FLAT_CARD_CLASS = 'border border-border bg-card shadow-none ring-0'
export const OVERVIEW_CARD_HEADER_CLASS =
  'flex flex-row items-center justify-between space-y-0 p-4 pb-2'
export const OVERVIEW_CARD_CONTENT_CLASS = 'p-4 pt-0'

/** Device overview stat tiles — height only; width comes from the parent grid. */
export const METRIC_TILE_CLASS = 'h-full'
export const METRIC_TILE_FULL_WIDTH_CLASS = 'col-span-full h-full w-full'
export const OVERVIEW_STATS_GRID_CLASS =
  'grid grid-cols-[repeat(auto-fill,minmax(250px,1fr))] gap-4'
export const ACTION_CARDS_GRID_CLASS =
  'grid grid-cols-[repeat(auto-fill,minmax(min(100%,320px),1fr))] gap-3'

/** Device detail pages use a slightly wider column than standard admin pages. */
export const DEVICE_DETAIL_PAGE_CONTAINER_CLASS = pageContainerClass('detail')

export const METRIC_TILE_CARD_CLASS = 'gap-0 [--card-spacing:--spacing(3)]'
export const METRIC_TILE_HEADER_CLASS =
  'flex flex-row items-center justify-between space-y-0 p-3 pb-1'
export const METRIC_TILE_CONTENT_CLASS = 'p-3 pt-0'
export const METRIC_TILE_LABEL_CLASS = 'text-xs text-muted-foreground'
export const METRIC_TILE_VALUE_CLASS = 'text-sm font-medium leading-tight'
