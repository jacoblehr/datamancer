import { useCallback, useDeferredValue, useEffect, useMemo, useRef, useState, type MouseEvent, type SetStateAction } from 'react'
import { isEmptyRowFilter, useIncrementalRows, type RowFilter } from '../../hooks/useIncrementalRows'
import type { Dataset, Profile } from '../../types'
import { DEFAULT_PAGE_SIZE, PAGE_SIZE_OPTIONS, NULL_KEY, type ColumnFilterState, type FilterDraft, type FilterPopupState, type GridRow, type SortDir } from './model'
import { isActiveColumnFilter, keyValue } from './utils'
import { filterOptions, selectedFilterValues, type FilterOption } from './filterOptions'

export function useGridQuery(datasetId: string, dataset: Dataset | undefined, profile: Profile | undefined) {
  const filterInputRef = useRef<HTMLInputElement>(null)
  const [page, setPage] = useState({ datasetId, filterKey: 'null', offset: 0 })
  const [pageSize, setPageSize] = useState<number>(() => {
    try {
      const stored = Number(localStorage.getItem('grid-page-size') || DEFAULT_PAGE_SIZE)
      return PAGE_SIZE_OPTIONS.includes(stored as typeof PAGE_SIZE_OPTIONS[number]) ? stored : DEFAULT_PAGE_SIZE
    } catch {
      return DEFAULT_PAGE_SIZE
    }
  })
  const [sort, setSort] = useState<{ column: string; direction: SortDir } | null>(null)
  const sortCol = sort?.column ?? null
  const sortDir = sort?.direction ?? 'asc'
  const clearSort = useCallback(() => setSort(null), [])
  const [filterQuery, setFilterQuery] = useState('')
  const [columnFilters, setColumnFilters] = useState<Record<string, ColumnFilterState>>({})
  const [filterPopup, setFilterPopup] = useState<FilterPopupState | null>(null)
  const [filterDraft, setFilterDraft] = useState<FilterDraft | null>(null)
  const [openFilterOptions, setOpenFilterOptions] = useState<FilterOption[]>([])
  const filterTriggerRef = useRef<HTMLButtonElement | null>(null)
  // Search, filters and sort run in the backend over the whole dataset.
  const rowFilter = useMemo<RowFilter | null>(() => {
    const filters = Object.entries(columnFilters)
      .filter(([, filter]) => isActiveColumnFilter(filter))
      .map(([column, filter]) => ({
        column,
        ...(filter.selected ? { hasValues: true, values: filter.selected.filter((v) => v !== NULL_KEY).map(keyValue), blank: filter.selected.includes(NULL_KEY) } : {}),
        ...(filter.condition.trim() ? { condition: filter.condition.trim() } : {}),
      }))
    const query: RowFilter = {
      search: filterQuery.trim() || undefined,
      filters: filters.length > 0 ? filters : undefined,
      sortColumn: sortCol ?? undefined,
      sortDirection: sortCol ? sortDir : undefined,
    }
    return isEmptyRowFilter(query) ? null : query
  }, [columnFilters, filterQuery, sortCol, sortDir])
  const filterKey = JSON.stringify(rowFilter)
  // Reconcile the page before React commits this render. Resetting it in an
  // effect would let the new query fetch with the previous query's offset.
  if (page.datasetId !== datasetId) {
    setPage({ datasetId, filterKey: 'null', offset: 0 })
    setSort(null)
    setFilterQuery('')
    setColumnFilters({})
  } else if (page.filterKey !== filterKey) {
    setPage({ datasetId, filterKey, offset: 0 })
  }
  const { offset } = page
  const setOffset = useCallback((update: SetStateAction<number>) => {
    setPage((current) => {
      const offset = typeof update === 'function' ? update(current.offset) : update
      return offset === current.offset ? current : { ...current, offset }
    })
  }, [])
  const { rows: visibleRows, rowIndexes, total: streamTotal, loading, error: rowFetchError } = useIncrementalRows(datasetId, offset, pageSize, rowFilter)
  const closeFilter = useCallback((restoreFocus = false) => {
    setFilterPopup(null)
    setFilterDraft(null)
    if (restoreFocus) filterTriggerRef.current?.focus()
    filterTriggerRef.current = null
  }, [])

  useEffect(() => { closeFilter() }, [datasetId, offset, closeFilter])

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
      closeFilter()
    }
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') closeFilter(true)
    }
    window.addEventListener('pointerdown', onPointerDown)
    window.addEventListener('keydown', onKeyDown)
    return () => {
      window.removeEventListener('pointerdown', onPointerDown)
      window.removeEventListener('keydown', onKeyDown)
    }
  }, [filterPopup, closeFilter])

  // The backend already searched, filtered and sorted this page.
  const pageRows = useMemo<GridRow[]>(() => {
    return visibleRows.map((values, pageIndex) => ({
      values,
      index: rowIndexes[pageIndex] ?? offset + pageIndex,
    }))
  }, [visibleRows, rowIndexes, offset])

  const activeColumnFilterCount = useMemo(() => {
    return Object.values(columnFilters).filter(isActiveColumnFilter).length
  }, [columnFilters])

  const toggleSort = useCallback((column: string, direction?: SortDir) => {
    setSort((current) => {
      if (direction) return { column, direction }
      if (current?.column !== column) return { column, direction: 'asc' }
      return current.direction === 'asc' ? { column, direction: 'desc' } : null
    })
  }, [])

  const clearColumnFilter = useCallback((column: string) => {
    setColumnFilters((prev) => {
      const next = { ...prev }
      delete next[column]
      return next
    })
  }, [])

  const setColumnFilter = useCallback((column: string, filter: ColumnFilterState) => {
    setColumnFilters((prev) => ({ ...prev, [column]: filter }))
  }, [])

  const clearAllColumnFilters = useCallback(() => {
    setColumnFilters({})
    closeFilter()
  }, [closeFilter])

  const openColumnFilter = useCallback((column: string, event: MouseEvent<HTMLButtonElement>) => {
    event.stopPropagation()
    const rect = event.currentTarget.getBoundingClientRect()
    filterTriggerRef.current = event.currentTarget
    const options = filterOptions(visibleRows.map((row) => row[column]), profile?.columnProfiles.find((c) => c.name === column), dataset?.rowCount)
    setOpenFilterOptions(options)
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
      left: Math.max(6, Math.min(rect.left, window.innerWidth - 312)),
      top: Math.max(6, Math.min(rect.bottom + 6, window.innerHeight - 510)),
    })
  }, [columnFilters, visibleRows, profile, dataset?.rowCount])

  const applyFilterDraft = useCallback(() => {
    if (!filterDraft) return
    const previous = columnFilters[filterDraft.column]?.selected ?? null
    const selected = selectedFilterValues(filterDraft.selected, openFilterOptions, previous)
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
    closeFilter(true)
  }, [filterDraft, columnFilters, openFilterOptions, closeFilter])
  const isFiltered = filterQuery.trim().length > 0 || activeColumnFilterCount > 0
  const filterDraftSearch = useDeferredValue(filterDraft?.search ?? '')
  const filteredDraftOptions = useMemo(() => {
    const query = filterDraftSearch.trim().toLowerCase()
    if (!query) return openFilterOptions
    return openFilterOptions.filter((option) => option.label.toLowerCase().includes(query))
  }, [filterDraftSearch, openFilterOptions])

  return {
    offset, setOffset, pageSize, setPageSize, sortCol, sortDir, clearSort, filterQuery, setFilterQuery, columnFilters, filterPopup, filterDraft, setFilterDraft, closeFilter, rowFilter,
    visibleRows, streamTotal, loading, rowFetchError, filterInputRef, pageRows, activeColumnFilterCount, toggleSort, clearColumnFilter, setColumnFilter, clearAllColumnFilters, openColumnFilter, applyFilterDraft, isFiltered, filteredDraftOptions, openFilterOptions,
  }
}
