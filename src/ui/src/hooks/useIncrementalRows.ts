/**
 * useIncrementalRows — fetches one page of rows from the backend.
 * The batch size matches the page size so a single round-trip fills the table.
 * The UI is never blocked: the component renders with loading=true immediately,
 * and re-renders with rows as soon as the response arrives.
 *
 * With a `filter` (search, column filters or sort), the backend applies it to
 * the whole dataset and pages the matches; `total` is then the match count.
 * Filter changes are debounced so typing a search sends one request.
 *
 * Resets to empty only when datasetId changes.  When offset or pageSize change
 * (page navigation) the previous rows stay visible while the new page loads,
 * preventing a blank-table flash between pages.
 */
import { useEffect, useRef, useState } from 'react'
import { importApi } from '../api/import'
import { errorMessage } from '../lib/errors'
import type { GridQuery, Row } from '../types'

export type RowFilter = Omit<GridQuery, 'offset' | 'limit'>

interface State {
  rows: Row[]
  /** Each row's position in the unfiltered dataset. */
  rowIndexes: number[]
  total: number
  /** True while the request is in-flight. */
  loading: boolean
  /** Non-null when the last fetch failed. */
  error: string | null
}

const FILTER_DEBOUNCE_MS = 250

export function isEmptyRowFilter(filter: RowFilter | null | undefined): boolean {
  return !filter || (!filter.search?.trim() && !filter.filters?.length && !filter.sortColumn)
}

export function useIncrementalRows(
  datasetId: string,
  offset: number,
  pageSize: number,
  filter?: RowFilter | null,
): State {
  const [state, setState] = useState<State>({ rows: [], rowIndexes: [], total: 0, loading: false, error: null })
  const prevDatasetId = useRef(datasetId)
  const filterKey = isEmptyRowFilter(filter) ? '' : JSON.stringify(filter)
  const prevFilterKey = useRef(filterKey)

  useEffect(() => {
    // Full reset when the dataset itself changes; keep rows during page navigation.
    if (prevDatasetId.current !== datasetId) {
      prevDatasetId.current = datasetId
      setState({ rows: [], rowIndexes: [], total: 0, loading: true, error: null })
    } else {
      setState((prev) => ({ ...prev, loading: true, error: null }))
    }
    const filterChanged = prevFilterKey.current !== filterKey
    prevFilterKey.current = filterKey

    let cancelled = false
    const load = () => {
      const request = filterKey
        ? importApi.queryRows(datasetId, { ...(JSON.parse(filterKey) as RowFilter), offset, limit: pageSize })
        : importApi.getRows(datasetId, offset, pageSize).then((paged) => ({
          rows: paged.rows,
          rowIndexes: paged.rows.map((_, i) => offset + i),
          total: paged.total,
        }))
      request.then((page) => {
        if (!cancelled) setState({ ...page, loading: false, error: null })
      }).catch((e: unknown) => {
        if (!cancelled) setState((prev) => ({ ...prev, loading: false, error: errorMessage(e) }))
      })
    }
    const timer = filterChanged && filterKey ? window.setTimeout(load, FILTER_DEBOUNCE_MS) : undefined
    if (timer === undefined) load()

    return () => {
      cancelled = true
      if (timer !== undefined) window.clearTimeout(timer)
    }
  }, [datasetId, offset, pageSize, filterKey])

  return state
}
