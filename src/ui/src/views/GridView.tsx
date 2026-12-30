import { Fragment, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { useVirtualizer } from '@tanstack/react-virtual'
import {
  Columns3,
  TableProperties,
  ArrowUp,
  ArrowDown,
  Search,
  X,
  Copy,
  ListFilter,
  Loader2,
  Square,
  CheckSquare,
  MinusSquare,
  Plus,
  Rows3,
  Maximize2,
  Pin,
  PinOff,
} from 'lucide-react'
import { useDatasetStore } from '../store/datasetStore'
import { ColumnInspector } from '../components/ColumnInspector'
import { Dialog } from '../components/Dialog'
import type { ColumnProfile, TransformSpec } from '../types'
import { gridToSteps, type StepDraft } from './grid/toSteps'
import { DATA_COLUMN_WIDTH, ROW_HEADER_WIDTH, columnWidth, lastPageOffset, type GridCellAddress, type GridRow } from './grid/model'
import { isActiveColumnFilter } from './grid/utils'
import { VisibleWhitespace } from '../components/VisibleWhitespace'
import { ColumnHeader, VirtualRow } from './grid/cells'
import { FilterPopout } from './grid/controls'
import { GridPager } from './grid/GridPager'
import { useGridQuery } from './grid/useGridQuery'
import { useGridSelection } from './grid/useGridSelection'
import { gridKeyHandler, whenCellRendered } from './grid/gridKeyboard'
import { RightCoverContext } from '../components/rightCover'
import { CellMenu, type CellMenuState } from './grid/CellMenu'

interface Props {
  datasetId: string
  onExport?: (format: 'csv' | 'xlsx' | 'parquet') => void
  /** Names the data an export writes, e.g. "Result of all steps". */
  exportHeading?: string
  /** Replaces the default message when there are no rows at all. */
  emptyText?: string
  /** Hide the title block when the surrounding view already names the data. */
  compact?: boolean
  /** Turn a profile issue's suggested fix into a workflow step; runs only after its preview is applied. */
  onApplyFix?: (spec: TransformSpec) => void | Promise<void>
  /** Button text after the preview, e.g. "Apply and create workflow". */
  applyLabel?: string
  /** Where an applied fix goes, e.g. "Applies after step 2: Trim names.". */
  applyNote?: string | null
  /** Turn the current filters and sort into workflow steps. */
  onMakeSteps?: (steps: StepDraft[]) => void | Promise<void>
  /** Render search and the grid's controls into this element (the surrounding view's bar) instead of a row of their own. */
  toolbarSlot?: HTMLElement | null
  /** Show the inspected column in the full Profile view; the grid keeps a short summary. */
  onOpenProfile?: () => void
}

export function GridView({ emptyText, datasetId, onExport, exportHeading, compact = false, onApplyFix, applyLabel, applyNote = null, onMakeSteps, toolbarSlot, onOpenProfile }: Props) {
  const dataset = useDatasetStore((s) => s.datasets[datasetId])
  const profile = useDatasetStore((s) => s.profiles[datasetId])
  const loadProfile = useDatasetStore((s) => s.loadProfile)
  const activeColumnName = useDatasetStore((s) => s.inspectedColumn?.datasetId === datasetId ? s.inspectedColumn.name : null)
  const inspectColumn = useDatasetStore((s) => s.inspectColumn)
  const focusColumn = useDatasetStore((s) => s.focusColumn)
  const [pinnedColumn, setPinnedColumn] = useState<string | null>(null)
  // Compact unless the user chose otherwise: more rows of data on screen.
  const [dense, setDense] = useState(() => localStorage.getItem('grid-dense') !== 'false')
  const changeDensity = () => {
    localStorage.setItem('grid-dense', String(!dense))
    setDense(!dense)
  }
  const tableContainerRef = useRef<HTMLDivElement>(null)
  const [cellMenu, setCellMenu] = useState<CellMenuState | null>(null)
  const closeCellMenu = useCallback(() => {
    setCellMenu(null)
    tableContainerRef.current?.focus()
  }, [])
  const openCellMenu = useCallback((value: unknown, address: GridCellAddress, x: number, y: number) => {
    setCellMenu({ rowIndex: address.rowIndex, column: address.column, value, x, y })
  }, [])
  const dataColumnNames = useMemo(() => (dataset?.columns ?? []).map((col) => col.name), [dataset?.columns])

  const {
    offset, setOffset, pageSize, setPageSize, sortCol, sortDir, clearSort, filterQuery, setFilterQuery,
    columnFilters, filterPopup, filterDraft, setFilterDraft, closeFilter, rowFilter, visibleRows, streamTotal, loading,
    rowFetchError, filterInputRef, pageRows, activeColumnFilterCount, toggleSort, clearColumnFilter, setColumnFilter,
    clearAllColumnFilters, openColumnFilter, applyFilterDraft, isFiltered, filteredDraftOptions, openFilterOptions,
  } = useGridQuery(datasetId, dataset, profile)
  const {
    selectedCell, setSelectedCell, copiedCell, cellDetail, setCellDetail,
    selectedRows, allVisibleRowsSelected, someVisibleRowsSelected, toggleAllVisibleRows,
    toggleRowSelection, copyCell, copySelectedRows,
  } = useGridSelection(datasetId, offset, pageRows, dataColumnNames)

  useEffect(() => {
    inspectColumn(datasetId, null)
    setPinnedColumn(null)
  }, [datasetId, inspectColumn])

  useEffect(() => {
    // Profiling is optional here: a failure must not block row browsing.
    if (datasetId) void loadProfile(datasetId).catch(() => {})
  }, [datasetId, loadProfile])
  // Columns fit their content, measured on the first rows seen for this
  // dataset so paging or filtering doesn't make them jump.
  const [sampleRows, setSampleRows] = useState<{ id: string; rows: GridRow[] } | null>(null)
  useEffect(() => {
    if (pageRows.length > 0 && sampleRows?.id !== datasetId) setSampleRows({ id: datasetId, rows: pageRows.slice(0, 200) })
  }, [datasetId, pageRows, sampleRows])
  const columnWidths = useMemo(() => {
    const rows = sampleRows?.id === datasetId ? sampleRows.rows : []
    return Object.fromEntries(dataColumnNames.map((name) => [name, columnWidth(name, rows.map((row) => row.values[name]))]))
  }, [dataColumnNames, sampleRows, datasetId])
  const widthOf = useCallback((name: string) => columnWidths[name] ?? DATA_COLUMN_WIDTH, [columnWidths])
  const pin = pinnedColumn !== null && dataColumnNames.includes(pinnedColumn) ? pinnedColumn : null
  const columnOrder = useMemo(() => pin === null
    ? dataColumnNames
    : [pin, ...dataColumnNames.filter((column) => column !== pin)], [dataColumnNames, pin])
  const selectCell = useCallback((cell: GridCellAddress) => {
    setSelectedCell(cell)
    focusColumn(datasetId, cell.column)
    tableContainerRef.current?.focus()
  }, [setSelectedCell, focusColumn, datasetId])

  const rowVirtualizer = useVirtualizer({
    count: pageRows.length,
    getScrollElement: () => tableContainerRef.current,
    // Cell height plus the row's 1px bottom border (cells have no padding).
    estimateSize: () => dense ? 23 : 29,
    scrollPaddingStart: 52,
    overscan: 5,
  })
  useEffect(() => { rowVirtualizer.measure() }, [dense, rowVirtualizer])

  function openCellDetail({ rowIndex, column }: GridCellAddress) {
    const row = pageRows.find(({ index }) => index === rowIndex)
    const definition = dataset?.columns.find(({ name }) => name === column)
    if (!row || !definition) return
    const value = row.values[column]
    let text = value == null ? 'null' : typeof value === 'object' ? JSON.stringify(value, null, 2) : String(value)
    if (typeof value === 'string' && definition.type === 'json') {
      try { text = JSON.stringify(JSON.parse(value), null, 2) } catch { /* show raw value */ }
    }
    // Text is shown with its hidden characters marked; JSON keeps its layout.
    setCellDetail({ column, text: value === '' ? 'empty' : text, markHidden: typeof value === 'string' && value !== '' && definition.type !== 'json' })
  }

  const virtualItems = rowVirtualizer.getVirtualItems()
  const totalVirtualHeight = rowVirtualizer.getTotalSize()
  const paddingTop = virtualItems.length > 0 ? virtualItems[0].start : 0
  const paddingBottom = virtualItems.length > 0 ? totalVirtualHeight - virtualItems[virtualItems.length - 1].end : 0

  // Column virtualizer — only render horizontally-visible data columns.
  // This is the primary performance fix for wide datasets: instead of rendering
  // 50+ cells per row we only render the ~7-8 that fit in the viewport.
  const pinCount = pin === null ? 0 : 1
  const pinnedWidth = pin === null ? 0 : widthOf(pin)
  const columnMargin = ROW_HEADER_WIDTH + pinnedWidth
  const columnVirtualizer = useVirtualizer({
    horizontal: true,
    count: columnOrder.length - pinCount,
    getScrollElement: () => tableContainerRef.current,
    estimateSize: (index) => widthOf(columnOrder[index + pinCount]),
    scrollPaddingStart: columnMargin,
    scrollMargin: columnMargin,
    overscan: 3,
  })
  useEffect(() => { columnVirtualizer.measure() }, [columnWidths, pin, columnVirtualizer])
  // Bring the inspected column into view (e.g. "Go to column" in the palette).
  useEffect(() => {
    const index = activeColumnName === null ? -1 : columnOrder.indexOf(activeColumnName) - pinCount
    if (index >= 0) columnVirtualizer.scrollToIndex(index, { align: 'auto' })
  }, [activeColumnName, columnOrder, pinCount, columnVirtualizer])
  const virtualColumns = columnVirtualizer.getVirtualItems()
  const firstColumn = virtualColumns[0]
  const lastColumn = virtualColumns[virtualColumns.length - 1]
  const columnStart = pinCount + (firstColumn?.index ?? 0)
  const columnEnd = columnStart + virtualColumns.length
  const visibleColumns = useMemo(() => columnOrder.slice(columnStart, columnEnd), [columnOrder, columnStart, columnEnd])
  const scrollableWidth = columnVirtualizer.getTotalSize()
  const totalColumnWidth = scrollableWidth + pinnedWidth
  const colPaddingLeft = firstColumn ? firstColumn.start - columnMargin : 0
  const colPaddingRight = lastColumn ? scrollableWidth - (lastColumn.end - columnMargin) : scrollableWidth

  const datasetRows = dataset?.rowCount ?? streamTotal
  // With a filter, paging covers the matches.
  const total = rowFilter ? streamTotal : (streamTotal || datasetRows)
  const maxOffset = lastPageOffset(total, pageSize)
  const activeColProfile: ColumnProfile | null = activeColumnName
    ? profile?.columnProfiles.find((c) => c.name === activeColumnName) ?? null
    : null

  const revealCell = useContext(RightCoverContext)
  const onGridKeyDown = gridKeyHandler({ selectedCell, setSelectedCell, setOffset, maxOffset, pageSize,
    openCellDetail, copyCell, rows: pageRows, columns: columnOrder, rowVirtualizer, columnVirtualizer, pinCount,
    onSelectionKey: (cell, grid) => whenCellRendered(grid, cell, revealCell) })

  function renderColumnHeader(name: string) {
    const index = dataColumnNames.indexOf(name)
    const column = dataset?.columns[index]
    if (!column) return null
    return <ColumnHeader column={column}
      inferredType={profile?.columnProfiles.find((c) => c.name === name)?.inferredType} active={activeColumnName === name}
      sorted={sortCol === name ? sortDir : null} filtered={isActiveColumnFilter(columnFilters[name])}
      onInspect={() => inspectColumn(datasetId, activeColumnName === name ? null : name)}
      onSort={() => toggleSort(name)} onFilter={(event) => openColumnFilter(name, event)} />
  }

  const searchBox = (
    <div className={`relative flex-shrink-0 items-center ${compact ? 'flex' : 'hidden md:flex'}`}>
      <Search size={12} className="pointer-events-none absolute left-2.5 text-gray-500" aria-hidden />
      <input
        ref={filterInputRef}
        className="field-input h-7 w-36 py-0 pl-7 pr-6 text-xs"
        placeholder="Search all rows..."
        value={filterQuery}
        onChange={(event) => setFilterQuery(event.target.value)}
        aria-label="Search all rows"
      />
      {filterQuery && (
        <button className="icon-btn absolute right-0.5 h-6 w-6" onClick={() => setFilterQuery('')} aria-label="Clear filter">
          <X size={10} aria-hidden />
        </button>
      )}
    </div>
  )
  const gridTools = (
    <div className={`min-w-0 flex-shrink items-center gap-2 text-xs text-gray-400 ${compact ? 'flex flex-1' : 'hidden lg:flex'}`}>
      {sortCol && (
        <span className="inline-flex items-center gap-1 rounded-md border border-brand/20 bg-brand/10 px-2 py-0.5 text-brand">
          {sortDir === 'asc' ? <ArrowUp size={10} aria-hidden /> : <ArrowDown size={10} aria-hidden />}
          <span className="max-w-[80px] truncate font-mono">{sortCol}</span>
          <button className="ml-0.5 opacity-60 hover:opacity-100" onClick={clearSort} aria-label="Clear sort">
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
          title="Copy selected rows on this page as TSV"
        >
          <Copy size={10} aria-hidden />
          {selectedRows.size.toLocaleString()} row{selectedRows.size === 1 ? '' : 's'}
        </button>
      )}
      {/* Icon buttons: these appear on selection, so text labels would shove the
          bar's other controls around (and collide with them when it is narrow). */}
      {selectedCell && (
        <button type="button" className="icon-btn flex-none" aria-label="View cell" title="View full value (Enter)" onClick={() => openCellDetail(selectedCell)}>
          <Maximize2 size={14} aria-hidden />
        </button>
      )}
      {activeColumnName && dataColumnNames.includes(activeColumnName) && (
        <button type="button" aria-pressed={activeColumnName === pinnedColumn}
          className={`icon-btn flex-none ${activeColumnName === pinnedColumn ? 'bg-surface-overlay text-gray-100' : ''}`}
          aria-label={activeColumnName === pinnedColumn ? 'Unpin column' : 'Pin column'}
          title={activeColumnName === pinnedColumn ? `Unpin ${activeColumnName}` : `Keep ${activeColumnName} in view while scrolling`}
          onClick={() => setPinnedColumn(activeColumnName === pinnedColumn ? null : activeColumnName)}>
          {activeColumnName === pinnedColumn ? <PinOff size={14} aria-hidden /> : <Pin size={14} aria-hidden />}
        </button>
      )}
      <button type="button" aria-pressed={dense} onClick={changeDensity} aria-label="Compact rows"
        title={dense ? 'Compact rows (on): click for roomier rows' : 'Compact rows (off): click to fit more rows'}
        className={`icon-btn ml-auto flex-none ${dense ? 'bg-surface-overlay text-gray-100' : ''}`}>
        <Rows3 size={14} aria-hidden />
      </button>
      {onMakeSteps && (sortCol || activeColumnFilterCount > 0) && (
        <button
          type="button"
          className="btn-accent flex-none gap-1 px-2.5 py-0.5 text-xs"
          title="Add steps that apply this filter and sort on every run"
          onClick={async () => {
            const steps = gridToSteps(Object.fromEntries(Object.entries(columnFilters).filter(([, f]) => isActiveColumnFilter(f))), sortCol, sortDir)
            await onMakeSteps(steps)
            clearAllColumnFilters()
            clearSort()
          }}
        >
          <Plus size={10} aria-hidden /> Make this a step
        </button>
      )}
    </div>
  )

  return (
    <div className="flex h-full overflow-hidden">
      <div className="relative flex flex-1 flex-col overflow-hidden">
        {toolbarSlot ? createPortal(
          <div className="flex min-w-0 flex-1 items-center gap-2">
            {searchBox}
            {gridTools}
          </div>, toolbarSlot) : (
        <div className="flex flex-none items-center gap-3 border-b border-surface-border bg-surface-raised/45 px-4 py-2">
          <div className={`min-w-0 flex-1 items-center gap-3 ${compact ? 'hidden' : 'flex'}`}>
            <span className="flex h-8 w-8 flex-shrink-0 items-center justify-center rounded-md border border-surface-border bg-surface text-brand">
              <TableProperties size={16} aria-hidden />
            </span>
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <p className="truncate text-sm font-semibold text-gray-100">{dataset?.name ?? 'Dataset'}</p>
                {loading && <span className="live-dot" aria-hidden />}
              </div>
              <p className="text-xs text-gray-400">
                {datasetRows.toLocaleString()} rows / {(dataset?.columns.length ?? 0).toLocaleString()} columns
                {isFiltered && !loading && !rowFetchError && (
                  <span className="ml-1 text-brand/70">/ {total.toLocaleString()} matching</span>
                )}
              </p>
            </div>
          </div>

          {searchBox}
          {gridTools}
        </div>
        )}

        <Dialog open={cellDetail !== null} onClose={() => setCellDetail(null)} title={cellDetail?.column ?? 'Cell value'} className="w-full max-w-2xl p-4">
          <pre role="region" aria-label="Full cell value" tabIndex={0} className="max-h-[60vh] overflow-auto whitespace-pre-wrap break-all rounded border border-surface-border bg-surface p-3 text-xs text-gray-200">{cellDetail?.markHidden
            ? cellDetail.text.split('\n').map((line, i, lines) => <Fragment key={i}><VisibleWhitespace value={i < lines.length - 1 ? `${line}\n` : line} />{i < lines.length - 1 && '\n'}</Fragment>)
            : cellDetail?.text}</pre>
          <button type="button" className="btn-ghost mt-2" onClick={() => setCellDetail(null)}>Close</button>
        </Dialog>
        {cellMenu && (
          <CellMenu menu={cellMenu} onClose={closeCellMenu} onFilter={setColumnFilter} onMakeSteps={onMakeSteps}
            onCopy={() => void copyCell(cellMenu.value, cellMenu)} />
        )}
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
              closeFilter(true)
            }}
            onClose={() => closeFilter(true)}
          />
        )}

        {rowFetchError && (
          <div role="alert" className="flex items-center gap-2 border-b border-danger/30 bg-danger/10 px-4 py-2.5 text-xs text-danger">
            <span className="font-semibold">Failed to load rows:</span>
            <span>{rowFetchError}</span>
          </div>
        )}

        {pageRows.length === 0 && !rowFetchError && (
          <div className="flex flex-1 flex-col items-center justify-center text-sm">
            {loading ? (
              <Loader2 size={28} className="animate-spin text-gray-500 motion-reduce:animate-none" aria-hidden />
            ) : isFiltered ? (
              <>
                <Search size={28} className="mb-3 text-gray-500" aria-hidden />
                <p className="font-medium text-gray-400">No rows match the current filters</p>
                <button className="mt-2 text-xs text-brand hover:underline" onClick={() => { setFilterQuery(''); clearAllColumnFilters() }}>
                  Clear filters
                </button>
              </>
            ) : (
              <>
                <Columns3 size={30} className="mb-3 text-gray-500" aria-hidden />
                <p className="font-medium text-gray-400">{emptyText ?? 'No rows to display'}</p>
                {!emptyText && (
                  <p className="mt-1 text-xs text-gray-500">
                    {dataset ? 'Choose an earlier step or another input with rows.' : 'Waiting for dataset details…'}
                  </p>
                )}
              </>
            )}
          </div>
        )}

        {pageRows.length > 0 && (
          // The focusable, scrollable table region owns cell navigation
          // (arrow keys, Enter, Page Up/Down) for the cells inside it.
          // oxlint-disable-next-line jsx-a11y/no-noninteractive-element-interactions
          <div
            ref={tableContainerRef}
            role="region"
            tabIndex={0}
            aria-label="Data table. Use arrow keys to select a cell and Enter to view its value."
            aria-busy={loading}
            className={`scan-overlay flex-1 overflow-auto bg-surface focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-brand${loading ? ' is-live' : ''}${dense ? ' grid-dense' : ''}`}
            onKeyDown={(event) => {
              // Shift+F10 and the Menu key open the selected cell's menu.
              if (selectedCell && event.target === event.currentTarget && (event.key === 'ContextMenu' || (event.shiftKey && event.key === 'F10'))) {
                event.preventDefault()
                const cell = event.currentTarget.querySelector(`[data-cell-id="${CSS.escape(`${selectedCell.rowIndex}::${selectedCell.column}`)}"]`)
                const rect = cell?.getBoundingClientRect()
                const row = pageRows.find((candidate) => candidate.index === selectedCell.rowIndex)
                openCellMenu(row?.values[selectedCell.column], selectedCell, rect?.left ?? 0, rect?.bottom ?? 0)
                whenCellRendered(event.currentTarget, selectedCell, revealCell)
                return
              }
              onGridKeyDown(event)
            }}
          >
            <table
              className="table-fixed border-collapse"
              style={{ width: ROW_HEADER_WIDTH + totalColumnWidth, minWidth: '100%' }}
            >
              <thead className="sticky top-0 z-10 bg-surface-raised shadow-sm shadow-black/20">
                <tr className="border-b border-surface-border">
                  <th className="group/select sticky left-0 z-30 bg-surface-raised border-r border-surface-border/40 align-top transition-colors"
                    style={{ width: ROW_HEADER_WIDTH, minWidth: ROW_HEADER_WIDTH }}>
                    <div className="flex h-full items-center justify-center px-1">
                      <button type="button"
                        className={`inline-flex h-7 w-7 items-center justify-center rounded text-gray-500 transition-opacity hover:bg-surface-overlay hover:text-gray-300 focus-visible:opacity-100 ${selectedRows.size > 0 ? 'opacity-100' : 'opacity-0 group-hover/select:opacity-100'}`}
                        onClick={toggleAllVisibleRows}
                        aria-label={allVisibleRowsSelected ? 'Clear row selection' : 'Select visible rows'}
                        title={allVisibleRowsSelected ? 'Clear row selection' : 'Select visible rows'}>
                        {allVisibleRowsSelected ? <CheckSquare size={14} aria-hidden /> : someVisibleRowsSelected ? <MinusSquare size={14} aria-hidden /> : <Square size={14} aria-hidden />}
                      </button>
                    </div>
                  </th>
                  {pin !== null && (
                    <th className="sticky z-20 border-r border-surface-border bg-surface-raised align-top"
                      style={{ left: ROW_HEADER_WIDTH, width: pinnedWidth, minWidth: pinnedWidth }}>
                      {renderColumnHeader(pin)}
                    </th>
                  )}
                  {colPaddingLeft > 0 && (
                    <th aria-hidden style={{ width: colPaddingLeft, minWidth: colPaddingLeft, padding: 0, border: 'none' }} />
                  )}
                  {visibleColumns.map((column) => (
                    <th key={column} className={`border-r border-surface-border/40 align-top transition-colors ${activeColumnName === column ? 'col-active-th' : 'bg-surface-raised'}`}
                      style={{ width: widthOf(column), minWidth: widthOf(column) }}>
                      {renderColumnHeader(column)}
                    </th>
                  ))}
                  {colPaddingRight > 0 && (
                    <th aria-hidden style={{ width: colPaddingRight, minWidth: colPaddingRight, padding: 0, border: 'none' }} />
                  )}
                </tr>
              </thead>
              <tbody>
                {paddingTop > 0 && (
                  <tr aria-hidden><td colSpan={9999} style={{ height: paddingTop }} /></tr>
                )}
                {virtualItems.map((virtualRow) => {
                  const row = pageRows[virtualRow.index]
                  return <VirtualRow key={row.index} row={row} evenIndex={virtualRow.index % 2 === 0}
                    isRowSelected={selectedRows.has(row.index)} activeColumnName={activeColumnName}
                    selectedColumn={selectedCell?.rowIndex === row.index ? selectedCell.column : undefined}
                    copiedColumn={copiedCell?.rowIndex === row.index ? copiedCell.column : undefined}
                    pinnedColumn={pin} visibleColumns={visibleColumns} columnWidths={columnWidths} colPaddingLeft={colPaddingLeft} colPaddingRight={colPaddingRight}
                    onToggleRow={toggleRowSelection} onSelectCell={selectCell} onCopyCell={copyCell} onCellMenu={openCellMenu} />
                })}
                {paddingBottom > 0 && (
                  <tr aria-hidden><td colSpan={9999} style={{ height: paddingBottom }} /></tr>
                )}
              </tbody>
            </table>
          </div>
        )}

        <GridPager offset={offset} maxOffset={maxOffset} pageSize={pageSize} total={total}
          visibleCount={visibleRows.length} loading={loading} failed={Boolean(rowFetchError)} isFiltered={isFiltered}
          setOffset={setOffset} setPageSize={setPageSize} onExport={onExport} exportHeading={exportHeading} />
      </div>

      {activeColProfile && (
        <aside className="w-64 flex-shrink-0 border-l border-surface-border bg-surface-raised">
          <ColumnInspector
            profile={activeColProfile}
            issues={profile?.issues.filter((issue) => issue.column === activeColProfile.name)}
            datasetId={datasetId}
            applyLabel={applyLabel}
            placementNote={applyNote}
            onApplyFix={onApplyFix}
            onClose={() => inspectColumn(datasetId, null)}
            summary
            onOpenProfile={onOpenProfile}
          />
        </aside>
      )}
    </div>
  )
}
