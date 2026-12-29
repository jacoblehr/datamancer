import { useState } from 'react'
import type { Run } from '../types'
import { workflowApi } from '../api/workflow'
import { FixSuggestions } from './FixSuggestions'
import { plainError } from '../lib/errors'

const PAGE_SIZE = 100

type Page = { positions: number[]; total: number; offset: number }

/** A failed rule's evidence: its column and count, the rows it fails on, and the input it checked. */
export function CheckFailureDetails({ run, onOpen }: { run: Run; onOpen: (id: string, title: string) => void }) {
  const [page, setPage] = useState<Page | null>(null)
  const [showing, setShowing] = useState(false)
  const [error, setError] = useState('')
  const failure = run.checkFailure
  if (!failure) return null
  const rule = failure.stepName || failure.stepId
  const columns = failure.columns?.join(', ') ?? ''
  const count = failure.rows
  const hasRows = failure.check !== 'row_count'

  function load(offset: number) {
    setShowing(true)
    void workflowApi.checkSample(run.id, { offset, limit: PAGE_SIZE })
      .then((next) => { setPage({ positions: next.positions, total: next.total, offset }); setError('') })
      .catch(() => { setError('The rows for this run are no longer available. Run again.') })
  }

  return <div className="mt-2 space-y-1 rounded border border-danger/40 p-2">
    <p className="font-semibold text-danger">⚠ Rejected candidate. Not published.</p>
    <p className="text-gray-200">
      {[rule, columns, count === undefined ? '' : `${count} ${count === 1 ? 'row' : 'rows'} fail`].filter(Boolean).join(' · ')}
    </p>
    <p className="text-gray-300">{plainError(failure.summary)}</p>
    {failure.laterChecks ? <p className="text-gray-400 text-xs">Later rules were not checked: {failure.laterChecks} {failure.laterChecks === 1 ? 'rule' : 'rules'} did not run.</p> : null}
    {hasRows && !showing && (
      <button type="button" className="btn-ghost text-xs" onClick={() => load(0)}>View affected rows</button>
    )}
    {showing && page && (
      <div className="space-y-1" aria-live="polite">
        <p className="text-gray-400">{page.total === 0 ? 'No rows match this observation any more.' : `Input to ${rule}: rows ${page.offset + 1}–${page.offset + page.positions.length} of ${page.total}. Row numbers are snapshot rows; no cell values are shown.`}</p>
        <ul className="font-mono text-xs text-gray-300">
          {page.positions.map((p) => <li key={p}>Snapshot row {p}</li>)}
        </ul>
        <div className="flex gap-2">
          {page.offset > 0 && <button type="button" className="btn-ghost text-xs" onClick={() => load(Math.max(0, page.offset - PAGE_SIZE))}>Previous rows</button>}
          {page.offset + PAGE_SIZE < page.total && <button type="button" className="btn-ghost text-xs" onClick={() => load(page.offset + PAGE_SIZE)}>Next rows</button>}
        </div>
      </div>
    )}
    {error && <p className="text-danger" role="alert">{error}</p>}
    <button type="button" className="btn-ghost text-xs" onClick={() => onOpen(failure.snapshotId, 'Check input snapshot')}>Open the check’s input</button>
    <FixSuggestions run={run} />
  </div>
}
