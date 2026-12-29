import { useEffect, useRef, useState } from 'react'
import { ArrowLeft } from 'lucide-react'
import { profilerApi, type AffectedRowsKind, type AffectedRowsPage } from '../api/profiler'
import { VisibleWhitespace } from '../components/VisibleWhitespace'
import type { Column, Issue } from '../types'
import { errorMessage } from '../lib/errors'
import { ApiError } from '../api'
import { affectedRowsKindOf } from './affectedRows'

/** Rows per page, the same bound the grid uses, so one request stays small. */
export const AFFECTED_PAGE_SIZE = 100

/** `N rows` or `1 row`, for live text. */
export function rowCountText(count: number): string {
  return count === 1 ? '1 row' : `${count.toLocaleString()} rows`
}

interface Props {
  datasetId: string
  datasetName: string
  columns: Column[]
  issue: Issue
  onBack: () => void
  /** Names the snapshot under the heading; the dataset name when absent. */
  sourceLabel?: string
  /** Replaces the retryable error when the snapshot itself is gone. */
  goneText?: string
}

/**
 * Snapshot rows flagged by one profile observation, paged from the same
 * immutable snapshot the profile was computed from. Read-only: nothing is
 * exported or changed here.
 */
export function AffectedRowsView({ datasetId, datasetName, columns, issue, onBack, sourceLabel, goneText }: Props) {
  const [gone, setGone] = useState(false)
  const kind: AffectedRowsKind | null = affectedRowsKindOf(issue)
  // Whitespace and null-rate rows are about one column; duplicate rows compare whole rows.
  const column = kind === 'duplicate_rows' ? '' : (issue.column ?? '')
  if (!kind) {
    return <p className="p-4 text-xs text-gray-400">This observation has no rows view.</p>
  }
  return <RowsView
    heading={`Affected rows: ${issue.message}`}
    summary={(total) => sourceLabel ? `${rowCountText(total)} · ${sourceLabel}` : `${rowCountText(total)} in ${datasetName}`}
    columns={columns}
    highlight={column}
    sourceKey={JSON.stringify([datasetId, kind, column])}
    load={(offset, limit) => profilerApi.affectedRows(datasetId, kind, column, offset, limit).catch((err: unknown) => {
      if (err instanceof ApiError && err.status === 404) setGone(true)
      throw err
    })}
    unavailableText={gone ? goneText : undefined}
    backLabel="Back to profile"
    onBack={onBack}
  />
}

interface RowsProps {
  heading: string
  /** The line under the heading, once the total is known. */
  summary: (total: number) => string
  columns: Column[]
  /** The column whose surrounding spaces are made visible. */
  highlight: string
  /** Names what load reads; a change loads again. */
  sourceKey: string
  load: (offset: number, limit: number) => Promise<AffectedRowsPage>
  /** Replaces the retryable load error when the rows cannot come back. */
  unavailableText?: string
  backLabel: string
  onBack: () => void
}

/**
 * Flagged snapshot rows in pages.
 *
 * The pager and the live range stay mounted through loading and errors, so
 * the pressed button keeps focus. Ends are marked aria-disabled, not disabled,
 * for the same reason. Try again likewise stays mounted while it retries, and
 * hands focus to the heading once the rows load and it goes away.
 */
export function RowsView({ heading, summary: summarize, columns, highlight, sourceKey, load, unavailableText, backLabel, onBack }: RowsProps) {
  const headingRef = useRef<HTMLHeadingElement>(null)
  const retryRef = useRef<HTMLButtonElement>(null)
  const loadRef = useRef(load)
  loadRef.current = load
  const [offset, setOffset] = useState(0)
  const [attempt, setAttempt] = useState(0)
  const [page, setPage] = useState<AffectedRowsPage | null>(null)
  const [status, setStatus] = useState<'loading' | 'ready' | 'error'>('loading')
  const [failure, setFailure] = useState('')

  useEffect(() => {
    headingRef.current?.focus()
  }, [])

  useEffect(() => {
    let current = true
    setStatus('loading')
    loadRef.current(offset, AFFECTED_PAGE_SIZE)
      .then((next) => {
        if (!current) return
        if (retryRef.current && document.activeElement === retryRef.current) headingRef.current?.focus()
        setPage(next)
        setFailure('')
        setStatus('ready')
      })
      .catch((err: unknown) => { if (current) { setFailure(errorMessage(err)); setStatus('error') } })
    return () => { current = false }
  }, [sourceKey, offset, attempt])

  const busy = status === 'loading'
  const total = page?.total ?? 0
  const atStart = offset === 0
  const atEnd = offset + AFFECTED_PAGE_SIZE >= total
  const first = offset + 1
  const last = Math.min(offset + AFFECTED_PAGE_SIZE, total)
  const rangeText = busy
    ? 'Loading…'
    : status === 'ready' && total > 0 ? `Rows ${first.toLocaleString()}–${last.toLocaleString()} of ${total.toLocaleString()}` : ''
  const summary = status === 'ready' && total > 0 ? summarize(total) : ''

  function go(next: number) {
    if (busy || next < 0 || next >= total) return
    setOffset(next)
  }

  return (
    <div className="flex flex-col h-full overflow-hidden">
      <div className="flex-none flex flex-wrap items-center gap-3 px-4 py-2 border-b border-surface-border bg-surface-raised/60">
        <button type="button" className="btn-ghost border border-surface-border px-2.5 py-1 text-xs" onClick={onBack}>
          <ArrowLeft size={13} aria-hidden />
          {backLabel}
        </button>
        <h2 ref={headingRef} tabIndex={-1} className="text-sm font-semibold text-gray-100 outline-none min-w-0 break-words">
          {heading}
        </h2>
        <p className="text-xs text-gray-400 tabular-nums">{summary}</p>
      </div>

      <div className="flex-1 overflow-auto p-4">
        <div className="flex items-center gap-2 mb-2 text-xs text-gray-400" role="group" aria-label="Affected rows pages">
          <button
            type="button"
            aria-disabled={busy || atStart}
            className={`btn-ghost border border-surface-border px-2 py-0.5 text-xs ${busy || atStart ? 'opacity-50' : ''}`}
            onClick={() => go(offset - AFFECTED_PAGE_SIZE)}
          >
            Previous page
          </button>
          <button
            type="button"
            aria-disabled={busy || atEnd}
            className={`btn-ghost border border-surface-border px-2 py-0.5 text-xs ${busy || atEnd ? 'opacity-50' : ''}`}
            onClick={() => go(offset + AFFECTED_PAGE_SIZE)}
          >
            Next page
          </button>
          <span aria-live="polite" aria-atomic="true" className="tabular-nums">{rangeText}</span>
        </div>

        <p role="status" className="text-xs text-gray-400">{busy ? 'Loading affected rows…' : ''}</p>

        {failure && unavailableText && <p className="text-xs text-danger" role="alert">{unavailableText}</p>}

        {failure && !unavailableText && (
          <div className="text-xs text-danger mb-2">
            <div role="alert">
              {status === 'error' && (
                <>
                  <p>Couldn’t load the affected rows.</p>
                  <p className="text-gray-500 mt-1">{failure}</p>
                </>
              )}
            </div>
            <button
              ref={retryRef}
              type="button"
              aria-disabled={busy}
              className={`btn-ghost border border-surface-border px-2.5 py-1 mt-2 ${busy ? 'opacity-50' : ''}`}
              onClick={() => { if (!busy) setAttempt((n) => n + 1) }}
            >
              Try again
            </button>
          </div>
        )}

        {status === 'ready' && total === 0 && (
          <p className="text-xs text-gray-400">No rows match this observation any more.</p>
        )}

        {page && total > 0 && (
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
                {page.rows.map((row, i) => (
                  <tr key={page.rowIndexes[i]} className="border-b border-surface-border/50">
                    <td className="px-2 py-1 tabular-nums text-gray-400">{page.rowIndexes[i] + 1}</td>
                    {columns.map((c) => {
                      const value = row[c.name]
                      return (
                        <td key={c.name} className="px-2 py-1 font-mono text-gray-200 whitespace-pre">
                          {value === null || value === undefined
                            ? <span className="text-gray-500 italic">null</span>
                            : c.name === highlight && typeof value === 'string'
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
        )}
      </div>
    </div>
  )
}
