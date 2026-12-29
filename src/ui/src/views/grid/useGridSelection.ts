import { useCallback, useEffect, useMemo, useState } from 'react'
import { useToast } from '../../components/ToastProvider'
import type { GridCellAddress, GridRow } from './model'
import { formatTsvCell } from './utils'

export function useGridSelection(datasetId: string, offset: number, pageRows: GridRow[], dataColumnNames: string[]) {
  const toast = useToast()
  const [cellDetail, setCellDetail] = useState<{ column: string; text: string; markHidden: boolean } | null>(null)
  const [copiedCell, setCopiedCell] = useState<GridCellAddress | null>(null)
  const [selectedCell, setSelectedCell] = useState<GridCellAddress | null>(null)
  const [selectedRows, setSelectedRows] = useState<Set<number>>(() => new Set())

  useEffect(() => { setCellDetail(null) }, [datasetId])

  useEffect(() => {
    setSelectedCell(null)
    setCopiedCell(null)
    setSelectedRows(new Set())
  }, [datasetId, offset])

  const pageRowsByIndex = useMemo(() => new Map(pageRows.map((row) => [row.index, row])), [pageRows])
  const pageRowIndexes = useMemo(() => pageRows.map((row) => row.index), [pageRows])
  const selectedVisibleCount = useMemo(
    () => pageRowIndexes.filter((rowIndex) => selectedRows.has(rowIndex)).length,
    [pageRowIndexes, selectedRows],
  )
  const allVisibleRowsSelected = pageRowIndexes.length > 0 && selectedVisibleCount === pageRowIndexes.length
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
        for (const rowIndex of pageRowIndexes) next.delete(rowIndex)
      } else {
        for (const rowIndex of pageRowIndexes) next.add(rowIndex)
      }
      return next
    })
  }, [allVisibleRowsSelected, pageRowIndexes])

  const toggleRowSelection = useCallback((rowIndex: number) => {
    setSelectedRows((prev) => {
      const next = new Set(prev)
      if (next.has(rowIndex)) next.delete(rowIndex)
      else next.add(rowIndex)
      return next
    })
  }, [])

  const copyCell = useCallback(async (value: unknown, address: GridCellAddress) => {
    const text = value == null ? '' : String(value)
    try {
      await navigator.clipboard.writeText(text)
      const feedback = { ...address }
      setCopiedCell(feedback)
      window.setTimeout(() => setCopiedCell((prev) => (prev === feedback ? null : prev)), 1500)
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
      ...selectedLoadedRows.map((row) => dataColumnNames.map((name) => formatTsvCell(row.values[name])).join('\t')),
    ]
    try {
      await navigator.clipboard.writeText(lines.join('\n'))
      toast.success(`Copied ${selectedLoadedRows.length.toLocaleString()} row${selectedLoadedRows.length === 1 ? '' : 's'} as TSV`)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Clipboard is not available')
    }
  }, [dataColumnNames, selectedLoadedRows, toast])

  return { selectedCell, setSelectedCell, copiedCell, cellDetail, setCellDetail,
    selectedRows, allVisibleRowsSelected, someVisibleRowsSelected, toggleAllVisibleRows,
    toggleRowSelection, copyCell, copySelectedRows }
}
