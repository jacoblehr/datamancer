import { useEffect, useRef, useState } from 'react'
import { ArrowLeft, Loader2 } from 'lucide-react'
import { profilerApi, type AffectedRowsPage } from '../api/profiler'
import { VisibleWhitespace } from '../components/VisibleWhitespace'
import type { Column, Issue } from '../types'
import { errorMessage } from '../lib/errors'

/** Rows per page, the same bound the grid uses, so one request stays small. */
export const AFFECTED_PAGE_SIZE = 100

type LoadState =
  | { status: 'loading' }
  | { status: 'ready'; page: AffectedRowsPage }
  | { status: 'error'; message: string }

interface Props {
  datasetId: string
  datasetName: string
  columns: Column[]
  issue: Issue
  onBack: () => void
}

/**
 * Snapshot rows flagged by one profile observation, paged from the same
 * immutable snapshot the profile was computed from. Read-only: nothing is
 * exported or changed here.
 */
export function AffectedRowsView({ datasetId, datasetName, columns, issue, onBack }: Props) {
  const headingRef = useRef<HTMLHeadingElement>(null)
  const [offset, setOffset] = useState(0)
  const [attempt, setAttempt] = useState(0)
  const [state, setState] = useState<LoadState>({ status: 'loading' })
  // Whitespace rows are about one column; duplicate rows compare whole rows, so no column applies.
  const column = issue.type === 'leading_trailing_whitespace' ? (issue.column ?? '') : ''

  useEffect(() => {
    headingRef.current?.focus()
  }, [])

  useEffect(() => {
    let current = true
    setState({ status: 'loading' })
    profilerApi.affectedRows(datasetId, issue.type === 'duplicate_rows' ? 'duplicate_rows' : 'leading_trailing_whitespace', column, offset, AFFECTED_PAGE_SIZE)
      .then((page) => { if (current) setState({ status: 'ready', page }) })
      .catch((err: unknown) => { if (current) setState({ status: 'error', message: errorMessage(err) }) })
    return () => { current = false }
  }, [datasetId, column, issue.type, offset, attempt])

  const total = state.status === 'ready' ? state.page.total : 0
  const first = total === 0 ? 0 : offset + 1
  const last = Math.min(offset + AFFECTED_PAGE_SIZE, total)
  const countText = total === 1 ? '1 row' : `${total.toLocaleString()} rows`
  const rangeText = state.status === 'ready' && total > 0 ? `Rows ${first.toLocaleString()}–${last.toLocaleString()} of ${total.toLocaleString()}` : ''

  return (
    <div className="flex flex-col h-full overflow-hidden">
      <div className="flex-none flex flex-wrap items-center gap-3 px-4 py-2 border-b border-surface-border bg-surface-raised/60">
        <button type="button" className="btn-ghost border border-surface-border px-2.5 py-1 text-xs" onClick={onBack}>
          <ArrowLeft size={13} aria-hidden />
          Back to profile
        </button>
        <h2 ref={headingRef} tabIndex={-1} className="text-sm font-semibold text-gray-100 outline-none min-w-0 break-words">
          Affected rows: {issue.message}
        </h2>
        {state.status === 'ready' && (
          <p className="text-xs text-gray-400 tabular-nums">
            {total === 0 ? 'No rows match this observation any more.' : `${countText} in ${datasetName}`}
          </p>
        )}
      </div>

      <div className="flex-1 overflow-auto p-4">
        {state.status === 'loading' && (
          <p role="status" className="flex items-center gap-2 text-xs text-gray-400">
            <Loader2 size={13} className="animate-spin" aria-hidden />
            Loading affected rows…
          </p>
        )}

        {state.status === 'error' && (
          <div role="alert" className="text-xs text-danger">
            <p>Couldn’t load the affected rows.</p>
            <p className="text-gray-500 mt-1">{state.message}</p>
            <button type="button" className="btn-ghost border border-surface-border px-2.5 py-1 mt-2" onClick={() => setAttempt((n) => n + 1)}>
              Try again
            </button>
          </div>
        )}

        {state.status === 'ready' && total === 0 && (
          <p className="text-xs text-gray-400">No rows match this observation any more.</p>
        )}

        {state.status === 'ready' && total > 0 && (
          <>
            <div className="flex items-center gap-2 mb-2 text-xs text-gray-400" role="group" aria-label="Affected rows pages">
              <button type="button" className="btn-ghost border border-surface-border px-2 py-0.5 text-xs disabled:opacity-50" disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - AFFECTED_PAGE_SIZE))}>
                Previous page
              </button>
              <button type="button" className="btn-ghost border border-surface-border px-2 py-0.5 text-xs disabled:opacity-50" disabled={offset + AFFECTED_PAGE_SIZE >= total} onClick={() => setOffset(offset + AFFECTED_PAGE_SIZE)}>
                Next page
              </button>
              <span aria-live="polite" className="tabular-nums">{rangeText}</span>
            </div>
            <div className="overflow-auto">
              <table className="w-full text-xs border-collapse">
                <thead>
                  <tr className="text-left text-gray-400">
                    <th scope="col" className="px-2 py-1 border-b border-surface-border">Snapshot row</th>
                    {columns.map((c) => (
                      <th key={c.name} scope="col" className="px-2 py-1 border-b border-surface-border font-mono">{c.name}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {state.page.rows.map((row, i) => (
                    <tr key={state.page.rowIndexes[i]} className="border-b border-surface-border/50">
                      <td className="px-2 py-1 tabular-nums text-gray-400">{state.page.rowIndexes[i] + 1}</td>
                      {columns.map((c) => {
                        const value = row[c.name]
                        return (
                          <td key={c.name} className="px-2 py-1 font-mono text-gray-200 whitespace-pre">
                            {value === null || value === undefined
                              ? <span className="text-gray-500 italic">null</span>
                              : c.name === column && typeof value === 'string'
                                ? <VisibleWhitespace value={value} />
                                : String(value)}
                          </td>
                        )
                      })}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </>
        )}
      </div>
    </div>
  )
}
