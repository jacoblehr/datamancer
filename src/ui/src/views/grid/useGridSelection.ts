import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useToast } from '../../components/ToastProvider'
import type { GridRow } from './model'
import { formatTsvCell } from './utils'

export function useGridSelection(datasetId: string, offset: number, pageRows: GridRow[], dataColumnNames: string[]) {
  const toast = useToast()
  const [cellDetail, setCellDetail] = useState<{ column: string; text: string } | null>(null)
  const [copiedCellId, setCopiedCellId] = useState<string | null>(null)
  const [selectedCellId, setSelectedCellId] = useState<string | null>(null)
  const [selectedRows, setSelectedRows] = useState<Set<number>>(() => new Set())

  // Stable refs keep cell renderers from rebuilding the table's row model.
  const selectedCellIdRef = useRef(selectedCellId)
  selectedCellIdRef.current = selectedCellId
  const copiedCellIdRef = useRef(copiedCellId)
  copiedCellIdRef.current = copiedCellId

  useEffect(() => {
    setSelectedCellId(null)
    setSelectedRows(new Set())
    setCellDetail(null)
  }, [datasetId])

  useEffect(() => {
    setSelectedCellId(null)
    setSelectedRows(new Set())
  }, [offset])

  const pageRowsByIndex = useMemo(() => new Map(pageRows.map((row) => [row.__rowIndex, row])), [pageRows])
  const pageRowIndexes = useMemo(() => pageRows.map((row) => row.__rowIndex), [pageRows])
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

  return { selectedCellId, setSelectedCellId, selectedCellIdRef, copiedCellIdRef, cellDetail, setCellDetail,
    selectedRows, allVisibleRowsSelected, someVisibleRowsSelected, toggleAllVisibleRows,
    toggleRowSelection, copyCell, copySelectedRows, activeRowIndices }
}
