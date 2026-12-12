import { memo, type MouseEvent } from 'react'
import {
  flexRender,
} from '@tanstack/react-table'
import {
  ArrowUp,
  ArrowDown,
  ArrowUpDown,
  Copy,
  Check,
  Filter,
  Square,
  CheckSquare,
} from 'lucide-react'
import type { Column } from '../../types'
import type { GridRow, SortDir } from './model'
import { columnLabel } from './utils'

export interface VirtualRowProps {
  row: import('@tanstack/react-table').Row<GridRow>
  evenIndex: boolean
  isRowSelected: boolean
  isRowActive: boolean
  activeColumnName: string | null
  pinnedColumn: string | null
  ROW_HEADER_WIDTH: number
  DATA_COLUMN_WIDTH: number
  // Column virtualizer slice — only the columns currently in the horizontal viewport.
  virtualColumnItems: { index: number; start: number; end: number; size: number }[]
  colPaddingLeft: number
  colPaddingRight: number
}

export function VirtualRowInner({ row, evenIndex, isRowSelected, activeColumnName, pinnedColumn, ROW_HEADER_WIDTH, DATA_COLUMN_WIDTH, virtualColumnItems, colPaddingLeft, colPaddingRight }: VirtualRowProps) {
  const allCells = row.getVisibleCells()
  // allCells[0] is always __rownum (sticky); allCells[1..] are data columns.
  const rowHeaderCell = allCells[0]
  const dataCells = allCells.slice(1)
  const pinned = pinnedColumn && dataCells[0]?.column.id === pinnedColumn ? dataCells[0] : null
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
      {pinned && (
        <td className="sticky z-[5] border-r border-surface-border bg-surface-raised align-top"
          style={{ left: ROW_HEADER_WIDTH, width: DATA_COLUMN_WIDTH, minWidth: DATA_COLUMN_WIDTH }}>
          {flexRender(pinned.column.columnDef.cell, pinned.getContext())}
        </td>
      )}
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
export const MemoVirtualRow = memo(VirtualRowInner, (prev, next) => (
  prev.row === next.row &&
  prev.isRowSelected === next.isRowSelected &&
  prev.isRowActive === next.isRowActive &&
  prev.activeColumnName === next.activeColumnName &&
  prev.pinnedColumn === next.pinnedColumn &&
  prev.evenIndex === next.evenIndex &&
  prev.colPaddingLeft === next.colPaddingLeft &&
  prev.colPaddingRight === next.colPaddingRight &&
  prev.virtualColumnItems.length === next.virtualColumnItems.length
))

export interface ColumnHeaderProps {
  column: Column
  columnIndex: number
  active: boolean
  sorted: SortDir | null
  filtered: boolean
  onInspect: () => void
  onSort: () => void
  onFilter: (event: MouseEvent<HTMLButtonElement>) => void
}

export function ColumnHeader({ column, columnIndex, active, sorted, filtered, onInspect, onSort, onFilter }: ColumnHeaderProps) {
  return (
    <div className="w-full overflow-hidden">
      <div className="border-b border-surface-border/40 bg-surface/55 px-2 py-0.5 text-center font-mono text-2xs font-semibold text-gray-500">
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
            sorted ? 'bg-brand/10 text-brand' : 'text-gray-500 hover:bg-surface-overlay hover:text-gray-400'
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
            filtered ? 'bg-info/15 text-info' : 'text-gray-500 hover:bg-surface-overlay hover:text-gray-400'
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

export interface GridCellProps {
  value: unknown
  cellId: string
  columnId: string
  copied: boolean
  selected: boolean
  onSelect: () => void
  onCopy: () => void
}

// Cells are read-only: datasets are immutable snapshots, and changes are made
// with transform steps.
export function GridCell({ value, cellId, columnId, copied, selected, onSelect, onCopy }: GridCellProps) {
  const displayValue = value == null ? '' : String(value)
  return (
    // Mouse selection; keyboard users move the selection with the arrow keys
    // handled by the table container in GridView.
    // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions
    <div
      className={`grid-data-cell group relative min-h-7 cursor-default px-2 py-1.5 transition-colors ${selected ? 'bg-brand/10 ring-1 ring-inset ring-brand/70' : 'hover:bg-brand/5'}`}
      onClick={onSelect}
      title={displayValue || undefined}
      aria-label={`Cell ${columnId}: ${displayValue || 'null'}`}
      data-cell-id={cellId}
    >
      <span className="block truncate pr-5 font-mono text-xs text-gray-300">
        {value == null ? <span className="italic text-gray-500">null</span> : displayValue}
      </span>
      <span className="absolute right-1 top-1/2 flex -translate-y-1/2 items-center gap-0.5">
        <button
          type="button"
          className={`flex h-5 w-5 items-center justify-center rounded bg-surface-raised/90 transition-opacity ${copied ? 'opacity-100 text-success' : 'opacity-0 text-gray-500 group-hover:opacity-60'}`}
          onClick={(event) => { event.stopPropagation(); onCopy() }}
          aria-label={`Copy ${columnId}`}
        >
          {copied ? <Check size={10} aria-hidden /> : <Copy size={10} aria-hidden />}
        </button>
      </span>
    </div>
  )
}

export const MemoGridCell = memo(GridCell, (prev, next) => (
  Object.is(prev.value, next.value) &&
  prev.cellId === next.cellId &&
  prev.columnId === next.columnId &&
  prev.copied === next.copied &&
  prev.selected === next.selected
))

export interface SelectableRowHeaderCellProps {
  rowIndex: number
  selected: boolean
  onToggle: (rowIndex: number) => void
}

export function SelectableRowHeaderCell({ rowIndex, selected, onToggle }: SelectableRowHeaderCellProps) {
  return (
    <div className={`grid-row-label flex min-h-7 items-center gap-1.5 px-1.5 py-1.5 ${selected ? 'text-brand' : 'text-gray-500'}`}>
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

export const MemoSelectableRowHeaderCell = memo(SelectableRowHeaderCell, (prev, next) => (
  prev.rowIndex === next.rowIndex &&
  prev.selected === next.selected
))

export function TypeIcon({ type }: { type: string }) {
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
