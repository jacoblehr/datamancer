import type { KeyboardEventHandler } from 'react'
import type { GridCellAddress, GridRow } from './model'

interface ScrollToIndex {
  scrollToIndex: (i: number, options?: { align: 'auto' }) => void
}

const arrowMovement: Record<string, readonly [number, number] | undefined> = {
  ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1],
}

/** Calls back with a cell's element once the virtualizers have rendered it; gives up after a few frames. */
export function whenCellRendered(grid: HTMLElement, cell: GridCellAddress, found: (element: HTMLElement) => void, frames = 10) {
  requestAnimationFrame(() => {
    const element = grid.querySelector<HTMLElement>(`[data-cell-id="${CSS.escape(`${cell.rowIndex}::${cell.column}`)}"]`)
    if (element) found(element)
    else if (frames > 0) whenCellRendered(grid, cell, found, frames - 1)
  })
}

export function gridKeyHandler({ selectedCell, setSelectedCell, setOffset, maxOffset, pageSize,
  openCellDetail, copyCell, rows, columns, rowVirtualizer, columnVirtualizer, pinCount, onMoved }: {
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
  /** The selection moved; its cell may not be rendered until a later frame. */
  onMoved?: (cell: GridCellAddress, grid: HTMLElement) => void
}): KeyboardEventHandler<HTMLDivElement> {
  return (event) => {
    if (event.target !== event.currentTarget) return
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
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'c') {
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
    onMoved?.(next, event.currentTarget)
  }
}
