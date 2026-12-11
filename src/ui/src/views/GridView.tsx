import { useCallback, useDeferredValue, useEffect, useMemo, useRef, useState, type MouseEvent } from 'react'
import { useVirtualizer } from '@tanstack/react-virtual'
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
  Search,
  X,
  Copy,
  ListFilter,
  Square,
  CheckSquare,
  MinusSquare,
  Plus,
} from 'lucide-react'
import { useDatasetStore } from '../store/datasetStore'
import { useToast } from '../components/ToastProvider'
import { ColumnInspector } from '../components/ColumnInspector'
import { Dialog } from '../components/Dialog'
import { useIncrementalRows } from '../hooks/useIncrementalRows'
import type { ColumnProfile, TransformSpec } from '../types'
import { gridToSteps, type StepDraft } from './grid/toSteps'
import { DATA_COLUMN_WIDTH, DEFAULT_PAGE_SIZE, NULL_KEY, PAGE_SIZE_OPTIONS, ROW_HEADER_WIDTH, type ColumnFilterState, type CompiledColumnFilter, type FilterDraft, type FilterPopupState, type GridRow, type SortDir } from './grid/model'
import { compareValues, formatTsvCell, isActiveColumnFilter, matchesCondition, valueKey, valueLabel } from './grid/utils'
import { ColumnHeader, MemoGridCell, MemoSelectableRowHeaderCell, MemoVirtualRow } from './grid/cells'
import { ExportButton, FilterPopout } from './grid/controls'

interface Props {
  datasetId: string
  onExport?: (format: 'csv' | 'xlsx' | 'parquet') => void
  /** Hide the title block when the surrounding view already names the data. */
  compact?: boolean
  /** Turn a profile issue's suggested fix into a workflow step. */
  onApplyFix?: (spec: TransformSpec) => void
  /** Turn the current filters and sort into workflow steps. */
  onMakeSteps?: (steps: StepDraft[]) => void | Promise<void>
}

export function GridView({ datasetId, onExport, compact = false, onApplyFix, onMakeSteps }: Props) {
  const {
    datasets,
    profiles,
    profileDataset,
    activeColumnName,
    setActiveColumn,
  } = useDatasetStore()
  const toast = useToast()
  const [offset, setOffset] = useState(0)
  const [pageSize, setPageSize] = useState<number>(() => {
    try {
      const stored = Number(localStorage.getItem('grid-page-size') || DEFAULT_PAGE_SIZE)
      return PAGE_SIZE_OPTIONS.includes(stored as typeof PAGE_SIZE_OPTIONS[number]) ? stored : DEFAULT_PAGE_SIZE
    } catch {
      return DEFAULT_PAGE_SIZE
    }
  })
  const [sortCol, setSortCol] = useState<string | null>(null)
  const [sortDir, setSortDir] = useState<SortDir>('asc')
  const [filterQuery, setFilterQuery] = useState('')
  const [columnFilters, setColumnFilters] = useState<Record<string, ColumnFilterState>>({})
  const [filterPopup, setFilterPopup] = useState<FilterPopupState | null>(null)
  const [filterDraft, setFilterDraft] = useState<FilterDraft | null>(null)
  const [copiedCellId, setCopiedCellId] = useState<string | null>(null)
  const [selectedCellId, setSelectedCellId] = useState<string | null>(null)
  const [cellDetail, setCellDetail] = useState<{ column: string; text: string } | null>(null)
  const [pinnedColumn, setPinnedColumn] = useState<string | null>(null)
  const [dense, setDense] = useState(() => localStorage.getItem('grid-dense') === 'true')
  const changeDensity = () => {
    localStorage.setItem('grid-dense', String(!dense))
    setDense(!dense)
  }
  const [selectedRows, setSelectedRows] = useState<Set<number>>(() => new Set())
  const tableContainerRef = useRef<HTMLDivElement>(null)
  const filterInputRef = useRef<HTMLInputElement>(null)

  // Stable refs for cell-state values used inside dataColumns cell renderers.
  // Using refs prevents dataColumns from being re-created whenever a cell is
  // selected/copied/edited — keeping TanStack Table's row model stable during
  // scroll and avoiding unnecessary re-renders of off-screen rows.
  const selectedCellIdRef = useRef(selectedCellId)
  selectedCellIdRef.current = selectedCellId
  const copiedCellIdRef = useRef(copiedCellId)
  copiedCellIdRef.current = copiedCellId

  const dataset = datasets[datasetId]
  const profile = profiles[datasetId]
  const { rows: visibleRows, total: streamTotal, loading, error: rowFetchError } = useIncrementalRows(datasetId, offset, pageSize)
  const deferredFilterQuery = useDeferredValue(filterQuery)
  const deferredColumnFilters = useDeferredValue(columnFilters)
  const dataColumnNames = useMemo(() => (dataset?.columns ?? []).map((col) => col.name), [dataset?.columns])

  useEffect(() => {
    setOffset(0)
    setActiveColumn(null)
    setSortCol(null)
    setSortDir('asc')
    setFilterQuery('')
    setColumnFilters({})
    setFilterPopup(null)
    setFilterDraft(null)
    setSelectedCellId(null)
    setCellDetail(null)
    setPinnedColumn(null)
    setSelectedRows(new Set())
  }, [datasetId, setActiveColumn])

  useEffect(() => {
    setSelectedCellId(null)
    setSelectedRows(new Set())
    setFilterPopup(null)
    setFilterDraft(null)
  }, [offset])

  useEffect(() => {
    if (datasetId && !profile) profileDataset(datasetId)
  }, [datasetId, profile, profileDataset])

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      const ctrl = event.ctrlKey || event.metaKey
      const tag = (event.target as HTMLElement | null)?.tagName
      if (ctrl && event.key.toLowerCase() === 'f' && tag !== 'INPUT' && tag !== 'TEXTAREA') {
        event.preventDefault()
        filterInputRef.current?.focus()
        filterInputRef.current?.select()
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])

  useEffect(() => {
    if (!filterPopup) return
    const onPointerDown = (event: PointerEvent) => {
      const target = event.target as HTMLElement | null
      if (target?.closest('[data-filter-popout="true"]') || target?.closest('[data-filter-trigger="true"]')) return
      setFilterPopup(null)
      setFilterDraft(null)
    }
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setFilterPopup(null)
        setFilterDraft(null)
      }
    }
    window.addEventListener('pointerdown', onPointerDown)
    window.addEventListener('keydown', onKeyDown)
    return () => {
      window.removeEventListener('pointerdown', onPointerDown)
      window.removeEventListener('keydown', onKeyDown)
    }
  }, [filterPopup])

  const pageRows = useMemo<GridRow[]>(() => {
    return visibleRows.map((row, pageIndex) => {
      const rowIndex = offset + pageIndex
      return {
        ...row,
        __rowIndex: rowIndex,
      }
    })
  }, [visibleRows, offset])

  const pageRowsByIndex = useMemo(() => {
    const map = new Map<number, GridRow>()
    for (const row of pageRows) map.set(row.__rowIndex, row)
    return map
  }, [pageRows])

  const uniqueValuesForColumn = useCallback((column: string) => {
    const counts = new Map<string, number>()
    for (const row of pageRows) {
      const key = valueKey(row[column])
      counts.set(key, (counts.get(key) ?? 0) + 1)
    }
    return Array.from(counts.entries())
      .sort(([aKey, aCount], [bKey, bCount]) => {
        if (aKey === NULL_KEY) return -1
        if (bKey === NULL_KEY) return 1
        if (aCount !== bCount) return bCount - aCount
        return valueLabel(aKey).localeCompare(valueLabel(bKey))
      })
      .map(([key, count]) => ({ key, label: valueLabel(key), count }))
  }, [pageRows])

  const activeColumnFilterCount = useMemo(() => {
    return Object.values(columnFilters).filter(isActiveColumnFilter).length
  }, [columnFilters])

  const activeColumnFilters = useMemo<CompiledColumnFilter[]>(() => {
    return Object.entries(deferredColumnFilters).reduce<CompiledColumnFilter[]>((filters, [column, filter]) => {
      if (!isActiveColumnFilter(filter)) return filters
      filters.push({
        column,
        selected: filter.selected ? new Set(filter.selected) : null,
        condition: filter.condition.trim(),
      })
      return filters
    }, [])
  }, [deferredColumnFilters])

  const filterNeedle = deferredFilterQuery.trim().toLowerCase()
  const pageSearchIndex = useMemo(() => {
    if (!filterNeedle) return null
    const index = new Map<number, string>()
    for (const row of pageRows) {
      index.set(
        row.__rowIndex,
        dataColumnNames
          .map((name) => {
            const value = row[name]
            return value == null ? '' : String(value).toLowerCase()
          })
          .join('\u0000'),
      )
    }
    return index
  }, [dataColumnNames, filterNeedle, pageRows])

  const processedRows = useMemo(() => {
    let rows = pageRows
    if (filterNeedle && pageSearchIndex) {
      rows = rows.filter((row) => pageSearchIndex.get(row.__rowIndex)?.includes(filterNeedle))
    }

    for (const filter of activeColumnFilters) {
      rows = rows.filter((row) => {
        if (filter.selected && !filter.selected.has(valueKey(row[filter.column]))) return false
        if (filter.condition && !matchesCondition(row[filter.column], filter.condition)) return false
        return true
      })
    }

    if (sortCol) {
      rows = [...rows].sort((a, b) => compareValues(a[sortCol], b[sortCol], sortDir))
    }
    return rows
  }, [activeColumnFilters, filterNeedle, pageRows, pageSearchIndex, sortCol, sortDir])

  const processedRowIndexes = useMemo(() => processedRows.map((row) => row.__rowIndex), [processedRows])
  const selectedVisibleCount = useMemo(
    () => processedRowIndexes.filter((rowIndex) => selectedRows.has(rowIndex)).length,
    [processedRowIndexes, selectedRows],
  )
  const allVisibleRowsSelected = processedRowIndexes.length > 0 && selectedVisibleCount === processedRowIndexes.length
  const someVisibleRowsSelected = selectedVisibleCount > 0 && !allVisibleRowsSelected
  const selectedLoadedRows = useMemo(() => (
    Array.from(selectedRows)
      .sort((a, b) => a - b)
      .map((rowIndex) => pageRowsByIndex.get(rowIndex))
      .filter((row): row is GridRow => Boolean(row))
  ), [pageRowsByIndex, selectedRows])

  const toggleAllVisibleRows = useCallback(() => {
    setSelectedRows((prev) => {
      const next = new Set(prev)
      if (allVisibleRowsSelected) {
        for (const rowIndex of processedRowIndexes) next.delete(rowIndex)
      } else {
        for (const rowIndex of processedRowIndexes) next.add(rowIndex)
      }
      return next
    })
  }, [allVisibleRowsSelected, processedRowIndexes])

  const toggleRowSelection = useCallback((rowIndex: number) => {
    setSelectedRows((prev) => {
      const next = new Set(prev)
      if (next.has(rowIndex)) next.delete(rowIndex)
      else next.add(rowIndex)
      return next
    })
  }, [])

  const toggleSort = useCallback((colName: string, dir?: SortDir) => {
    if (dir) {
      setSortCol(colName)
      setSortDir(dir)
      return
    }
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
  }, [sortCol, sortDir])

  const clearColumnFilter = useCallback((column: string) => {
    setColumnFilters((prev) => {
      const next = { ...prev }
      delete next[column]
      return next
    })
  }, [])

  const clearAllColumnFilters = useCallback(() => {
    setColumnFilters({})
    setFilterPopup(null)
    setFilterDraft(null)
  }, [])

  const openColumnFilter = useCallback((column: string, event: MouseEvent<HTMLButtonElement>) => {
    event.stopPropagation()
    const rect = event.currentTarget.getBoundingClientRect()
    const options = uniqueValuesForColumn(column)
    const active = columnFilters[column]
    const selected = active?.selected
      ? new Set(active.selected)
      : new Set(options.map((option) => option.key))
    setFilterDraft({
      column,
      search: '',
      selected,
      condition: active?.condition ?? '',
    })
    setFilterPopup({
      column,
      left: Math.min(rect.left, window.innerWidth - 312),
      top: Math.min(rect.bottom + 6, window.innerHeight - 420),
    })
  }, [columnFilters, uniqueValuesForColumn])

  const applyFilterDraft = useCallback(() => {
    if (!filterDraft) return
    const options = uniqueValuesForColumn(filterDraft.column)
    const allKeys = options.map((option) => option.key)
    const selected = allKeys.length > 0 && allKeys.every((key) => filterDraft.selected.has(key))
      ? null
      : Array.from(filterDraft.selected)
    const nextFilter: ColumnFilterState = {
      selected,
      condition: filterDraft.condition.trim(),
    }

    setColumnFilters((prev) => {
      if (!isActiveColumnFilter(nextFilter)) {
        const next = { ...prev }
        delete next[filterDraft.column]
        return next
      }
      return { ...prev, [filterDraft.column]: nextFilter }
    })
    setFilterPopup(null)
    setFilterDraft(null)
  }, [filterDraft, uniqueValuesForColumn])

  const copyCell = useCallback(async (value: unknown, cellId: string) => {
    const text = value == null ? '' : String(value)
    try {
      await navigator.clipboard.writeText(text)
      setCopiedCellId(cellId)
      window.setTimeout(() => setCopiedCellId((prev) => (prev === cellId ? null : prev)), 1500)
    } catch {
      // clipboard not available
    }
  }, [])

  const copySelectedRows = useCallback(async () => {
    if (selectedLoadedRows.length === 0) {
      toast.error('Selected rows are not loaded on this page.')
      return
    }
    const lines = [
      dataColumnNames.join('\t'),
      ...selectedLoadedRows.map((row) => dataColumnNames.map((name) => formatTsvCell(row[name])).join('\t')),
    ]
    try {
      await navigator.clipboard.writeText(lines.join('\n'))
      toast.success(`Copied ${selectedLoadedRows.length.toLocaleString()} row${selectedLoadedRows.length === 1 ? '' : 's'} as TSV`)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Clipboard is not available')
    }
  }, [dataColumnNames, selectedLoadedRows, toast])

  const dataColumns = useMemo<ColumnDef<GridRow>[]>(() => {
    const defs: ColumnDef<GridRow>[] = (dataset?.columns ?? []).map((col, colIndex) => ({
      id: col.name,
      accessorKey: col.name,
      header: () => (
        <ColumnHeader
          column={col}
          columnIndex={colIndex}
          active={activeColumnName === col.name}
          sorted={sortCol === col.name ? sortDir : null}
          filtered={isActiveColumnFilter(columnFilters[col.name])}
          onInspect={() => setActiveColumn(activeColumnName === col.name ? null : col.name)}
          onSort={() => toggleSort(col.name)}
          onFilter={(event) => openColumnFilter(col.name, event)}
        />
      ),
      cell: ({ getValue, row, column }) => {
        const rowIndex = row.original.__rowIndex
        const cellId = `${rowIndex}::${column.id}`
        return (
          <MemoGridCell
            value={getValue()}
            cellId={cellId}
            columnId={column.id}
            copied={copiedCellIdRef.current === cellId}
            selected={selectedCellIdRef.current === cellId}
            onSelect={() => { setSelectedCellId(cellId); tableContainerRef.current?.focus() }}
            onCopy={() => copyCell(getValue(), cellId)}
          />
        )
      },
    }))
    const pinned = defs.findIndex((col) => col.id === pinnedColumn)
    if (pinned > 0) defs.unshift(...defs.splice(pinned, 1))
    return defs
  }, [
    activeColumnName,
    columnFilters,
    copyCell,
    dataset?.columns,
    openColumnFilter,
    pinnedColumn,
    setActiveColumn,
    sortCol,
    sortDir,
    toggleSort,
  ])

  const rowNumCol = useMemo<ColumnDef<GridRow>>(() => ({
    id: '__rownum',
    header: () => (
      <div className="flex h-full items-center justify-center px-1">
        <button
          type="button"
          className="inline-flex h-7 w-7 items-center justify-center rounded text-gray-500 hover:bg-surface-overlay hover:text-gray-300"
          onClick={toggleAllVisibleRows}
          aria-label={allVisibleRowsSelected ? 'Clear row selection' : 'Select visible rows'}
          title={allVisibleRowsSelected ? 'Clear row selection' : 'Select visible rows'}
        >
          {allVisibleRowsSelected ? <CheckSquare size={14} aria-hidden /> : someVisibleRowsSelected ? <MinusSquare size={14} aria-hidden /> : <Square size={14} aria-hidden />}
        </button>
      </div>
    ),
    cell: ({ row }) => {
      const rowIndex = row.original.__rowIndex
      return (
        <MemoSelectableRowHeaderCell
          rowIndex={rowIndex}
          selected={selectedRows.has(rowIndex)}
          onToggle={toggleRowSelection}
        />
      )
    },
  }), [allVisibleRowsSelected, selectedRows, someVisibleRowsSelected, toggleAllVisibleRows, toggleRowSelection])

  const columns = useMemo(() => [rowNumCol, ...dataColumns], [rowNumCol, dataColumns])

  const table = useReactTable({
    data: processedRows,
    columns,
    getCoreRowModel: getCoreRowModel(),
    getRowId: (row) => String(row.__rowIndex),
  })

  const tableRows = table.getRowModel().rows

  const activeRowIndices = useMemo(() => {
    const indices = new Set<number>()
    const addFromCellId = (cellId: string | null) => {
      if (!cellId) return
      const ri = Number(cellId.split('::')[0])
      if (!Number.isNaN(ri)) indices.add(ri)
    }
    addFromCellId(selectedCellId)
    addFromCellId(copiedCellId)
    return indices
  }, [selectedCellId, copiedCellId])

  const rowVirtualizer = useVirtualizer({
    count: tableRows.length,
    getScrollElement: () => tableContainerRef.current,
    estimateSize: () => dense ? 22 : 28,
    scrollPaddingStart: 52,
    overscan: 5,
  })
  useEffect(() => { rowVirtualizer.measure() }, [dense, rowVirtualizer])

  function openCellDetail(cellId: string) {
    const [rowId, column] = cellId.split('::')
    const row = table.getRowModel().rowsById[rowId]
    if (!row || !dataColumnNames.includes(column)) return
    const value: unknown = row.getValue(column)
    let text = value == null ? 'null' : typeof value === 'object' ? JSON.stringify(value, null, 2) : String(value)
    if (typeof value === 'string' && dataset?.columns.find((col) => col.name === column)?.type === 'json') {
      try { text = JSON.stringify(JSON.parse(value), null, 2) } catch { /* show raw value */ }
    }
    setCellDetail({ column, text })
  }

  const virtualItems = rowVirtualizer.getVirtualItems()
  const totalVirtualHeight = rowVirtualizer.getTotalSize()
  const paddingTop = virtualItems.length > 0 ? virtualItems[0].start : 0
  const paddingBottom = virtualItems.length > 0 ? totalVirtualHeight - virtualItems[virtualItems.length - 1].end : 0

  // Column virtualizer — only render horizontally-visible data columns.
  // This is the primary performance fix for wide datasets: instead of rendering
  // 50+ cells per row we only render the ~7-8 that fit in the viewport.
  const pinCount = pinnedColumn && dataColumns[0]?.id === pinnedColumn ? 1 : 0
  const pinnedWidth = pinCount * DATA_COLUMN_WIDTH
  const columnVirtualizer = useVirtualizer({
    horizontal: true,
    count: dataColumns.length - pinCount,
    getScrollElement: () => tableContainerRef.current,
    estimateSize: () => DATA_COLUMN_WIDTH,
    scrollPaddingStart: ROW_HEADER_WIDTH + pinnedWidth,
    scrollMargin: ROW_HEADER_WIDTH + pinnedWidth,
    overscan: 3,
  })
  const virtualColumnItems = columnVirtualizer.getVirtualItems().map((item) => ({
    ...item, index: item.index + pinCount,
    start: item.start - ROW_HEADER_WIDTH - pinnedWidth,
    end: item.end - ROW_HEADER_WIDTH - pinnedWidth,
  }))
  const scrollableWidth = columnVirtualizer.getTotalSize()
  const totalColumnWidth = scrollableWidth + pinnedWidth
  const colPaddingLeft = virtualColumnItems.length > 0 ? virtualColumnItems[0].start : 0
  const colPaddingRight = virtualColumnItems.length > 0
    ? scrollableWidth - virtualColumnItems[virtualColumnItems.length - 1].end
    : scrollableWidth

  const total = streamTotal || (dataset?.rowCount ?? 0)
  const maxOffset = Math.max(0, total - pageSize)
  const showingFrom = total === 0 ? 0 : offset + 1
  const showingTo = total === 0 ? 0 : Math.min(offset + visibleRows.length, total)
  const currentPage = total === 0 ? 0 : Math.floor(offset / pageSize) + 1
  const totalPages = total === 0 ? 0 : Math.ceil(total / pageSize)
  const activeColProfile: ColumnProfile | null = activeColumnName
    ? profile?.columnProfiles.find((c) => c.name === activeColumnName) ?? null
    : null

  const isLive = loading
  const isFiltered = filterQuery.trim().length > 0 || activeColumnFilterCount > 0
  const filterDraftColumn = filterDraft?.column ?? null
  const filterDraftSearch = useDeferredValue(filterDraft?.search ?? '')
  const openFilterOptions = useMemo(
    () => filterDraftColumn ? uniqueValuesForColumn(filterDraftColumn) : [],
    [filterDraftColumn, uniqueValuesForColumn],
  )
  const filteredDraftOptions = useMemo(() => {
    const query = filterDraftSearch.trim().toLowerCase()
    if (!query) return openFilterOptions
    return openFilterOptions.filter((option) => option.label.toLowerCase().includes(query))
  }, [filterDraftSearch, openFilterOptions])

  return (
    <div className="flex h-full overflow-hidden">
      <div className="relative flex flex-1 flex-col overflow-hidden">
        <div className="flex flex-none items-center gap-3 border-b border-surface-border bg-surface-raised/45 px-4 py-2.5">
          <div className={`min-w-0 flex-1 items-center gap-3 ${compact ? 'hidden' : 'flex'}`}>
            <span className="flex h-8 w-8 flex-shrink-0 items-center justify-center rounded-md border border-surface-border bg-surface text-brand">
              <TableProperties size={16} aria-hidden />
            </span>
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <p className="truncate text-sm font-semibold text-gray-100">{dataset?.name ?? 'Dataset'}</p>
                {isLive && <span className="live-dot" aria-hidden />}
              </div>
              <p className="text-xs text-gray-400">
                {total.toLocaleString()} rows / {(dataset?.columns.length ?? 0).toLocaleString()} columns
                {loading && visibleRows.length > 0 && (
                  <span className="ml-1 text-brand/70">/ {visibleRows.length.toLocaleString()} loaded</span>
                )}
                {isFiltered && !loading && (
                  <span className="ml-1 text-brand/70">/ {processedRows.length.toLocaleString()} matching</span>
                )}
              </p>
            </div>
          </div>

          <div className={`relative flex-shrink-0 items-center ${compact ? 'flex' : 'hidden md:flex'}`}>
            <Search size={12} className="pointer-events-none absolute left-2.5 text-gray-500" aria-hidden />
            <input
              ref={filterInputRef}
              className="field-input h-7 w-40 py-0 pl-7 pr-6 text-xs"
              placeholder="Search loaded rows..."
              value={filterQuery}
              onChange={(event) => setFilterQuery(event.target.value)}
              aria-label="Filter rows on current page"
            />
            {filterQuery && (
              <button className="icon-btn absolute right-0.5 h-6 w-6" onClick={() => setFilterQuery('')} aria-label="Clear filter">
                <X size={10} aria-hidden />
              </button>
            )}
          </div>

          <div className={`min-w-0 flex-shrink items-center gap-2 text-xs text-gray-400 ${compact ? 'flex flex-1' : 'hidden lg:flex'}`}>
            {sortCol && (
              <span className="inline-flex items-center gap-1 rounded-md border border-brand/20 bg-brand/10 px-2 py-0.5 text-brand">
                {sortDir === 'asc' ? <ArrowUp size={10} aria-hidden /> : <ArrowDown size={10} aria-hidden />}
                <span className="max-w-[80px] truncate font-mono">{sortCol}</span>
                <button className="ml-0.5 opacity-60 hover:opacity-100" onClick={() => { setSortCol(null); setSortDir('asc') }} aria-label="Clear sort">
                  <X size={10} aria-hidden />
                </button>
              </span>
            )}
            {activeColumnFilterCount > 0 && (
              <span className="inline-flex items-center gap-1 rounded-md border border-info/20 bg-info/10 px-2 py-0.5 text-info">
                <ListFilter size={10} aria-hidden />
                {activeColumnFilterCount} filter{activeColumnFilterCount === 1 ? '' : 's'}
                <button className="ml-0.5 opacity-60 hover:opacity-100" onClick={clearAllColumnFilters} aria-label="Clear all column filters">
                  <X size={10} aria-hidden />
                </button>
              </span>
            )}
            {selectedRows.size > 0 && (
              <button
                className="inline-flex items-center gap-1 rounded-md border border-brand/20 bg-brand/10 px-2.5 py-0.5 text-brand hover:bg-brand/15"
                onClick={copySelectedRows}
                title="Copy selected loaded rows as TSV"
              >
                <Copy size={10} aria-hidden />
                {selectedRows.size.toLocaleString()} row{selectedRows.size === 1 ? '' : 's'}
              </button>
            )}
            {selectedCellId && (
              <button type="button" className="btn-ghost flex-none whitespace-nowrap px-2 py-0.5 text-xs" title="View full value (Enter)" onClick={() => openCellDetail(selectedCellId)}>
                View cell
              </button>
            )}
            {activeColumnName && dataColumnNames.includes(activeColumnName) && (
              <button type="button" aria-pressed={activeColumnName === pinnedColumn} className="btn-ghost flex-none whitespace-nowrap px-2 py-0.5 text-xs"
                onClick={() => setPinnedColumn(activeColumnName === pinnedColumn ? null : activeColumnName)}>
                {activeColumnName === pinnedColumn ? 'Unpin column' : 'Pin column'}
              </button>
            )}
            <button type="button" aria-pressed={dense} className="btn-ghost ml-auto flex-none whitespace-nowrap px-2 py-0.5 text-xs" onClick={changeDensity}>
              Compact rows
            </button>
            {onMakeSteps && (sortCol || activeColumnFilterCount > 0) && (
              <button
                type="button"
                className="inline-flex flex-none items-center gap-1 rounded-md border border-brand/40 bg-brand/15 px-2.5 py-0.5 text-brand hover:bg-brand/25"
                title="Add steps that apply this filter and sort on every run"
                onClick={async () => {
                  const steps = gridToSteps(Object.fromEntries(Object.entries(columnFilters).filter(([, f]) => isActiveColumnFilter(f))), sortCol, sortDir)
                  await onMakeSteps(steps)
                  clearAllColumnFilters()
                  setSortCol(null)
                  setSortDir('asc')
                }}
              >
                <Plus size={10} aria-hidden /> Make this a step
              </button>
            )}
            {!sortCol && activeColumnFilterCount === 0 && selectedRows.size === 0 && !selectedCellId && (
              <span className="truncate text-gray-400">Filter and sort apply to the loaded rows</span>
            )}
          </div>
        </div>

        <Dialog open={cellDetail !== null} onClose={() => setCellDetail(null)} title={cellDetail?.column ?? 'Cell value'} className="w-full max-w-2xl p-4">
          <pre tabIndex={0} className="max-h-[60vh] overflow-auto whitespace-pre-wrap break-all rounded border border-surface-border bg-surface p-3 text-xs text-gray-200">{cellDetail?.text}</pre>
          <button type="button" className="btn-ghost mt-2" onClick={() => setCellDetail(null)}>Close</button>
        </Dialog>
        {filterPopup && filterDraft && (
          <FilterPopout
            state={filterPopup}
            draft={filterDraft}
            options={filteredDraftOptions}
            totalOptionCount={openFilterOptions.length}
            sortDir={sortCol === filterDraft.column ? sortDir : null}
            onDraftChange={setFilterDraft}
            onSort={(dir) => toggleSort(filterDraft.column, dir)}
            onApply={applyFilterDraft}
            onClear={() => {
              clearColumnFilter(filterDraft.column)
              setFilterPopup(null)
              setFilterDraft(null)
            }}
            onClose={() => {
              setFilterPopup(null)
              setFilterDraft(null)
            }}
          />
        )}

        {rowFetchError && (
          <div role="alert" className="flex items-center gap-2 border-b border-red-500/30 bg-red-950/40 px-4 py-2.5 text-xs text-red-400">
            <span className="font-semibold">Failed to load rows:</span>
            <span>{rowFetchError}</span>
          </div>
        )}

        {loading && visibleRows.length === 0 && (
          <div className="flex-1 overflow-hidden p-0">
            <table className="w-max min-w-full table-fixed border-collapse">
              <thead className="sticky top-0 z-10 bg-surface-raised shadow-sm shadow-black/20">
                <tr className="border-b border-surface-border">
                  <th className="sticky left-0 z-30 border-r border-surface-border/40 bg-surface-raised px-2 py-2.5" style={{ width: ROW_HEADER_WIDTH, minWidth: ROW_HEADER_WIDTH }} />
                  {(dataset?.columns ?? Array.from({ length: 5 })).map((_, index) => (
                    <th key={index} className="border-r border-surface-border/40 px-2 py-2.5" style={{ width: DATA_COLUMN_WIDTH, minWidth: DATA_COLUMN_WIDTH }}>
                      <div className="skeleton h-3 w-20 rounded" />
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {Array.from({ length: 12 }).map((_, rowIndex) => (
                  <tr key={rowIndex} className={`border-b border-surface-border/20 ${rowIndex % 2 === 0 ? '' : 'bg-surface-raised/25'}`}>
                    <td className="sticky left-0 z-10 border-r border-surface-border/20 bg-surface-raised px-2 py-2" style={{ width: ROW_HEADER_WIDTH, minWidth: ROW_HEADER_WIDTH }}>
                      <div className="skeleton ml-auto h-3 w-6 rounded" />
                    </td>
                    {(dataset?.columns ?? Array.from({ length: 5 })).map((_, colIndex) => (
                      <td key={colIndex} className="border-r border-surface-border/20 px-2 py-2" style={{ width: DATA_COLUMN_WIDTH, minWidth: DATA_COLUMN_WIDTH }}>
                        <div className="skeleton h-3 rounded" style={{ width: `${55 + ((rowIndex * 3 + colIndex * 7) % 35)}%` }} />
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}

        {!loading && visibleRows.length === 0 && (
          <div className="flex h-full flex-col items-center justify-center text-sm">
            <Columns3 size={30} className="mb-3 text-gray-500" aria-hidden />
            <p className="font-medium text-gray-400">No rows to display</p>
            <p className="mt-1 text-xs text-gray-500">
              {dataset ? 'Choose an earlier step or another input with rows.' : 'Waiting for dataset details…'}
            </p>
          </div>
        )}

        {!loading && visibleRows.length > 0 && processedRows.length === 0 && (
          <div className="flex h-full flex-col items-center justify-center text-sm">
            <Search size={28} className="mb-3 text-gray-500" aria-hidden />
            <p className="font-medium text-gray-400">No rows match the current filters</p>
            <button className="mt-2 text-xs text-brand hover:underline" onClick={() => { setFilterQuery(''); clearAllColumnFilters() }}>
              Clear filters
            </button>
          </div>
        )}

        {visibleRows.length > 0 && processedRows.length > 0 && (
          <div
            ref={tableContainerRef}
            tabIndex={0}
            aria-label="Data table. Use arrow keys to select a cell and Enter to view its value."
            className={`scan-overlay flex-1 overflow-auto bg-surface focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-brand${isLive ? ' is-live' : ''}${dense ? ' grid-dense' : ''}`}
            onKeyDown={(event) => {
              if (event.target !== event.currentTarget) return
              if (event.key === 'PageDown') {
                event.preventDefault()
                setOffset((current) => Math.min(maxOffset, current + pageSize))
                return
              }
              if (event.key === 'PageUp') {
                event.preventDefault()
                setOffset((current) => Math.max(0, current - pageSize))
                return
              }
              if (!selectedCellId) {
                if (['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(event.key) && tableRows.length && dataColumns.length) {
                  event.preventDefault()
                  setSelectedCellId(`${tableRows[0].id}::${dataColumns[0].id}`)
                  rowVirtualizer.scrollToIndex(0)
                  if (!pinCount) columnVirtualizer.scrollToIndex(0)
                }
                return
              }
              if (event.key === 'Enter') {
                event.preventDefault()
                openCellDetail(selectedCellId)
                return
              }
              const [rowId, colId] = selectedCellId.split('::')
              const colIds = dataColumns.map((column) => String(column.id))
              const rows = table.getRowModel().rows
              const rowIds = rows.map((row) => row.id)
              const rowIdx = rowIds.indexOf(rowId)
              const colIdx = colIds.indexOf(colId)
              if (event.key === 'Escape') {
                event.preventDefault()
                setSelectedCellId(null)
                return
              }
              if ((event.ctrlKey || event.metaKey) && event.key === 'c') {
                const row = rows[rowIdx]
                if (row) {
                  event.preventDefault()
                  void copyCell(row.getValue(colId), selectedCellId)
                }
                return
              }
              if (!['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(event.key) || rowIdx < 0 || colIdx < 0) return
              event.preventDefault()
              let nextRow = rowIdx
              let nextCol = colIdx
              if (event.key === 'ArrowDown') nextRow = Math.min(rowIdx + 1, rowIds.length - 1)
              else if (event.key === 'ArrowUp') nextRow = Math.max(rowIdx - 1, 0)
              else if (event.key === 'ArrowRight') nextCol = Math.min(colIdx + 1, colIds.length - 1)
              else if (event.key === 'ArrowLeft') nextCol = Math.max(colIdx - 1, 0)
              setSelectedCellId(`${rowIds[nextRow]}::${colIds[nextCol]}`)
              rowVirtualizer.scrollToIndex(nextRow, { align: 'auto' })
              if (nextCol >= pinCount) columnVirtualizer.scrollToIndex(nextCol - pinCount, { align: 'auto' })
            }}
          >
            <table
              className="table-fixed border-collapse"
              style={{ width: ROW_HEADER_WIDTH + totalColumnWidth, minWidth: '100%' }}
            >
              <thead className="sticky top-0 z-10 bg-surface-raised shadow-sm shadow-black/20">
                {table.getHeaderGroups().map((headerGroup) => {
                  const rowHdr = headerGroup.headers[0]
                  const dataHdrs = headerGroup.headers.slice(1)
                  return (
                    <tr key={headerGroup.id} className="border-b border-surface-border">
                      <th
                        className="sticky left-0 z-30 bg-surface-raised border-r border-surface-border/40 align-top transition-colors"
                        style={{ width: ROW_HEADER_WIDTH, minWidth: ROW_HEADER_WIDTH }}
                      >
                        {flexRender(rowHdr.column.columnDef.header, rowHdr.getContext())}
                      </th>
                      {pinCount > 0 && (
                        <th className="sticky z-20 border-r border-surface-border bg-surface-raised align-top"
                          style={{ left: ROW_HEADER_WIDTH, width: DATA_COLUMN_WIDTH, minWidth: DATA_COLUMN_WIDTH }}>
                          {flexRender(dataHdrs[0].column.columnDef.header, dataHdrs[0].getContext())}
                        </th>
                      )}
                      {colPaddingLeft > 0 && (
                        <th aria-hidden style={{ width: colPaddingLeft, minWidth: colPaddingLeft, padding: 0, border: 'none' }} />
                      )}
                      {virtualColumnItems.map((vc) => {
                        const header = dataHdrs[vc.index]
                        if (!header) return null
                        return (
                          <th
                            key={header.id}
                            className={`border-r border-surface-border/40 align-top transition-colors ${
                              activeColumnName === header.id ? 'col-active-th' : 'bg-surface-raised'
                            }`}
                            style={{ width: DATA_COLUMN_WIDTH, minWidth: DATA_COLUMN_WIDTH }}
                          >
                            {flexRender(header.column.columnDef.header, header.getContext())}
                          </th>
                        )
                      })}
                      {colPaddingRight > 0 && (
                        <th aria-hidden style={{ width: colPaddingRight, minWidth: colPaddingRight, padding: 0, border: 'none' }} />
                      )}
                    </tr>
                  )
                })}
              </thead>
              <tbody>
                {paddingTop > 0 && (
                  <tr aria-hidden><td colSpan={9999} style={{ height: paddingTop }} /></tr>
                )}
                {virtualItems.map((virtualRow) => {
                  const row = tableRows[virtualRow.index]
                  const rowIndex = row.original.__rowIndex
                  return (
                    <MemoVirtualRow
                      key={row.id}
                      row={row}
                      evenIndex={virtualRow.index % 2 === 0}
                      isRowSelected={selectedRows.has(rowIndex)}
                      isRowActive={activeRowIndices.has(rowIndex)}
                      activeColumnName={activeColumnName}
                      pinnedColumn={pinnedColumn}
                      ROW_HEADER_WIDTH={ROW_HEADER_WIDTH}
                      DATA_COLUMN_WIDTH={DATA_COLUMN_WIDTH}
                      virtualColumnItems={virtualColumnItems}
                      colPaddingLeft={colPaddingLeft}
                      colPaddingRight={colPaddingRight}
                    />
                  )
                })}
                {paddingBottom > 0 && (
                  <tr aria-hidden><td colSpan={9999} style={{ height: paddingBottom }} /></tr>
                )}
                {loading && Array.from({ length: 4 }).map((_, index) => (
                  <tr key={`buf-${index}`} className={`border-b border-surface-border/20 ${(visibleRows.length + index) % 2 === 0 ? '' : 'bg-surface-raised/25'}`}>
                    <td className="sticky left-0 z-10 border-r border-surface-border/20 bg-surface-raised/95 px-2 py-2" style={{ width: ROW_HEADER_WIDTH, minWidth: ROW_HEADER_WIDTH }}>
                      <div className="skeleton ml-auto h-3 w-5 rounded" />
                    </td>
                    {(dataset?.columns ?? []).map((_, colIndex) => (
                      <td key={colIndex} className="border-r border-surface-border/20 px-2 py-2" style={{ width: DATA_COLUMN_WIDTH, minWidth: DATA_COLUMN_WIDTH }}>
                        <div className="skeleton h-3 rounded" style={{ width: `${50 + ((index * 5 + colIndex * 9) % 40)}%` }} />
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}

        <div className="flex flex-shrink-0 items-center gap-3 border-t border-surface-border bg-surface-raised/45 px-4 py-2 text-xs text-gray-400">
          <button className="icon-btn h-7 w-7 disabled:opacity-40" disabled={offset === 0 || loading} onClick={() => setOffset(0)} title="First page" aria-label="First page">
            <ChevronsLeft size={14} aria-hidden />
          </button>
          <button className="btn-ghost px-2 py-0.5 disabled:opacity-40" disabled={offset === 0 || loading} onClick={() => setOffset(Math.max(0, offset - pageSize))}>
            <ChevronLeft size={14} aria-hidden />
            Prev
          </button>
          <span className="min-w-0 flex-1 text-center">
            {isFiltered
              ? `${processedRows.length.toLocaleString()} of ${visibleRows.length.toLocaleString()} rows match filters`
              : `Rows ${showingFrom}-${showingTo} of ${total.toLocaleString()}`}
            {totalPages > 1 && !isFiltered && (
              <span className="ml-2 inline-flex items-center gap-1 text-gray-500">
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
            {totalPages === 1 && !isFiltered && <span className="text-gray-500"> / page 1 of 1</span>}
          </span>
          <label className="hidden items-center gap-1 text-gray-500 md:flex">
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
          <button className="btn-ghost px-2 py-0.5 disabled:opacity-40" disabled={offset >= maxOffset || loading} onClick={() => setOffset(Math.min(maxOffset, offset + pageSize))}>
            Next
            <ChevronRight size={14} aria-hidden />
          </button>
          <button className="icon-btn h-7 w-7 disabled:opacity-40" disabled={offset >= maxOffset || loading} onClick={() => setOffset(maxOffset)} title="Last page" aria-label="Last page">
            <ChevronsRight size={14} aria-hidden />
          </button>
          {onExport && <ExportButton onExport={onExport} />}
        </div>
      </div>

      {activeColProfile && (
        <aside className="w-64 flex-shrink-0 border-l border-surface-border bg-surface-raised">
          <ColumnInspector
            profile={activeColProfile}
            issues={profile?.issues.filter((issue) => issue.column === activeColProfile.name)}
            onApplyFix={onApplyFix}
            onClose={() => setActiveColumn(null)}
          />
        </aside>
      )}
    </div>
  )
}
