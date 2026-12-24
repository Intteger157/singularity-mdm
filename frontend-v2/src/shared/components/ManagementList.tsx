import { useEffect, useRef, useState, type ReactElement, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Loader2, Pencil, SearchX, Trash2, type LucideIcon } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { ManagementSearch } from '@/shared/components/ManagementSearch'
import { cn } from '@/lib/utils'
import { ListPagination } from '@/shared/components/ListPagination'
import { usePaginatedList } from '@/shared/hooks/use-paginated-list'

interface ManagementListProps<T> {
  title: string
  icon: LucideIcon
  items?: T[]
  isLoading: boolean
  error: unknown
  errorLabel: string
  retry: () => void
  emptyLabel: string
  searchPlaceholder: string
  match?: (item: T, query: string) => boolean
  onSearch?: (query: string) => void
  pagination?: {
    pageNum: number
    pageSize: number
    totalItems: number
    onPageChange: (page: number) => void
  }
  toolbar?: ReactNode
  actions?: (item: T) => ReactNode
  deleteDisabled?: (item: T) => boolean
  deleteTitle?: (item: T) => string
  columns: {
    label: string
    render: (item: T) => ReactNode
    compact?: boolean
  }[]
  onOpen?: (item: T) => void
  onEdit?: (item: T) => void
  editLink?: (item: T) => ReactElement
  onDelete?: (item: T) => void
}

const matchAll = () => true

export function ManagementList<T extends { id?: number }>({
  title, icon: Icon, items, isLoading, error, errorLabel, retry, emptyLabel,
  searchPlaceholder, match, onSearch, pagination, toolbar, columns, onOpen,
  onEdit, editLink, actions, onDelete, deleteDisabled, deleteTitle,
}: ManagementListProps<T>) {
  const { t } = useTranslation()
  const [query, setQuery] = useState('')
  const search = useRef<HTMLInputElement>(null)
  const lastSearch = useRef('')
  const local = usePaginatedList(items ?? [], query, match ?? matchAll)
  const pageItems = pagination ? items ?? [] : local.pageItems
  const { pageNum, totalItems } = pagination ?? local
  const totalPages = pagination ? Math.max(1, Math.ceil(totalItems / pagination.pageSize)) : local.totalPages
  const from = pagination ? (pageNum - 1) * pagination.pageSize + 1 : local.from
  const to = pagination ? Math.min(pageNum * pagination.pageSize, totalItems) : local.to
  const setPageNum = pagination?.onPageChange ?? local.setPageNum
  const hasActions = onEdit || editLink || actions || onDelete

  useEffect(() => {
    const next = query.trim()
    if (!onSearch || next === lastSearch.current) return
    const timer = setTimeout(() => {
      lastSearch.current = next
      onSearch(next)
    }, next ? 250 : 0)
    return () => clearTimeout(timer)
  }, [onSearch, query])

  useEffect(() => {
    if (!isLoading && !error && pageNum > totalPages) setPageNum(totalPages)
  }, [pageNum, totalPages, isLoading, error, setPageNum])

  const clear = () => {
    setQuery('')
    search.current?.focus()
  }

  return (
    <div className="@container overflow-hidden rounded-xl border bg-card text-sm">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b p-3">
        <ManagementSearch
          className="@xl:max-w-sm"
          inputRef={search}
          placeholder={searchPlaceholder}
          value={query}
          onChange={setQuery}
        />
        {toolbar}
        <span role="status" className="pr-1 text-xs text-muted-foreground tabular-nums">
          {!isLoading && !error && t('common.list.count', { count: totalItems })}
        </span>
      </div>

      {isLoading ? (
        <div role="status" className="flex items-center justify-center gap-2 py-12 text-muted-foreground">
          <Loader2 className="size-4 animate-spin" />
          {t('common.loading')}
        </div>
      ) : error ? (
        <div role="alert" className="space-y-3 px-4 py-12 text-center">
          <p className="text-destructive">{errorLabel}</p>
          <Button type="button" variant="outline" onClick={retry}>{t('common.retry')}</Button>
        </div>
      ) : !totalItems ? (
        <div className="flex flex-col items-center gap-3 px-4 py-12 text-center text-muted-foreground">
          {query.trim() ? <SearchX className="size-7" /> : <Icon className="size-7" />}
          <p>{query.trim() ? t('common.list.noMatches') : emptyLabel}</p>
          {query.trim() && (
            <Button type="button" variant="outline" onClick={clear}>{t('common.list.reset')}</Button>
          )}
        </div>
      ) : (
        <table aria-label={title} className="w-full text-left @max-3xl:block">
          <thead className="border-b bg-muted/40 text-xs text-muted-foreground @max-3xl:sr-only">
            <tr>
              {columns.map(({ label, compact }) => (
                <th key={label} scope="col" className={cn('px-4 py-3 font-medium', compact && 'w-px whitespace-nowrap')}>
                  {label}
                </th>
              ))}
              {hasActions && <th scope="col" className="w-px px-4 py-3 text-right font-medium">{t('common.actions')}</th>}
            </tr>
          </thead>
          <tbody className="divide-y @max-3xl:block">
            {pageItems.map((item, rowIndex) => (
              <tr
                key={item.id ?? rowIndex}
                tabIndex={onOpen ? 0 : undefined}
                onClick={onOpen ? () => onOpen(item) : undefined}
                onKeyDown={(event) => {
                  if (onOpen && event.target === event.currentTarget && (event.key === 'Enter' || event.key === ' ')) {
                    event.preventDefault()
                    onOpen(item)
                  }
                }}
                className={cn(
                  'hover:bg-muted/30 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring',
                  '@max-3xl:grid @max-3xl:grid-cols-[minmax(0,1fr)_auto] @max-3xl:items-center @max-3xl:gap-2 @max-3xl:p-4',
                  onOpen && 'cursor-pointer',
                )}
              >
                {columns.map(({ label, render, compact }, index) => (
                  <td
                    key={label}
                    className={cn(
                      'min-w-0 px-4 py-3 wrap-anywhere @max-3xl:p-0',
                      index === 0
                        ? 'font-medium'
                        : 'text-muted-foreground @max-3xl:col-span-full @max-3xl:flex @max-3xl:justify-between @max-3xl:gap-3 @max-3xl:text-right @max-3xl:text-xs',
                      compact && 'tabular-nums @3xl:whitespace-nowrap',
                    )}
                  >
                    {index > 0 && <span aria-hidden className="shrink-0 @3xl:hidden">{label}</span>}
                    <div className="min-w-0">{render(item)}</div>
                  </td>
                ))}
                {hasActions && (
                  <td
                    className="px-4 py-3 @max-3xl:col-start-2 @max-3xl:row-start-1 @max-3xl:p-0"
                    onClick={(event) => event.stopPropagation()}
                  >
                    <div className="flex justify-end gap-1">
                      {(onEdit || editLink) && (
                        <Button
                          type="button" variant="ghost" size="icon"
                          title={t('common.edit')} aria-label={t('common.edit')}
                          nativeButton={!editLink}
                          render={editLink?.(item)}
                          onClick={onEdit ? () => onEdit(item) : undefined}
                        >
                          <Pencil />
                        </Button>
                      )}
                      {actions?.(item)}
                      {onDelete && (
                        <Button
                          type="button" variant="ghost" size="icon"
                          title={deleteTitle?.(item) ?? t('common.delete')}
                          aria-label={deleteTitle?.(item) ?? t('common.delete')}
                          disabled={deleteDisabled?.(item)}
                          className="text-muted-foreground hover:bg-destructive/10 hover:text-destructive focus-visible:text-destructive"
                          onClick={() => onDelete(item)}
                        >
                          <Trash2 />
                        </Button>
                      )}
                    </div>
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {!isLoading && !error && totalPages > 1 && (
        <div className="border-t px-3 py-3 [&_div]:flex-wrap">
          <ListPagination
            pageNum={pageNum} totalPages={totalPages} from={from} to={to}
            totalItems={totalItems} onPageChange={setPageNum}
          />
        </div>
      )}
    </div>
  )
}
