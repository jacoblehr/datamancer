import { ChevronLeft, ChevronRight, ChevronsLeft, ChevronsRight } from 'lucide-react'
import { ExportButton } from './controls'
import { PAGE_SIZE_OPTIONS, pageRange } from './model'

interface Props {
  offset: number
  maxOffset: number
  pageSize: number
  total: number
  visibleCount: number
  loading: boolean
  failed: boolean
  isFiltered: boolean
  setOffset: (offset: number) => void
  setPageSize: (pageSize: number) => void
  onExport?: (format: 'csv' | 'xlsx' | 'parquet') => void
  /** Names the data an export writes. */
  exportHeading?: string
}

export function GridPager({ offset, maxOffset, pageSize, total, visibleCount, loading, failed, isFiltered, setOffset, setPageSize, onExport, exportHeading }: Props) {
  const { showingFrom, showingTo, currentPage, totalPages } = pageRange(offset, pageSize, total, visibleCount)
  const rangeLabel = `${isFiltered ? 'Matches' : 'Rows'} ${showingFrom}-${showingTo} of ${total.toLocaleString()}`

  // One page: paging controls would all be disabled, so show only the count.
  if (totalPages <= 1 && offset === 0) {
    return (
      <div className="@container flex-shrink-0">
        <div className="flex h-10 items-center gap-3 border-t border-surface-border bg-surface-raised/45 px-4 text-xs text-gray-400">
          <span role="status" className="min-w-0 flex-1 truncate">{loading ? 'Loading rows…' : failed ? 'Page not loaded' : rangeLabel}</span>
          {onExport && <ExportButton onExport={onExport} heading={exportHeading} />}
        </div>
      </div>
    )
  }

  // Keep the pager on one line as labels and page jump drop out by container width.
  return (
    <div className="@container flex-shrink-0">
      <div className="flex items-center gap-3 border-t border-surface-border bg-surface-raised/45 px-4 py-2 text-xs text-gray-400">
        <button className="icon-btn h-7 w-7 disabled:opacity-40" disabled={offset === 0 || loading} onClick={() => setOffset(0)} title="First page" aria-label="First page">
          <ChevronsLeft size={14} aria-hidden />
        </button>
        <button className="btn-ghost px-2 py-0.5 disabled:opacity-40" disabled={offset === 0 || loading} onClick={() => setOffset(Math.max(0, offset - pageSize))} aria-label="Previous page">
          <ChevronLeft size={14} aria-hidden />
          <span className="hidden @xl:inline">Prev</span>
        </button>
        <span className="min-w-0 flex-1 truncate whitespace-nowrap text-center">
          <span role="status">{loading ? 'Loading rows…' : failed ? 'Page not loaded' : rangeLabel}</span>
          {totalPages > 1 && (
            <span className="ml-2 hidden items-center gap-1 text-gray-500 @lg:inline-flex">
              /
              <form
                className="inline-flex items-center gap-1"
                onSubmit={(event) => {
                  event.preventDefault()
                  const input = event.currentTarget.querySelector('input') as HTMLInputElement
                  const page = parseInt(input.value, 10)
                  if (!Number.isNaN(page) && page >= 1 && page <= totalPages) setOffset((page - 1) * pageSize)
                  else input.value = String(currentPage)
                }}
              >
                <span>p.</span>
                <input
                  type="number"
                  min={1}
                  max={totalPages}
                  key={currentPage}
                  defaultValue={currentPage}
                  className="h-5 w-10 rounded border border-surface-border/60 bg-surface px-1 text-center text-xs tabular-nums text-gray-300 focus:border-brand/50 focus:outline-none [appearance:textfield] [&::-webkit-inner-spin-button]:appearance-none"
                  aria-label="Jump to page"
                  onFocus={(event) => event.target.select()}
                />
                <span>of {totalPages}</span>
              </form>
            </span>
          )}
        </span>
        <label className="hidden items-center gap-1 text-gray-500 @xl:flex">
          <span>Rows</span>
          <select
            className="h-6 rounded border border-surface-border/60 bg-surface px-1 text-xs text-gray-300 focus:border-brand/50 focus:outline-none"
            value={pageSize}
            onChange={(event) => {
              const next = Number(event.target.value)
              setPageSize(next)
              setOffset(0)
              try { localStorage.setItem('grid-page-size', String(next)) } catch { /* ignore */ }
            }}
            aria-label="Rows per page"
          >
            {PAGE_SIZE_OPTIONS.map((size) => (
              <option key={size} value={size}>{size}</option>
            ))}
          </select>
        </label>
        <button className="btn-ghost px-2 py-0.5 disabled:opacity-40" disabled={offset >= maxOffset || loading} onClick={() => setOffset(Math.min(maxOffset, offset + pageSize))} aria-label="Next page">
          <span className="hidden @xl:inline">Next</span>
          <ChevronRight size={14} aria-hidden />
        </button>
        <button className="icon-btn h-7 w-7 disabled:opacity-40" disabled={offset >= maxOffset || loading} onClick={() => setOffset(maxOffset)} title="Last page" aria-label="Last page">
          <ChevronsRight size={14} aria-hidden />
        </button>
        {onExport && <ExportButton onExport={onExport} heading={exportHeading} />}
      </div>
    </div>
  )
}
