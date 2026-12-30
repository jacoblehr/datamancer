import type { KeyboardEventHandler } from 'react'
import type { GridCellAddress, GridRow } from './model'

interface ScrollToIndex {
  scrollToIndex: (i: number, options?: { align: 'auto' }) => void
}

const arrowMovement: Record<string, readonly [number, number] | undefined> = {
  ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1],
}

/** Keys that leave the selection where it is. */
const stayingKeys = new Set(['Home', 'End', 'PageUp', 'PageDown', 'Enter'])

/**
 * Calls back with a cell's element once it is rendered and still selected; gives
 * up after about a second (Home scrolls smoothly before the row renders).
 */
export function whenCellRendered(grid: HTMLElement, cell: GridCellAddress, found: (element: HTMLElement) => void, frames = 60) {
  requestAnimationFrame(() => {
    const element = grid.querySelector<HTMLElement>(`[data-cell-id="${CSS.escape(`${cell.rowIndex}::${cell.column}`)}"][data-selected]`)
    if (element) found(element)
    else if (frames > 0) whenCellRendered(grid, cell, found, frames - 1)
  })
}

export function gridKeyHandler({ selectedCell, setSelectedCell, setOffset, maxOffset, pageSize,
  openCellDetail, copyCell, rows, columns, rowVirtualizer, columnVirtualizer, pinCount, onSelectionKey }: {
  selectedCell: GridCellAddress | null
  setSelectedCell: (value: GridCellAddress | null) => void
  setOffset: (update: (current: number) => number) => void
  maxOffset: number
  pageSize: number
  openCellDetail: (cell: GridCellAddress) => void
  copyCell: (value: unknown, cell: GridCellAddress) => Promise<void>
  rows: readonly GridRow[]
  columns: readonly string[]
  rowVirtualizer: ScrollToIndex
  columnVirtualizer: ScrollToIndex
  pinCount: number
  /**
   * A grid key acted on the selection, moved or not (Home and End only scroll).
   * The cell may not be rendered until a later frame.
   */
  onSelectionKey?: (cell: GridCellAddress, grid: HTMLElement) => void
}): KeyboardEventHandler<HTMLDivElement> {
  return (event) => {
    if (event.target !== event.currentTarget) return
    const copies = (event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'c'
    if (selectedCell && (copies || stayingKeys.has(event.key))) onSelectionKey?.(selectedCell, event.currentTarget)
    if (event.key === 'PageDown' || event.key === 'PageUp') {
      event.preventDefault()
      const delta = event.key === 'PageDown' ? pageSize : -pageSize
      setOffset((current) => Math.max(0, Math.min(maxOffset, current + delta)))
      return
    }
    if (selectedCell) {
      if (event.key === 'Escape') {
        event.preventDefault()
        setSelectedCell(null)
        return
      }
      if (event.key === 'Enter') {
        event.preventDefault()
        openCellDetail(selectedCell)
        return
      }
      if (copies) {
        const row = rows.find(({ index }) => index === selectedCell.rowIndex)
        if (row && columns.includes(selectedCell.column)) {
          event.preventDefault()
          void copyCell(row.values[selectedCell.column], selectedCell)
        }
        return
      }
    }
    const move = arrowMovement[event.key]
    if (!move || rows.length === 0 || columns.length === 0) return
    const row = selectedCell ? rows.findIndex(({ index }) => index === selectedCell.rowIndex) : -1
    const column = selectedCell ? columns.indexOf(selectedCell.column) : -1
    const nextRow = row < 0 || column < 0 ? 0 : Math.max(0, Math.min(rows.length - 1, row + move[0]))
    const nextColumn = row < 0 || column < 0 ? 0 : Math.max(0, Math.min(columns.length - 1, column + move[1]))
    event.preventDefault()
    const next = { rowIndex: rows[nextRow].index, column: columns[nextColumn] }
    setSelectedCell(next)
    rowVirtualizer.scrollToIndex(nextRow, { align: 'auto' })
    if (nextColumn >= pinCount) columnVirtualizer.scrollToIndex(nextColumn - pinCount, { align: 'auto' })
    onSelectionKey?.(next, event.currentTarget)
  }
}
