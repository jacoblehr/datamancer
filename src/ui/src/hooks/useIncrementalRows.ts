/**
 * useIncrementalRows — fetches one page of rows from the backend.
 * The batch size matches the page size so a single round-trip fills the table.
 * The UI is never blocked: the component renders with loading=true immediately,
 * and re-renders with rows as soon as the response arrives.
 *
 * Resets whenever datasetId or offset changes.
 */
import { useEffect, useState } from 'react'
import { importApi } from '../api/import'
import type { Row } from '../types'

interface State {
  rows: Row[]
  total: number
  /** True while the request is in-flight. */
  loading: boolean
  /** Non-null when the last fetch failed. */
  error: string | null
}

export function useIncrementalRows(
  datasetId: string,
  offset: number,
  pageSize: number,
): State {
  const [state, setState] = useState<State>({ rows: [], total: 0, loading: false, error: null })

  useEffect(() => {
    setState({ rows: [], total: 0, loading: true, error: null })

    let cancelled = false

    importApi.getRows(datasetId, offset, pageSize).then((paged) => {
      if (cancelled) return
      setState({ rows: paged.rows, total: paged.total, loading: false, error: null })
    }).catch((e: unknown) => {
      if (!cancelled) {
        const message = e instanceof Error ? e.message : String(e)
        setState((prev) => ({ ...prev, loading: false, error: message }))
      }
    })

    return () => {
      cancelled = true
    }
  }, [datasetId, offset, pageSize])

  return state
}
