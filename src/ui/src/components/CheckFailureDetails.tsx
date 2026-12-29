import type { Run } from '../types'
import { FixSuggestions } from './FixSuggestions'
import { plainError } from '../lib/errors'
import { ROWS_UNAVAILABLE, useCheckRowsStore } from '../store/checkRowsStore'

/** A failed rule's evidence: its column and count, the rows it fails on, and the input it checked. */
export function CheckFailureDetails({ run, onOpen }: { run: Run; onOpen: (id: string, title: string) => void }) {
  const openRows = useCheckRowsStore((s) => s.open)
  const unavailable = useCheckRowsStore((s) => Boolean(s.unavailable[run.id]))
  const failure = run.checkFailure
  if (!failure) return null
  const rule = failure.stepName || failure.stepId
  const columns = failure.columns?.join(', ') ?? ''
  const count = failure.rows
  const hasRows = failure.check !== 'row_count'
  // For these the line above already says it all; their summary counts differently.
  const summaryRepeats = count !== undefined && (failure.check === 'unique' || failure.check === 'nonblank')

  return <div className="mt-2 space-y-1 rounded border border-danger/40 p-2">
    <p className="font-semibold text-danger">⚠ Rejected candidate. Not published.</p>
    <p className="text-gray-200">
      {[rule, columns, count === undefined ? '' : count === 1 ? '1 row fails' : `${count} rows fail`].filter(Boolean).join(' · ')}
    </p>
    {!summaryRepeats && <p className="text-gray-300">{plainError(failure.summary)}</p>}
    {failure.laterChecks ? <p className="text-gray-400 text-xs">Later rules were not checked.</p> : null}
    {unavailable ? <p tabIndex={-1} data-check-rows={run.id} className="text-danger" role="alert">{ROWS_UNAVAILABLE}</p> : <>
      {hasRows && <button type="button" data-check-rows={run.id} className="btn-ghost text-xs" onClick={() => openRows(run)}>View affected rows</button>}
      <button type="button" className="btn-ghost text-xs" onClick={() => onOpen(failure.snapshotId, 'Check input snapshot')}>Open the check’s input</button>
    </>}
    <FixSuggestions run={run} />
  </div>
}
