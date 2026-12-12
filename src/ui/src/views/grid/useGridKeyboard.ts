import type { KeyboardEventHandler } from 'react'
import type { ColumnDef, Row, Table } from '@tanstack/react-table'
import type { GridRow } from './model'

interface ScrollToIndex {
  scrollToIndex: (i: number, options?: { align: 'auto' }) => void
}

export function useGridKeyboard({ selectedCellId, setSelectedCellId, setOffset, maxOffset, pageSize,
  openCellDetail, copyCell, table, tableRows, dataColumns, rowVirtualizer, columnVirtualizer, pinCount }: {
  selectedCellId: string | null
  setSelectedCellId: (value: string | null) => void
  setOffset: (update: (current: number) => number) => void
  maxOffset: number
  pageSize: number
  openCellDetail: (id: string) => void
  copyCell: (value: unknown, id: string) => Promise<void>
  table: Table<GridRow>
  tableRows: Row<GridRow>[]
  dataColumns: ColumnDef<GridRow>[]
  rowVirtualizer: ScrollToIndex
  columnVirtualizer: ScrollToIndex
  pinCount: number
}): KeyboardEventHandler<HTMLDivElement> {
  return (event) => {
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
  }
}
