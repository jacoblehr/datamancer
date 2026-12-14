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
 * Keep the last page visible while another page of the same dataset loads.
 * Never present that page as the result of a different request or dataset.
 */
import { useEffect, useRef, useState } from 'react'
import { importApi } from '../api/import'
import { errorMessage } from '../lib/errors'
import type { GridQuery, Row } from '../types'

export type RowFilter = Omit<GridQuery, 'offset' | 'limit'>

interface Page {
  rows: Row[]
  /** Each row's position in the unfiltered dataset. */
  rowIndexes: number[]
  total: number
}

interface State extends Page {
  loading: boolean
  error: string | null
}

interface RequestState extends State {
  datasetId: string
  key: string
}

const EMPTY_PAGE: Page = { rows: [], rowIndexes: [], total: 0 }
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
  const [state, setState] = useState<RequestState | null>(null)
  const filterKey = isEmptyRowFilter(filter) ? '' : JSON.stringify(filter)
  const key = JSON.stringify([datasetId, offset, pageSize, filterKey])
  const prevFilterKey = useRef(filterKey)

  useEffect(() => {
    setState((prev) => ({
      ...(prev?.datasetId === datasetId ? prev : EMPTY_PAGE),
      datasetId, key, loading: true, error: null,
    }))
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
        if (!cancelled) setState({ ...page, datasetId, key, loading: false, error: null })
      }).catch((e: unknown) => {
        if (!cancelled) setState((prev) => ({
          ...(prev?.datasetId === datasetId ? prev : EMPTY_PAGE),
          datasetId, key, loading: false, error: errorMessage(e),
        }))
      })
    }
    const timer = filterChanged && filterKey ? window.setTimeout(load, FILTER_DEBOUNCE_MS) : undefined
    if (timer === undefined) load()

    return () => {
      cancelled = true
      if (timer !== undefined) window.clearTimeout(timer)
    }
  }, [datasetId, offset, pageSize, filterKey, key])

  // Gate the status before effects run, not one render after the page changes.
  if (state?.key === key) return state
  const page = state?.datasetId === datasetId ? state : EMPTY_PAGE
  return { ...page, loading: true, error: null }
}
