import { memo, type MouseEvent } from 'react'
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
import { TypeGlyph } from '../../components/ColumnType'
import { CellText } from '../../components/VisibleWhitespace'
import { spokenText } from '../transform/whitespace'
import { DATA_COLUMN_WIDTH, ROW_HEADER_WIDTH, type GridCellAddress, type GridRow, type SortDir } from './model'

interface VirtualRowProps {
  row: GridRow
  evenIndex: boolean
  isRowSelected: boolean
  activeColumnName: string | null
  selectedColumn?: string
  copiedColumn?: string
  pinnedColumn: string | null
  visibleColumns: readonly string[]
  /** Each column's width; DATA_COLUMN_WIDTH when missing. */
  columnWidths: Readonly<Record<string, number>>
  colPaddingLeft: number
  colPaddingRight: number
  onToggleRow: (rowIndex: number) => void
  onSelectCell: (address: GridCellAddress) => void
  onCopyCell: (value: unknown, address: GridCellAddress) => Promise<void>
  /** Open the cell's menu (right-click) at the pointer. */
  onCellMenu?: (value: unknown, address: GridCellAddress, x: number, y: number) => void
}

// Only the rendered row's selection and the visible column slice affect its
// cells. Moving the selection within a row must still update the copied/selected cell.
export const VirtualRow = memo(function VirtualRow({ row, evenIndex, isRowSelected, activeColumnName, selectedColumn,
  copiedColumn, pinnedColumn, visibleColumns, columnWidths, colPaddingLeft, colPaddingRight, onToggleRow, onSelectCell, onCopyCell, onCellMenu }: VirtualRowProps) {
  const renderCell = (column: string) => {
    const value = row.values[column]
    const address = { rowIndex: row.index, column }
    return <GridCell value={value} cellId={`${row.index}::${column}`} columnId={column}
      copied={copiedColumn === column} selected={selectedColumn === column}
      onSelect={() => onSelectCell(address)} onCopy={() => void onCopyCell(value, address)}
      onMenu={onCellMenu && ((x, y) => { onSelectCell(address); onCellMenu(value, address, x, y) })} />
  }
  const widthOf = (column: string) => columnWidths[column] ?? DATA_COLUMN_WIDTH
  return (
    <tr className={`group/row border-b border-surface-border/20 hover:bg-surface-raised/40 ${
      isRowSelected ? 'bg-brand/[0.07]' : evenIndex ? '' : 'bg-surface-raised/25'
    }`}>
      <td
        className="sticky left-0 z-10 bg-surface-raised/95 border-r border-surface-border/20 p-0 align-middle"
        style={{ width: ROW_HEADER_WIDTH, minWidth: ROW_HEADER_WIDTH }}
      >
        <SelectableRowHeaderCell rowIndex={row.index} selected={isRowSelected} onToggle={onToggleRow} />
      </td>
      {pinnedColumn !== null && (
        <td className="sticky z-[5] border-r border-surface-border bg-surface-raised p-0 align-middle"
          style={{ left: ROW_HEADER_WIDTH, width: widthOf(pinnedColumn), minWidth: widthOf(pinnedColumn) }}>
          {renderCell(pinnedColumn)}
        </td>
      )}
      {colPaddingLeft > 0 && (
        <td aria-hidden style={{ width: colPaddingLeft, minWidth: colPaddingLeft, padding: 0, border: 'none' }} />
      )}
      {visibleColumns.map((column) => (
        <td key={column} className={`border-r border-surface-border/20 p-0 align-middle ${column === activeColumnName ? 'col-active-td' : ''}`}
          style={{ width: widthOf(column), minWidth: widthOf(column) }}>
          {renderCell(column)}
        </td>
      ))}
      {colPaddingRight > 0 && (
        <td aria-hidden style={{ width: colPaddingRight, minWidth: colPaddingRight, padding: 0, border: 'none' }} />
      )}
    </tr>
  )
})

export interface ColumnHeaderProps {
  column: Column
  /** The type the profile infers from the values, when known. */
  inferredType?: string
  active: boolean
  sorted: SortDir | null
  filtered: boolean
  onInspect: () => void
  onSort: () => void
  onFilter: (event: MouseEvent<HTMLButtonElement>) => void
}

export function ColumnHeader({ column, inferredType, active, sorted, filtered, onInspect, onSort, onFilter }: ColumnHeaderProps) {
  return (
    <div className="w-full overflow-hidden">
      <div className="flex w-full items-center">
        <button
          className={`flex min-w-0 flex-1 items-center gap-1.5 px-2 py-1.5 text-left transition-colors hover:text-brand ${active ? 'text-brand' : 'text-gray-200'}`}
          onClick={onInspect}
          title={`Inspect ${column.name}`}
        >
          <TypeGlyph type={column.type} inferred={inferredType} />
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

interface GridCellProps {
  value: unknown
  cellId: string
  columnId: string
  copied: boolean
  selected: boolean
  onSelect: () => void
  onCopy: () => void
  onMenu?: (x: number, y: number) => void
}

// Cells are read-only: datasets are immutable snapshots, and changes are made
// with transform steps.
function GridCell({ value, cellId, columnId, copied, selected, onSelect, onCopy, onMenu }: GridCellProps) {
  const displayValue = value == null ? '' : String(value)
  const spokenValue = value == null ? 'null' : value === '' ? 'empty' : spokenText(displayValue)
  return (
    // Mouse selection; keyboard users move the selection with the arrow keys
    // handled by the table container in GridView.
    // oxlint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions
    <div
      className={`grid-data-cell group relative flex h-7 cursor-default items-center px-2 transition-colors ${selected ? 'bg-brand/10 ring-1 ring-inset ring-brand/70' : 'hover:bg-brand/5'}`}
      onClick={onSelect}
      onContextMenu={onMenu && ((event) => { event.preventDefault(); onMenu(event.clientX, event.clientY) })}
      title={displayValue ? spokenValue : undefined}
      aria-label={`Cell ${columnId}: ${spokenValue}`}
      data-cell-id={cellId}
      data-selected={selected || undefined}
    >
      <span className="block min-w-0 flex-1 truncate pr-5 whitespace-pre font-mono text-xs leading-4 text-gray-300">
        <CellText value={value} />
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

interface SelectableRowHeaderCellProps {
  rowIndex: number
  selected: boolean
  onToggle: (rowIndex: number) => void
}

function SelectableRowHeaderCell({ rowIndex, selected, onToggle }: SelectableRowHeaderCellProps) {
  return (
    <div className={`grid-row-label flex h-7 items-center gap-1 px-1.5 ${selected ? 'text-brand' : 'text-gray-500'}`}>
      {/* Row selection appears on hover (or once selected), so the numbers lead. */}
      <button
        type="button"
        className={`inline-flex h-5 w-5 flex-none items-center justify-center rounded transition-opacity hover:bg-surface-overlay hover:text-gray-300 focus-visible:opacity-100 ${selected ? 'opacity-100' : 'opacity-0 group-hover/row:opacity-100'}`}
        onClick={() => onToggle(rowIndex)}
        aria-label={selected ? `Deselect row ${rowIndex + 1}` : `Select row ${rowIndex + 1}`}
      >
        {selected ? <CheckSquare size={12} aria-hidden /> : <Square size={12} aria-hidden />}
      </button>
      <span className="min-w-0 flex-1 select-none text-right text-2xs leading-4 tabular-nums">{rowIndex + 1}</span>
    </div>
  )
}

