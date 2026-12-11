import { memo, useCallback, useDeferredValue, useEffect, useMemo, useRef, useState, type MouseEvent } from 'react'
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
  ArrowUpDown,
  Search,
  X,
  Copy,
  Check,
  ListFilter,
  Filter,
  Square,
  CheckSquare,
  MinusSquare,
  Pencil,
  Loader2,
  Download,
} from 'lucide-react'
import { importApi } from '../api/import'
import { useDatasetStore } from '../store/datasetStore'
import { useToast } from '../components/ToastProvider'
import { ColumnInspector } from '../components/ColumnInspector'
import { useIncrementalRows } from '../hooks/useIncrementalRows'
import type { Column, ColumnProfile, ColumnType, Row } from '../types'

const DEFAULT_PAGE_SIZE = 100
const PAGE_SIZE_OPTIONS = [50, 100, 250, 500, 1000] as const
const ROW_HEADER_WIDTH = 76
const DATA_COLUMN_WIDTH = 156
const NULL_KEY = '__REFINERY_NULL__'
const VALUE_LIST_LIMIT = 250

interface Props {
  datasetId: string
  onExport?: (format: 'csv' | 'xlsx' | 'parquet') => void
}

type SortDir = 'asc' | 'desc'

interface ColumnFilterState {
  selected: string[] | null
  condition: string
}

interface CompiledColumnFilter {
  column: string
  selected: Set<string> | null
  condition: string
}

interface FilterDraft {
  column: string
  search: string
  selected: Set<string>
  condition: string
}

interface FilterPopupState {
  column: string
  left: number
  top: number
}

interface EditingCell {
  rowIndex: number
  column: string
  value: string
}

type GridRow = Row & {
  __rowIndex: number
}

// ── MemoVirtualRow ────────────────────────────────────────────────────────────
// A memoised table row that only re-renders when its own data or active-cell
// state changes.  During scroll the vast majority of rows have no active state,
// so they bail out immediately without calling flexRender on every cell.

interface VirtualRowProps {
  row: import('@tanstack/react-table').Row<GridRow>
  evenIndex: boolean
  isRowSelected: boolean
  isRowActive: boolean
  activeColumnName: string | null
  ROW_HEADER_WIDTH: number
  DATA_COLUMN_WIDTH: number
  // Column virtualizer slice — only the columns currently in the horizontal viewport.
  virtualColumnItems: { index: number; start: number; end: number; size: number }[]
  colPaddingLeft: number
  colPaddingRight: number
}

function VirtualRowInner({ row, evenIndex, isRowSelected, activeColumnName, ROW_HEADER_WIDTH, DATA_COLUMN_WIDTH, virtualColumnItems, colPaddingLeft, colPaddingRight }: VirtualRowProps) {
  const allCells = row.getVisibleCells()
  // allCells[0] is always __rownum (sticky); allCells[1..] are data columns.
  const rowHeaderCell = allCells[0]
  const dataCells = allCells.slice(1)
  return (
    <tr className={`border-b border-surface-border/20 hover:bg-surface-raised/40 ${
      isRowSelected ? 'bg-brand/[0.07]' : evenIndex ? '' : 'bg-surface-raised/25'
    }`}>
      <td
        className="sticky left-0 z-10 bg-surface-raised/95 border-r border-surface-border/20 align-top"
        style={{ width: ROW_HEADER_WIDTH, minWidth: ROW_HEADER_WIDTH }}
      >
        {flexRender(rowHeaderCell.column.columnDef.cell, rowHeaderCell.getContext())}
      </td>
      {colPaddingLeft > 0 && (
        <td aria-hidden style={{ width: colPaddingLeft, minWidth: colPaddingLeft, padding: 0, border: 'none' }} />
      )}
      {virtualColumnItems.map((vc) => {
        const cell = dataCells[vc.index]
        if (!cell) return null
        return (
          <td
            key={cell.id}
            className={`border-r border-surface-border/20 align-top ${
              cell.column.id === activeColumnName ? 'col-active-td' : ''
            }`}
            style={{ width: DATA_COLUMN_WIDTH, minWidth: DATA_COLUMN_WIDTH }}
          >
            {flexRender(cell.column.columnDef.cell, cell.getContext())}
          </td>
        )
      })}
      {colPaddingRight > 0 && (
        <td aria-hidden style={{ width: colPaddingRight, minWidth: colPaddingRight, padding: 0, border: 'none' }} />
      )}
    </tr>
  )
}

// Memo comparator: bail out when the row data and column viewport are unchanged.
// colPaddingLeft + virtualColumnItems.length + colPaddingRight uniquely identifies
// the horizontal slice, so we avoid an O(n) deep-compare of virtualColumnItems.
const MemoVirtualRow = memo(VirtualRowInner, (prev, next) => (
  prev.row === next.row &&
  prev.isRowSelected === next.isRowSelected &&
  prev.isRowActive === next.isRowActive &&
  prev.activeColumnName === next.activeColumnName &&
  prev.evenIndex === next.evenIndex &&
  prev.colPaddingLeft === next.colPaddingLeft &&
  prev.colPaddingRight === next.colPaddingRight &&
  prev.virtualColumnItems.length === next.virtualColumnItems.length
))

export function GridView({ datasetId, onExport }: Props) {
  const {
    datasets,
    profiles,
    profileDataset,
    activeColumnName,
    setActiveColumn,
    updateDatasetMetadata,
    loadRows,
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
  const [selectedRows, setSelectedRows] = useState<Set<number>>(() => new Set())
  const [editedRows, setEditedRows] = useState<Record<number, Row>>({})
  const [editingCell, setEditingCell] = useState<EditingCell | null>(null)
  const [savingCells, setSavingCells] = useState<Set<string>>(() => new Set())
  const [editError, setEditError] = useState<string | null>(null)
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
  const editingCellRef = useRef(editingCell)
  editingCellRef.current = editingCell
  const savingCellsRef = useRef(savingCells)
  savingCellsRef.current = savingCells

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
    setSelectedRows(new Set())
    setEditedRows({})
    setEditingCell(null)
    setEditError(null)
  }, [datasetId, setActiveColumn])

  useEffect(() => {
    setSelectedCellId(null)
    setSelectedRows(new Set())
    setFilterPopup(null)
    setFilterDraft(null)
    setEditingCell(null)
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
        ...(editedRows[rowIndex] ?? {}),
        __rowIndex: rowIndex,
      }
    })
  }, [visibleRows, offset, editedRows])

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

  const beginEdit = useCallback((rowIndex: number, column: string, value: unknown) => {
    setSelectedCellId(`${rowIndex}::${column}`)
    setEditingCell({ rowIndex, column, value: value == null ? '' : String(value) })
    setEditError(null)
  }, [])

  const commitEdit = useCallback(async () => {
    if (!editingCell) return
    const { rowIndex, column, value } = editingCell
    const cellId = `${rowIndex}::${column}`
    const rowBefore = pageRowsByIndex.get(rowIndex)
    const previousValue = rowBefore?.[column]
    const columnType = dataset?.columns.find((col) => col.name === column)?.type ?? 'string'
    const nextValue = parseEditedValue(value, columnType)

    if (sameCellValue(previousValue, nextValue)) {
      setEditingCell(null)
      return
    }

    setEditingCell(null)
    setSavingCells((prev) => new Set(prev).add(cellId))
    setEditedRows((prev) => ({
      ...prev,
      [rowIndex]: {
        ...(prev[rowIndex] ?? {}),
        [column]: nextValue,
      },
    }))

    try {
      const response = await importApi.updateCell(datasetId, rowIndex, column, nextValue)
      updateDatasetMetadata(response.dataset)
      setEditedRows((prev) => ({
        ...prev,
        [rowIndex]: response.row,
      }))
      setEditError(null)
      void loadRows(datasetId, offset)
    } catch (error) {
      setEditedRows((prev) => ({
        ...prev,
        [rowIndex]: {
          ...(prev[rowIndex] ?? {}),
          [column]: previousValue,
        },
      }))
      const msg = error instanceof Error ? error.message : String(error)
      setEditError(msg)
      toast.error(`Failed to save cell: ${msg}`)
    } finally {
      setSavingCells((prev) => {
        const next = new Set(prev)
        next.delete(cellId)
        return next
      })
    }
  }, [dataset?.columns, datasetId, editingCell, loadRows, offset, pageRowsByIndex, updateDatasetMetadata])

  const cancelEdit = useCallback(() => {
    setEditingCell(null)
  }, [])

  const dataColumns = useMemo<ColumnDef<GridRow>[]>(() => {
    return (dataset?.columns ?? []).map((col, colIndex) => ({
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
        const ec = editingCellRef.current
        return (
          <MemoEditableGridCell
            value={getValue()}
            cellId={cellId}
            rowIndex={rowIndex}
            columnId={column.id}
            copied={copiedCellIdRef.current === cellId}
            selected={selectedCellIdRef.current === cellId}
            editing={ec?.rowIndex === rowIndex && ec.column === column.id ? ec.value : null}
            saving={savingCellsRef.current.has(cellId)}
            onSelect={() => { setSelectedCellId(cellId); tableContainerRef.current?.focus() }}
            onCopy={() => copyCell(getValue(), cellId)}
            onEdit={() => beginEdit(rowIndex, column.id, getValue())}
            onEditValue={(nextValue) => setEditingCell((prev) => prev && prev.rowIndex === rowIndex && prev.column === column.id ? { ...prev, value: nextValue } : prev)}
            onCommit={commitEdit}
            onCancel={cancelEdit}
          />
        )
      },
    }))
  }, [
    activeColumnName,
    beginEdit,
    cancelEdit,
    columnFilters,
    commitEdit,
    copyCell,
    dataset?.columns,
    openColumnFilter,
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
          className="inline-flex h-7 w-7 items-center justify-center rounded text-gray-600 hover:bg-surface-overlay hover:text-gray-300"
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
    if (editingCell) indices.add(editingCell.rowIndex)
    for (const cellId of savingCells) addFromCellId(cellId)
    return indices
  }, [selectedCellId, copiedCellId, editingCell, savingCells])

  const rowVirtualizer = useVirtualizer({
    count: tableRows.length,
    getScrollElement: () => tableContainerRef.current,
    estimateSize: () => 28,
    overscan: 5,
  })

  const virtualItems = rowVirtualizer.getVirtualItems()
  const totalVirtualHeight = rowVirtualizer.getTotalSize()
  const paddingTop = virtualItems.length > 0 ? virtualItems[0].start : 0
  const paddingBottom = virtualItems.length > 0 ? totalVirtualHeight - virtualItems[virtualItems.length - 1].end : 0

  // Column virtualizer — only render horizontally-visible data columns.
  // This is the primary performance fix for wide datasets: instead of rendering
  // 50+ cells per row we only render the ~7-8 that fit in the viewport.
  const columnVirtualizer = useVirtualizer({
    horizontal: true,
    count: dataColumns.length,
    getScrollElement: () => tableContainerRef.current,
    estimateSize: () => DATA_COLUMN_WIDTH,
    overscan: 3,
  })
  const virtualColumnItems = columnVirtualizer.getVirtualItems()
  const totalColumnWidth = columnVirtualizer.getTotalSize()
  const colPaddingLeft = virtualColumnItems.length > 0 ? virtualColumnItems[0].start : 0
  const colPaddingRight = virtualColumnItems.length > 0
    ? totalColumnWidth - virtualColumnItems[virtualColumnItems.length - 1].end
    : totalColumnWidth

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
          <div className="flex min-w-0 flex-1 items-center gap-3">
            <span className="flex h-8 w-8 flex-shrink-0 items-center justify-center rounded-md border border-surface-border bg-surface text-brand">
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
                  <span className="ml-1 text-brand/70">/ {visibleRows.length.toLocaleString()} loaded</span>
                )}
                {isFiltered && !loading && (
                  <span className="ml-1 text-brand/70">/ {processedRows.length.toLocaleString()} matching</span>
                )}
              </p>
            </div>
          </div>

          <div className="relative hidden flex-shrink-0 items-center md:flex">
            <Search size={12} className="pointer-events-none absolute left-2.5 text-gray-600" aria-hidden />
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

          <div className="hidden flex-shrink-0 items-center gap-2 text-xs text-gray-600 lg:flex">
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
              <span className="rounded-md border border-info/20 bg-info/10 px-2.5 py-0.5 font-mono text-info">
                {selectedCellId.split('::')[1]}
              </span>
            )}
            {editError && (
              <span className="max-w-[220px] truncate rounded-md border border-danger/30 bg-danger/10 px-2.5 py-0.5 text-danger" title={editError}>
                Edit failed
              </span>
            )}
            {!sortCol && activeColumnFilterCount === 0 && selectedRows.size === 0 && !selectedCellId && (
              <span className="text-gray-600">Use header filters or double-click a cell to edit</span>
            )}
          </div>
        </div>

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
            <Columns3 size={30} className="mb-3 text-gray-600" aria-hidden />
            <p className="font-medium text-gray-400">No rows to display</p>
            <p className="mt-1 text-xs text-gray-600">
              {dataset ? `${dataset.columns.length} columns were detected.` : 'Dataset metadata is still loading.'}
            </p>
          </div>
        )}

        {!loading && visibleRows.length > 0 && processedRows.length === 0 && (
          <div className="flex h-full flex-col items-center justify-center text-sm">
            <Search size={28} className="mb-3 text-gray-600" aria-hidden />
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
            className={`scan-overlay flex-1 overflow-auto bg-surface focus:outline-none${isLive ? ' is-live' : ''}`}
            onKeyDown={(event) => {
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
              if (!selectedCellId || editingCell) return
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
              if (event.key === 'Enter' || event.key === 'F2') {
                const row = rows[rowIdx]
                if (row && colIdx >= 0) {
                  event.preventDefault()
                  beginEdit(Number(row.id), colId, row.getValue(colId))
                }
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
              <span className="ml-2 inline-flex items-center gap-1 text-gray-600">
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
            {totalPages === 1 && !isFiltered && <span className="text-gray-600"> / page 1 of 1</span>}
          </span>
          <label className="hidden items-center gap-1 text-gray-600 md:flex">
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
          <ColumnInspector profile={activeColProfile} onClose={() => setActiveColumn(null)} />
        </aside>
      )}
    </div>
  )
}

interface ColumnHeaderProps {
  column: Column
  columnIndex: number
  active: boolean
  sorted: SortDir | null
  filtered: boolean
  onInspect: () => void
  onSort: () => void
  onFilter: (event: MouseEvent<HTMLButtonElement>) => void
}

function ColumnHeader({ column, columnIndex, active, sorted, filtered, onInspect, onSort, onFilter }: ColumnHeaderProps) {
  return (
    <div className="w-full overflow-hidden">
      <div className="border-b border-surface-border/40 bg-surface/55 px-2 py-0.5 text-center font-mono text-2xs font-semibold text-gray-600">
        {columnLabel(columnIndex)}
      </div>
      <div className="flex w-full items-center">
        <button
          className={`flex min-w-0 flex-1 items-center gap-1.5 px-2 py-1.5 text-left transition-colors hover:text-brand ${active ? 'text-brand' : 'text-gray-200'}`}
          onClick={onInspect}
          title={`Inspect ${column.name}`}
        >
          <TypeIcon type={column.type} />
          <span className="truncate font-mono text-xs">{column.name}</span>
        </button>
        <button
          className={`mx-0.5 inline-flex h-6 w-6 flex-shrink-0 items-center justify-center rounded transition-colors ${
            sorted ? 'bg-brand/10 text-brand' : 'text-gray-700 hover:bg-surface-overlay hover:text-gray-400'
          }`}
          onClick={(event) => { event.stopPropagation(); onSort() }}
          title={sorted ? sorted === 'asc' ? 'Sorted A-Z, click for Z-A' : 'Sorted Z-A, click to clear' : `Sort by ${column.name}`}
          aria-label={`Sort by ${column.name}`}
        >
          {sorted ? sorted === 'asc' ? <ArrowUp size={11} aria-hidden /> : <ArrowDown size={11} aria-hidden /> : <ArrowUpDown size={11} aria-hidden className="opacity-35" />}
        </button>
        <button
          data-filter-trigger="true"
          className={`mr-1 inline-flex h-6 w-6 flex-shrink-0 items-center justify-center rounded transition-colors ${
            filtered ? 'bg-info/15 text-info' : 'text-gray-700 hover:bg-surface-overlay hover:text-gray-400'
          }`}
          onClick={onFilter}
          title={`Filter ${column.name}`}
          aria-label={`Filter ${column.name}`}
        >
          <Filter size={11} aria-hidden />
        </button>
      </div>
    </div>
  )
}

interface FilterPopoutProps {
  state: FilterPopupState
  draft: FilterDraft
  options: Array<{ key: string; label: string; count: number }>
  totalOptionCount: number
  sortDir: SortDir | null
  onDraftChange: (draft: FilterDraft) => void
  onSort: (dir: SortDir) => void
  onApply: () => void
  onClear: () => void
  onClose: () => void
}

function ExportButton({ onExport }: { onExport: (format: 'csv' | 'xlsx' | 'parquet') => void }) {
  const [open, setOpen] = useState(false)
  return (
    <div
      className="relative"
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setOpen(false)
      }}
    >
      <button
        className="icon-btn h-7 w-7"
        title="Export dataset"
        aria-label="Export dataset"
        onClick={() => setOpen((o) => !o)}
      >
        <Download size={14} aria-hidden />
      </button>
      {open && (
        <div className="menu absolute right-0 top-full mt-1 min-w-32 z-20">
          {(['csv', 'xlsx', 'parquet'] as const).map((fmt) => (
            <button
              key={fmt}
              className="menu-item"
              onClick={() => { setOpen(false); onExport(fmt) }}
            >
              {fmt.toUpperCase()}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}

function FilterPopout({ state, draft, options, totalOptionCount, sortDir, onDraftChange, onSort, onApply, onClear, onClose }: FilterPopoutProps) {
  const visibleOptions = options.slice(0, VALUE_LIST_LIMIT)
  const visibleKeys = visibleOptions.map((option) => option.key)
  const visibleSelectedCount = visibleKeys.filter((key) => draft.selected.has(key)).length
  const allVisibleSelected = visibleKeys.length > 0 && visibleSelectedCount === visibleKeys.length
  const someVisibleSelected = visibleSelectedCount > 0 && !allVisibleSelected

  const setSelected = (selected: Set<string>) => onDraftChange({ ...draft, selected })
  const toggleVisible = () => {
    const next = new Set(draft.selected)
    if (allVisibleSelected) {
      for (const key of visibleKeys) next.delete(key)
    } else {
      for (const key of visibleKeys) next.add(key)
    }
    setSelected(next)
  }

  return (
    <div
      data-filter-popout="true"
      className="fixed z-50 w-[300px] overflow-hidden rounded-lg border border-surface-border bg-surface-raised shadow-2xl shadow-black/50"
      style={{ left: state.left, top: state.top }}
    >
      <div className="flex items-center justify-between border-b border-surface-border px-3 py-2">
        <div className="min-w-0">
          <p className="truncate font-mono text-xs font-semibold text-gray-200">{state.column}</p>
          <p className="text-2xs text-gray-600">{draft.selected.size.toLocaleString()} selected</p>
        </div>
        <button className="icon-btn h-6 w-6" onClick={onClose} aria-label="Close filter">
          <X size={12} aria-hidden />
        </button>
      </div>

      <div className="border-b border-surface-border/60 p-2">
        <button className="menu-item rounded-md" onClick={() => onSort('asc')}>
          <ArrowUp size={12} aria-hidden />
          Sort ascending
          {sortDir === 'asc' && <Check size={12} className="ml-auto text-brand" aria-hidden />}
        </button>
        <button className="menu-item rounded-md" onClick={() => onSort('desc')}>
          <ArrowDown size={12} aria-hidden />
          Sort descending
          {sortDir === 'desc' && <Check size={12} className="ml-auto text-brand" aria-hidden />}
        </button>
      </div>

      <div className="space-y-2 border-b border-surface-border/60 p-2">
        <label className="block text-2xs font-medium uppercase text-gray-600">Condition</label>
        <input
          className="field-input h-7 py-0 font-mono text-2xs"
          placeholder="contains text, >10, != blank"
          value={draft.condition}
          onChange={(event) => onDraftChange({ ...draft, condition: event.target.value })}
        />
      </div>

      <div className="p-2">
        <div className="relative mb-2">
          <Search size={11} className="pointer-events-none absolute left-2 top-1/2 -translate-y-1/2 text-gray-600" aria-hidden />
          <input
            className="field-input h-7 py-0 pl-6 pr-2 text-2xs"
            placeholder="Search values..."
            value={draft.search}
            onChange={(event) => onDraftChange({ ...draft, search: event.target.value })}
            autoFocus
          />
        </div>

        <button className="mb-1 flex w-full items-center gap-2 rounded px-1.5 py-1 text-left text-xs text-gray-300 hover:bg-surface-overlay" onClick={toggleVisible}>
          {allVisibleSelected ? <CheckSquare size={13} aria-hidden /> : someVisibleSelected ? <MinusSquare size={13} aria-hidden /> : <Square size={13} aria-hidden />}
          <span className="flex-1">Select all shown</span>
          <span className="text-2xs text-gray-600">{visibleOptions.length.toLocaleString()}</span>
        </button>

        <div className="max-h-52 overflow-y-auto rounded border border-surface-border/50 bg-surface/50 p-1">
          {visibleOptions.length === 0 ? (
            <p className="px-2 py-4 text-center text-xs text-gray-600">No values found</p>
          ) : (
            visibleOptions.map((option) => {
              const selected = draft.selected.has(option.key)
              return (
                <button
                  key={option.key}
                  className="flex w-full items-center gap-2 rounded px-1.5 py-1 text-left text-xs text-gray-300 hover:bg-surface-overlay"
                  onClick={() => {
                    const next = new Set(draft.selected)
                    if (selected) next.delete(option.key)
                    else next.add(option.key)
                    setSelected(next)
                  }}
                >
                  {selected ? <CheckSquare size={13} aria-hidden /> : <Square size={13} aria-hidden />}
                  <span className="min-w-0 flex-1 truncate font-mono">{option.label}</span>
                  <span className="text-2xs tabular-nums text-gray-600">{option.count}</span>
                </button>
              )
            })
          )}
        </div>
        {options.length > VALUE_LIST_LIMIT && (
          <p className="mt-1 text-2xs text-gray-600">{VALUE_LIST_LIMIT.toLocaleString()} of {totalOptionCount.toLocaleString()} values shown</p>
        )}
      </div>

      <div className="flex items-center justify-between border-t border-surface-border bg-surface/70 px-3 py-2">
        <button className="text-xs text-gray-500 hover:text-gray-300" onClick={onClear}>Clear</button>
        <div className="flex items-center gap-2">
          <button className="btn-ghost px-2 py-1 text-xs" onClick={onClose}>Cancel</button>
          <button className="btn-primary px-2.5 py-1 text-xs" onClick={onApply}>Apply</button>
        </div>
      </div>
    </div>
  )
}

interface EditableGridCellProps {
  value: unknown
  cellId: string
  rowIndex: number
  columnId: string
  copied: boolean
  selected: boolean
  editing: string | null
  saving: boolean
  onSelect: () => void
  onCopy: () => void
  onEdit: () => void
  onEditValue: (value: string) => void
  onCommit: () => void
  onCancel: () => void
}

function EditableGridCell({ value, cellId, rowIndex, columnId, copied, selected, editing, saving, onSelect, onCopy, onEdit, onEditValue, onCommit, onCancel }: EditableGridCellProps) {
  const inputRef = useRef<HTMLInputElement>(null)
  const displayValue = value == null ? '' : String(value)

  useEffect(() => {
    if (editing !== null) {
      inputRef.current?.focus()
      inputRef.current?.select()
    }
  }, [editing])

  if (editing !== null) {
    return (
      <div className="min-h-7 bg-brand/10 p-0.5 ring-1 ring-inset ring-brand/70">
        <input
          ref={inputRef}
          className="h-6 w-full rounded border border-brand/50 bg-surface px-1.5 py-0 font-mono text-xs text-gray-100 outline-none"
          value={editing}
          onChange={(event) => onEditValue(event.target.value)}
          onBlur={onCommit}
          onKeyDown={(event) => {
            if (event.key === 'Enter') {
              event.preventDefault()
              onCommit()
            }
            if (event.key === 'Escape') {
              event.preventDefault()
              onCancel()
            }
          }}
          aria-label={`Edit row ${rowIndex + 1}, ${columnId}`}
        />
      </div>
    )
  }

  return (
    <div
      className={`group relative min-h-7 cursor-default px-2 py-1.5 transition-colors ${selected ? 'bg-brand/10 ring-1 ring-inset ring-brand/70' : 'hover:bg-brand/5'}`}
      onClick={onSelect}
      onDoubleClick={onEdit}
      title={displayValue || undefined}
      aria-label={`Cell ${columnId}: ${displayValue || 'null'}`}
      data-cell-id={cellId}
    >
      <span className="block truncate pr-5 font-mono text-xs text-gray-300">
        {value == null ? <span className="italic text-gray-600">null</span> : displayValue}
      </span>
      <span className="absolute right-1 top-1/2 flex -translate-y-1/2 items-center gap-0.5">
        {saving && <Loader2 size={10} className="animate-spin text-brand" aria-hidden />}
        <button
          type="button"
          className={`flex h-5 w-5 items-center justify-center rounded bg-surface-raised/90 transition-opacity ${copied ? 'opacity-100 text-success' : 'opacity-0 text-gray-500 group-hover:opacity-60'}`}
          onClick={(event) => { event.stopPropagation(); onCopy() }}
          aria-label={`Copy ${columnId}`}
        >
          {copied ? <Check size={10} aria-hidden /> : <Copy size={10} aria-hidden />}
        </button>
        <button
          type="button"
          className="flex h-5 w-5 items-center justify-center rounded bg-surface-raised/90 text-gray-500 opacity-0 transition-opacity hover:text-gray-300 group-hover:opacity-60"
          onClick={(event) => { event.stopPropagation(); onEdit() }}
          aria-label={`Edit ${columnId}`}
        >
          <Pencil size={10} aria-hidden />
        </button>
      </span>
    </div>
  )
}

const MemoEditableGridCell = memo(EditableGridCell, (prev, next) => (
  Object.is(prev.value, next.value) &&
  prev.cellId === next.cellId &&
  prev.rowIndex === next.rowIndex &&
  prev.columnId === next.columnId &&
  prev.copied === next.copied &&
  prev.selected === next.selected &&
  prev.editing === next.editing &&
  prev.saving === next.saving
))

interface SelectableRowHeaderCellProps {
  rowIndex: number
  selected: boolean
  onToggle: (rowIndex: number) => void
}

function SelectableRowHeaderCell({ rowIndex, selected, onToggle }: SelectableRowHeaderCellProps) {
  return (
    <div className={`flex min-h-7 items-center gap-1.5 px-1.5 py-1.5 ${selected ? 'text-brand' : 'text-gray-600'}`}>
      <button
        type="button"
        className="inline-flex h-5 w-5 items-center justify-center rounded hover:bg-surface-overlay hover:text-gray-300"
        onClick={() => onToggle(rowIndex)}
        aria-label={selected ? `Deselect row ${rowIndex + 1}` : `Select row ${rowIndex + 1}`}
      >
        {selected ? <CheckSquare size={12} aria-hidden /> : <Square size={12} aria-hidden />}
      </button>
      <span className="min-w-0 flex-1 select-none text-right text-2xs tabular-nums">{rowIndex + 1}</span>
    </div>
  )
}

const MemoSelectableRowHeaderCell = memo(SelectableRowHeaderCell, (prev, next) => (
  prev.rowIndex === next.rowIndex &&
  prev.selected === next.selected
))

function isActiveColumnFilter(filter: ColumnFilterState | undefined) {
  return !!filter && (filter.selected !== null || filter.condition.trim() !== '')
}

function valueKey(value: unknown) {
  return value == null || value === '' ? NULL_KEY : String(value)
}

function valueLabel(key: string) {
  return key === NULL_KEY ? '(Blanks)' : key
}

function matchesCondition(value: unknown, rawCondition: string) {
  const condition = rawCondition.trim()
  if (!condition) return true
  const lowerCondition = condition.toLowerCase()
  const key = valueKey(value)
  const valueString = key === NULL_KEY ? '' : String(value)

  if (lowerCondition === 'blank' || lowerCondition === '=blank') return key === NULL_KEY
  if (lowerCondition === '!=blank' || lowerCondition === '<>blank') return key !== NULL_KEY

  const opMatch = condition.match(/^(>=|<=|!=|<>|=|>|<)(.*)$/)
  if (!opMatch) return valueString.toLowerCase().includes(lowerCondition)

  const [, op, rhsRaw] = opMatch
  const rhs = rhsRaw.trim()
  const lhsNum = Number(valueString)
  const rhsNum = Number(rhs)
  const bothNumeric = valueString !== '' && rhs !== '' && !Number.isNaN(lhsNum) && !Number.isNaN(rhsNum)

  if (bothNumeric) {
    if (op === '>') return lhsNum > rhsNum
    if (op === '<') return lhsNum < rhsNum
    if (op === '>=') return lhsNum >= rhsNum
    if (op === '<=') return lhsNum <= rhsNum
    if (op === '!=' || op === '<>') return lhsNum !== rhsNum
    if (op === '=') return lhsNum === rhsNum
  }

  const cmp = valueString.localeCompare(rhs)
  if (op === '>') return cmp > 0
  if (op === '<') return cmp < 0
  if (op === '>=') return cmp >= 0
  if (op === '<=') return cmp <= 0
  if (op === '!=' || op === '<>') return valueString !== rhs
  if (op === '=') return valueString === rhs
  return true
}

function compareValues(a: unknown, b: unknown, dir: SortDir) {
  if (a == null && b == null) return 0
  if (a == null) return dir === 'asc' ? 1 : -1
  if (b == null) return dir === 'asc' ? -1 : 1
  const n = Number(a)
  const m = Number(b)
  if (!Number.isNaN(n) && !Number.isNaN(m)) return dir === 'asc' ? n - m : m - n
  return dir === 'asc' ? String(a).localeCompare(String(b)) : String(b).localeCompare(String(a))
}

function parseEditedValue(value: string, type: ColumnType) {
  const trimmed = value.trim()
  if (trimmed === '') return null
  if (type === 'integer') {
    const parsed = Number.parseInt(trimmed, 10)
    return Number.isNaN(parsed) ? value : parsed
  }
  if (type === 'float') {
    const parsed = Number.parseFloat(trimmed)
    return Number.isNaN(parsed) ? value : parsed
  }
  if (type === 'boolean') {
    const lower = trimmed.toLowerCase()
    if (['true', 't', 'yes', '1'].includes(lower)) return true
    if (['false', 'f', 'no', '0'].includes(lower)) return false
  }
  return value
}

function formatTsvCell(value: unknown) {
  if (value == null) return ''
  return String(value).replace(/\t/g, ' ').replace(/\r?\n/g, ' ')
}

function sameCellValue(a: unknown, b: unknown) {
  if (a == null && b == null) return true
  return String(a ?? '') === String(b ?? '')
}

function TypeIcon({ type }: { type: string }) {
  const config: Record<string, { label: string; cls: string }> = {
    string:  { label: 'T',  cls: 'text-sky-400' },
    integer: { label: '#',  cls: 'text-violet-400' },
    float:   { label: '~',  cls: 'text-indigo-400' },
    boolean: { label: 'o',  cls: 'text-emerald-400' },
    date:    { label: 'D',  cls: 'text-amber-400' },
    json:    { label: '{}', cls: 'text-orange-400' },
    unknown: { label: '?',  cls: 'text-gray-500' },
  }
  const { label, cls } = config[type] ?? config.unknown
  return <span className={`w-4 flex-shrink-0 text-center text-2xs font-bold leading-none ${cls}`}>{label}</span>
}

function columnLabel(index: number) {
  let label = ''
  let n = index + 1
  while (n > 0) {
    const rem = (n - 1) % 26
    label = String.fromCharCode(65 + rem) + label
    n = Math.floor((n - 1) / 26)
  }
  return label
}
