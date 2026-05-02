import { useEffect, useState, useMemo, useCallback } from 'react'
import {
  useReactTable,
  getCoreRowModel,
  flexRender,
  type ColumnDef,
} from '@tanstack/react-table'
import {
  ChevronsLeft,
  ChevronsRight,
  ChevronLeft,
  ChevronRight,
  Columns3,
  TableProperties,
  ArrowUp,
  ArrowDown,
  ArrowUpDown,
  Search,
  X,
  Copy,
  Check,
  ListFilter,
} from 'lucide-react'
import { useDatasetStore } from '../store/datasetStore'
import { ColumnInspector } from '../components/ColumnInspector'
import { useIncrementalRows } from '../hooks/useIncrementalRows'
import type { ColumnProfile } from '../types'

const PAGE_SIZE = 100

interface Props {
  datasetId: string
}

type SortDir = 'asc' | 'desc'

export function GridView({ datasetId }: Props) {
  const { datasets, profiles, profileDataset, activeColumnName, setActiveColumn } =
    useDatasetStore()
  const [offset, setOffset] = useState(0)
  const [sortCol, setSortCol] = useState<string | null>(null)
  const [sortDir, setSortDir] = useState<SortDir>('asc')
  const [filterQuery, setFilterQuery] = useState('')
  const [columnFilters, setColumnFilters] = useState<Record<string, string>>({})
  const [showColumnFilters, setShowColumnFilters] = useState(false)
  const [copiedCellId, setCopiedCellId] = useState<string | null>(null)

  const dataset = datasets[datasetId]
  const profile = profiles[datasetId]
  const { rows: visibleRows, total: streamTotal, loading } = useIncrementalRows(datasetId, offset, PAGE_SIZE)

  // Reset all view state when switching datasets
  useEffect(() => {
    setOffset(0)
    setActiveColumn(null)
    setSortCol(null)
    setSortDir('asc')
    setFilterQuery('')
    setColumnFilters({})
  }, [datasetId, setActiveColumn])

  useEffect(() => {
    if (datasetId && !profile) profileDataset(datasetId)
  }, [datasetId, profile, profileDataset])

  // ── Filter + sort (client-side, current page only) ───────────────────────
  const processedRows = useMemo(() => {
    let rows = visibleRows
    const q = filterQuery.trim().toLowerCase()
    if (q) {
      rows = rows.filter((row) =>
        Object.values(row).some((v) => v != null && String(v).toLowerCase().includes(q))
      )
    }
    // Per-column filters
    const activeColFilters = Object.entries(columnFilters).filter(([, v]) => v.trim() !== '')
    for (const [col, raw] of activeColFilters) {
      const term = raw.trim()
      // Operator-based filter: >=, <=, !=, >, <
      const opMatch = term.match(/^(>=|<=|!=|>|<)(.*)$/)
      if (opMatch) {
        const [, op, rhs] = opMatch
        const rhsNum = Number(rhs.trim())
        const rhsStr = rhs.trim()
        rows = rows.filter((row) => {
          const cell = row[col]
          if (cell == null) return false
          const cellNum = Number(cell)
          const cellStr = String(cell)
          if (!isNaN(rhsNum) && !isNaN(cellNum)) {
            if (op === '>') return cellNum > rhsNum
            if (op === '<') return cellNum < rhsNum
            if (op === '>=') return cellNum >= rhsNum
            if (op === '<=') return cellNum <= rhsNum
            if (op === '!=') return cellNum !== rhsNum
          }
          // Lexicographic fallback for dates/strings
          if (op === '>') return cellStr > rhsStr
          if (op === '<') return cellStr < rhsStr
          if (op === '>=') return cellStr >= rhsStr
          if (op === '<=') return cellStr <= rhsStr
          if (op === '!=') return cellStr !== rhsStr
          return true
        })
      } else {
        const lower = term.toLowerCase()
        rows = rows.filter((row) => {
          const cell = row[col]
          return cell != null && String(cell).toLowerCase().includes(lower)
        })
      }
    }
    if (sortCol) {
      rows = [...rows].sort((a, b) => {
        const av = a[sortCol]
        const bv = b[sortCol]
        if (av == null && bv == null) return 0
        if (av == null) return sortDir === 'asc' ? 1 : -1
        if (bv == null) return sortDir === 'asc' ? -1 : 1
        const n = Number(av)
        const m = Number(bv)
        if (!isNaN(n) && !isNaN(m)) return sortDir === 'asc' ? n - m : m - n
        return sortDir === 'asc'
          ? String(av).localeCompare(String(bv))
          : String(bv).localeCompare(String(av))
      })
    }
    return rows
  }, [visibleRows, filterQuery, columnFilters, sortCol, sortDir])

  const toggleSort = (colName: string) => {
    if (sortCol === colName) {
      if (sortDir === 'asc') {
        setSortDir('desc')
      } else {
        setSortCol(null)
        setSortDir('asc')
      }
    } else {
      setSortCol(colName)
      setSortDir('asc')
    }
  }

  const setColumnFilter = (col: string, value: string) => {
    setColumnFilters((prev) => {
      if (value === '') {
        const next = { ...prev }
        delete next[col]
        return next
      }
      return { ...prev, [col]: value }
    })
  }

  const clearAllColumnFilters = () => setColumnFilters({})

  const activeColumnFilterCount = Object.values(columnFilters).filter((v) => v.trim() !== '').length

  const copyCell = useCallback(async (value: unknown, cellId: string) => {
    const text = value == null ? '' : String(value)
    try {
      await navigator.clipboard.writeText(text)
      setCopiedCellId(cellId)
      setTimeout(() => setCopiedCellId((prev) => (prev === cellId ? null : prev)), 1500)
    } catch {
      // clipboard not available
    }
  }, [])

  // ── Column definitions ────────────────────────────────────────────────────
  const rowNumCol: ColumnDef<Record<string, unknown>> = {
    id: '__rownum',
    header: () => (
      <span className="block text-right px-2 py-1 text-2xs text-gray-600 select-none">#</span>
    ),
    cell: ({ row }) => (
      <span className="block text-right px-2 py-1.5 text-2xs text-gray-600 tabular-nums select-none">
        {offset + row.index + 1}
      </span>
    ),
  }

  const dataColumns: ColumnDef<Record<string, unknown>>[] = (dataset?.columns ?? []).map((col) => ({
    id: col.name,
    accessorKey: col.name,
    header: () => (
      <div className="flex items-center w-full overflow-hidden">
        <button
          className={`flex flex-1 min-w-0 items-center gap-1.5 text-left px-2 py-1 hover:text-brand transition-colors ${
            activeColumnName === col.name ? 'text-brand' : 'text-gray-200'
          }`}
          onClick={() => setActiveColumn(activeColumnName === col.name ? null : col.name)}
          title={`Inspect ${col.name}`}
        >
          <TypeIcon type={col.type} />
          <span className="font-mono text-xs truncate">{col.name}</span>
        </button>
        <button
          className={`flex-shrink-0 px-1.5 py-1 transition-colors rounded ${
            sortCol === col.name ? 'text-brand' : 'text-gray-700 hover:text-gray-400'
          }`}
          onClick={(e) => { e.stopPropagation(); toggleSort(col.name) }}
          title={
            sortCol === col.name
              ? sortDir === 'asc' ? 'Sorted A→Z · click for Z→A' : 'Sorted Z→A · click to clear'
              : `Sort by ${col.name}`
          }
          aria-label={`Sort by ${col.name}`}
        >
          {sortCol === col.name ? (
            sortDir === 'asc'
              ? <ArrowUp size={11} aria-hidden />
              : <ArrowDown size={11} aria-hidden />
          ) : (
            <ArrowUpDown size={11} aria-hidden className="opacity-30" />
          )}
        </button>
      </div>
    ),
    cell: ({ getValue, row, column }) => {
      const v = getValue()
      const cellId = `${row.id}::${column.id}`
      const copied = copiedCellId === cellId
      const displayValue = v == null ? '' : String(v)
      return (
        <div
          className="group relative px-2 py-1.5 cursor-pointer hover:bg-brand/5 transition-colors"
          onClick={() => copyCell(v, cellId)}
          title={displayValue || undefined}
          role="button"
          tabIndex={-1}
          aria-label={`Copy: ${displayValue || 'null'}`}
        >
          <span className="font-mono text-xs text-gray-300 block truncate">
            {v == null ? <span className="text-gray-600 italic">null</span> : displayValue}
          </span>
          <span className={`absolute right-1.5 top-1/2 -translate-y-1/2 transition-opacity pointer-events-none ${
            copied ? 'opacity-100 text-success' : 'opacity-0 group-hover:opacity-50 text-gray-500'
          }`}>
            {copied ? <Check size={10} aria-hidden /> : <Copy size={10} aria-hidden />}
          </span>
        </div>
      )
    },
  }))

  const columns = [rowNumCol, ...dataColumns]

  const table = useReactTable({
    data: processedRows,
    columns,
    getCoreRowModel: getCoreRowModel(),
  })

  // ── Derived display values ────────────────────────────────────────────────
  const total = streamTotal || (dataset?.rowCount ?? 0)
  const maxOffset = Math.max(0, total - PAGE_SIZE)
  const showingFrom = total === 0 ? 0 : offset + 1
  const showingTo = total === 0 ? 0 : Math.min(offset + visibleRows.length, total)
  const currentPage = total === 0 ? 0 : Math.floor(offset / PAGE_SIZE) + 1
  const totalPages = total === 0 ? 0 : Math.ceil(total / PAGE_SIZE)
  const activeColProfile: ColumnProfile | null = activeColumnName
    ? profile?.columnProfiles.find((c) => c.name === activeColumnName) ?? null
    : null

  const isLive = loading
  const isFiltered = filterQuery.trim().length > 0 || activeColumnFilterCount > 0

  return (
    <div className="flex h-full overflow-hidden">
      <div className="flex flex-col flex-1 overflow-hidden relative">

        {/* ── Toolbar ─────────────────────────────────────────────────────── */}
        <div className="flex flex-none items-center gap-3 border-b border-surface-border bg-surface-raised/45 px-4 py-2.5">
          <div className="flex min-w-0 flex-1 items-center gap-3">
            <span className="flex h-8 w-8 flex-shrink-0 items-center justify-center rounded-lg border border-surface-border bg-surface text-brand">
              <TableProperties size={16} aria-hidden />
            </span>
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <p className="truncate text-sm font-semibold text-gray-100">{dataset?.name ?? 'Dataset'}</p>
                {isLive && <span className="live-dot" aria-hidden />}
              </div>
              <p className="text-2xs text-gray-600">
                {total.toLocaleString()} rows / {(dataset?.columns.length ?? 0).toLocaleString()} columns
                {loading && visibleRows.length > 0 && (
                  <span className="ml-1 text-brand/70">· {visibleRows.length.toLocaleString()} loaded</span>
                )}
                {isFiltered && !loading && (
                  <span className="ml-1 text-brand/70">
                    · {processedRows.length.toLocaleString()} matching
                  </span>
                )}
              </p>
            </div>
          </div>

          {/* Filter input */}
          <div className="relative hidden md:flex items-center flex-shrink-0">
            <Search size={12} className="absolute left-2.5 text-gray-600 pointer-events-none" aria-hidden />
            <input
              className="field-input h-7 w-40 pl-7 pr-6 text-xs py-0"
              placeholder="Filter page…"
              value={filterQuery}
              onChange={(e) => setFilterQuery(e.target.value)}
              aria-label="Filter rows on current page"
            />
            {filterQuery && (
              <button
                className="icon-btn absolute right-0.5 h-6 w-6"
                onClick={() => setFilterQuery('')}
                aria-label="Clear filter"
              >
                <X size={10} aria-hidden />
              </button>
            )}
          </div>

          {/* Column filters toggle */}
          <button
            className={`hidden md:flex items-center gap-1 h-7 px-2 rounded border text-xs transition-colors flex-shrink-0 ${
              showColumnFilters || activeColumnFilterCount > 0
                ? 'bg-brand/20 border-brand/40 text-brand'
                : 'border-surface-border text-gray-500 hover:text-gray-300 hover:border-surface-border/80'
            }`}
            onClick={() => setShowColumnFilters((v) => !v)}
            title="Toggle per-column filters"
            aria-pressed={showColumnFilters}
          >
            <ListFilter size={12} aria-hidden />
            {activeColumnFilterCount > 0 && (
              <span className="font-medium">{activeColumnFilterCount}</span>
            )}
          </button>

          {/* Active sort chip + column filter chips + inspect hint */}
          <div className="hidden items-center gap-2 text-xs text-gray-600 lg:flex flex-shrink-0 flex-wrap">
            {sortCol && (
              <span className="inline-flex items-center gap-1 rounded-md border border-brand/20 bg-brand/10 px-2 py-0.5 text-brand">
                {sortDir === 'asc' ? <ArrowUp size={10} aria-hidden /> : <ArrowDown size={10} aria-hidden />}
                <span className="max-w-[80px] truncate font-mono">{sortCol}</span>
                <button
                  className="opacity-60 hover:opacity-100 ml-0.5"
                  onClick={() => { setSortCol(null); setSortDir('asc') }}
                  aria-label="Clear sort"
                >
                  <X size={10} aria-hidden />
                </button>
              </span>
            )}
            {activeColumnFilterCount > 0 && (
              Object.entries(columnFilters)
                .filter(([, v]) => v.trim() !== '')
                .slice(0, 3)
                .map(([col, val]) => (
                  <span key={col} className="inline-flex items-center gap-1 rounded-md border border-info/20 bg-info/10 px-2 py-0.5 text-info text-2xs">
                    <span className="font-mono max-w-[60px] truncate">{col}</span>
                    <span className="opacity-70">: {val}</span>
                    <button className="opacity-60 hover:opacity-100 ml-0.5" onClick={() => setColumnFilter(col, '')} aria-label={`Clear filter for ${col}`}>
                      <X size={10} aria-hidden />
                    </button>
                  </span>
                ))
            )}
            {activeColumnFilterCount > 3 && (
              <span className="text-2xs text-gray-600">+{activeColumnFilterCount - 3} more</span>
            )}
            {activeColumnFilterCount > 0 && (
              <button className="text-2xs text-gray-600 hover:text-gray-400" onClick={clearAllColumnFilters}>
                Clear all
              </button>
            )}
            {activeColumnName ? (
              <span className="rounded-md border border-brand/20 bg-brand/10 px-2.5 py-0.5 text-brand">
                Inspecting {activeColumnName}
              </span>
            ) : (
              !sortCol && activeColumnFilterCount === 0 && (
                <span className="text-gray-600">Click a column name to inspect</span>
              )
            )}
          </div>
        </div>

        {/* ── Skeleton rows while initial batch is loading ─────────────────── */}
        {loading && visibleRows.length === 0 && (
          <div className="flex-1 overflow-hidden p-0">
            <table className="border-collapse w-full">
              <thead className="sticky top-0 z-10 bg-surface-raised shadow-sm shadow-black/20">
                <tr className="border-b border-surface-border">
                  <th className="border-r border-surface-border/40 px-2 py-2.5" style={{ width: 44, minWidth: 44 }} />
                  {(dataset?.columns ?? Array.from({ length: 5 })).map((_, i) => (
                    <th key={i} className="border-r border-surface-border/40 px-2 py-2.5" style={{ minWidth: 100, maxWidth: 220 }}>
                      <div className="skeleton h-3 w-20 rounded" />
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {Array.from({ length: 12 }).map((_, ri) => (
                  <tr key={ri} className={`border-b border-surface-border/20 ${ri % 2 === 0 ? '' : 'bg-surface-raised/25'}`}>
                    <td className="border-r border-surface-border/20 px-2 py-2" style={{ width: 44, minWidth: 44 }}>
                      <div className="skeleton rounded h-3 w-6 ml-auto" style={{ animationDelay: `${(ri * 0.08).toFixed(2)}s` }} />
                    </td>
                    {(dataset?.columns ?? Array.from({ length: 5 })).map((_, ci) => (
                      <td key={ci} className="border-r border-surface-border/20 px-2 py-2" style={{ minWidth: 100, maxWidth: 220 }}>
                        <div
                          className="skeleton rounded"
                          style={{
                            height: '0.75rem',
                            width: `${55 + ((ri * 3 + ci * 7) % 35)}%`,
                            animationDelay: `${(ri * 0.08 + ci * 0.04).toFixed(2)}s`,
                          }}
                        />
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}

        {/* ── No data empty state ──────────────────────────────────────────── */}
        {!loading && visibleRows.length === 0 && (
          <div className="flex flex-col items-center justify-center h-full text-sm">
            <Columns3 size={30} className="mb-3 text-gray-600" aria-hidden />
            <p className="font-medium text-gray-400">No rows to display</p>
            <p className="text-xs text-gray-600 mt-1">
              {dataset ? `${dataset.columns.length} columns were detected.` : 'Dataset metadata is still loading.'}
            </p>
          </div>
        )}

        {/* ── Filter empty state ───────────────────────────────────────────── */}
        {!loading && visibleRows.length > 0 && processedRows.length === 0 && (
          <div className="flex flex-col items-center justify-center h-full text-sm">
            <Search size={28} className="mb-3 text-gray-600" aria-hidden />
            <p className="font-medium text-gray-400">No rows match "{filterQuery}"</p>
            <button className="mt-2 text-xs text-brand hover:underline" onClick={() => setFilterQuery('')}>
              Clear filter
            </button>
          </div>
        )}

        {/* ── Table — shown as soon as any rows have arrived ───────────────── */}
        {visibleRows.length > 0 && processedRows.length > 0 && (
          <div className={`flex-1 overflow-auto scan-overlay${isLive ? ' is-live' : ''}`}>
            <table className="border-collapse w-full">
              <thead className="sticky top-0 z-10 bg-surface-raised shadow-sm shadow-black/20">
                {table.getHeaderGroups().map((hg) => (
                  <tr key={hg.id} className="border-b border-surface-border">
                    {hg.headers.map((header) => (
                      <th
                        key={header.id}
                        className={`border-r border-surface-border/40 align-top transition-colors ${
                          header.id !== '__rownum' && activeColumnName === header.id
                            ? 'col-active-th'
                            : 'bg-surface-raised'
                        }`}
                        style={
                          header.id === '__rownum'
                            ? { width: 44, minWidth: 44 }
                            : { minWidth: 100, maxWidth: 220 }
                        }
                      >
                        {flexRender(header.column.columnDef.header, header.getContext())}
                      </th>
                    ))}
                  </tr>
                ))}
                {/* ── Per-column filter row ─────────────────────────────── */}
                {showColumnFilters && (
                  <tr className="border-b border-surface-border/60 bg-surface/80">
                    {/* row num spacer */}
                    <th className="border-r border-surface-border/30 bg-surface/80" style={{ width: 44, minWidth: 44 }} />
                    {(dataset?.columns ?? []).map((col) => (
                      <th
                        key={col.name}
                        className="border-r border-surface-border/30 px-1.5 py-1 bg-surface/80"
                        style={{ minWidth: 100, maxWidth: 220 }}
                      >
                        <div className="relative">
                          <input
                            className="w-full h-6 px-2 pr-5 text-2xs bg-surface border border-surface-border/60 rounded text-gray-300 placeholder-gray-700 focus:outline-none focus:border-info/50 focus:ring-1 focus:ring-info/20"
                            placeholder={col.type === 'integer' || col.type === 'float' ? '>0' : col.type === 'date' ? '>2020-01-01' : 'filter…'}
                            value={columnFilters[col.name] ?? ''}
                            onChange={(e) => setColumnFilter(col.name, e.target.value)}
                            aria-label={`Filter ${col.name}`}
                          />
                          {columnFilters[col.name] && (
                            <button
                              className="absolute right-0.5 top-1/2 -translate-y-1/2 text-gray-600 hover:text-gray-300 p-0.5"
                              onClick={() => setColumnFilter(col.name, '')}
                              aria-label={`Clear filter for ${col.name}`}
                            >
                              <X size={9} aria-hidden />
                            </button>
                          )}
                        </div>
                      </th>
                    ))}
                  </tr>
                )}
              </thead>
              <tbody>
                {table.getRowModel().rows.map((row, i) => {
                  const staggerCls = `stagger-${Math.min(i, 10)}`
                  return (
                    <tr
                      key={row.id}
                      className={`stream-row ${staggerCls} border-b border-surface-border/20 transition-colors hover:bg-surface-raised/40 ${i % 2 === 0 ? '' : 'bg-surface-raised/25'}`}
                    >
                      {row.getVisibleCells().map((cell) => (
                        <td
                          key={cell.id}
                          className={`border-r border-surface-border/20 align-top ${
                            cell.column.id === '__rownum'
                              ? 'bg-surface-raised/60'
                              : cell.column.id === activeColumnName
                              ? 'col-active-td'
                              : ''
                          }`}
                          style={
                            cell.column.id === '__rownum'
                              ? { width: 44, minWidth: 44 }
                              : { minWidth: 100, maxWidth: 220 }
                          }
                        >
                          {flexRender(cell.column.columnDef.cell, cell.getContext())}
                        </td>
                      ))}
                    </tr>
                  )
                })}
                {/* Trailing skeleton rows while further batches load */}
                {loading && (
                  Array.from({ length: 4 }).map((_, i) => (
                    <tr key={`buf-${i}`} className={`border-b border-surface-border/20 ${(visibleRows.length + i) % 2 === 0 ? '' : 'bg-surface-raised/25'}`}>
                      <td className="border-r border-surface-border/20 px-2 py-2" style={{ width: 44, minWidth: 44 }}>
                        <div className="skeleton rounded h-3 w-5 ml-auto" />
                      </td>
                      {(dataset?.columns ?? []).map((_, ci) => (
                        <td key={ci} className="border-r border-surface-border/20 px-2 py-2" style={{ minWidth: 100, maxWidth: 220 }}>
                          <div className="skeleton rounded" style={{ height: '0.75rem', width: `${50 + ((i * 5 + ci * 9) % 40)}%` }} />
                        </td>
                      ))}
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        )}

        {/* ── Pagination ───────────────────────────────────────────────────── */}
        <div className="flex items-center gap-3 px-4 py-2 border-t border-surface-border bg-surface-raised/45 text-xs text-gray-400 flex-shrink-0">
          <button
            className="icon-btn h-7 w-7 disabled:opacity-40"
            disabled={offset === 0 || loading}
            onClick={() => setOffset(0)}
            title="First page"
            aria-label="First page"
          >
            <ChevronsLeft size={14} aria-hidden />
          </button>
          <button
            className="btn-ghost px-2 py-0.5 disabled:opacity-40"
            disabled={offset === 0 || loading}
            onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}
          >
            <ChevronLeft size={14} aria-hidden />
            Prev
          </button>
          <span className="min-w-0 flex-1 text-center">
            {isFiltered
              ? `${processedRows.length.toLocaleString()} of ${visibleRows.length.toLocaleString()} rows match filter`
              : `Rows ${showingFrom}–${showingTo} of ${total.toLocaleString()}`}
            {totalPages > 0 && !isFiltered && (
              <span className="text-gray-600"> / page {currentPage} of {totalPages}</span>
            )}
          </span>
          <button
            className="btn-ghost px-2 py-0.5 disabled:opacity-40"
            disabled={offset >= maxOffset || loading}
            onClick={() => setOffset(Math.min(maxOffset, offset + PAGE_SIZE))}
          >
            Next
            <ChevronRight size={14} aria-hidden />
          </button>
          <button
            className="icon-btn h-7 w-7 disabled:opacity-40"
            disabled={offset >= maxOffset || loading}
            onClick={() => setOffset(maxOffset)}
            title="Last page"
            aria-label="Last page"
          >
            <ChevronsRight size={14} aria-hidden />
          </button>
        </div>
      </div>

      {/* ── Column inspector ─────────────────────────────────────────────── */}
      {activeColProfile && (
        <aside className="w-64 flex-shrink-0 border-l border-surface-border bg-surface-raised">
          <ColumnInspector
            profile={activeColProfile}
            onClose={() => setActiveColumn(null)}
          />
        </aside>
      )}
    </div>
  )
}

function TypeIcon({ type }: { type: string }) {
  const config: Record<string, { label: string; cls: string }> = {
    string:  { label: 'T',   cls: 'text-sky-400' },
    integer: { label: '#',   cls: 'text-violet-400' },
    float:   { label: '~',   cls: 'text-indigo-400' },
    boolean: { label: '⊕',  cls: 'text-emerald-400' },
    date:    { label: 'D',   cls: 'text-amber-400' },
    json:    { label: '{}',  cls: 'text-orange-400' },
    unknown: { label: '?',   cls: 'text-gray-500' },
  }
  const { label, cls } = config[type] ?? config.unknown
  return (
    <span className={`text-2xs w-4 text-center flex-shrink-0 font-bold leading-none ${cls}`}>
      {label}
    </span>
  )
}
