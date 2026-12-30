import { useEffect, useRef, useState } from 'react'
import { profilerApi, type RunObservation, type RunObservationKind, type RunObservations } from '../../api/profiler'
import type { Column } from '../../types'
import { rowCountText, RowsView } from '../AffectedRowsView'
import { focusWhenShown } from '../../components/focusStep'
import { ApiError } from '../../api'

/** What an observation is, without its count. */
const PHRASE: Record<RunObservationKind, string> = {
  repeated_id: 'repeated ID',
  duplicate_rows: 'exact duplicate',
  leading_trailing_whitespace: 'leading or trailing spaces',
  blank_values: 'blank',
  invalid_email: 'invalid email',
  mixed_date_formats: 'date not written as YYYY-MM-DD',
  inconsistent_enum: 'capitalisation differs',
  mixed_types: 'values unlike the rest',
  suspicious_outlier: 'outlier',
}

const CHANGE = {
  new: 'new since last file',
  more: 'more than last file',
  same: 'same as last file',
  fewer: 'fewer than last file',
} as const

const observationId = (o: RunObservation) => JSON.stringify([o.column ?? '', o.type])
const columnName = (o: RunObservation) => o.column || 'Whole rows'

/** The count in words. Mixed types counts values; the others count rows. */
function countText(o: RunObservation): string {
  if (o.type !== 'mixed_types') return `${PHRASE[o.type]} in ${rowCountText(o.rows)}`
  return o.rows === 1 ? '1 value looks unlike the rest' : `${o.rows.toLocaleString()} values look unlike the rest`
}

/** Rows of one observation, opened from a run's output. */
export interface OpenedObservation {
  observation: RunObservation
  datasetId: string
  columns: Column[]
}

interface Props {
  runId: string
  onOpen: (opened: OpenedObservation) => void
}

/**
 * After a successful run: what is still wrong in its output, against the
 * previous run, and what the steps fixed. Observations never block publishing.
 * Mount with the run ID as key, so one run's list never sits under another's.
 */
export function StillInOutput({ runId, onOpen }: Props) {
  const [result, setResult] = useState<RunObservations | null>(null)
  const [failed, setFailed] = useState(false)
  const [attempt, setAttempt] = useState(0)
  const [retrying, setRetrying] = useState(false)
  const headingRef = useRef<HTMLHeadingElement>(null)
  const retryRef = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    let current = true
    profilerApi.runObservations(runId)
      .then((next) => {
        if (!current) return
        if (retryRef.current && document.activeElement === retryRef.current) headingRef.current?.focus()
        setResult(next)
        setFailed(false)
        setRetrying(false)
      })
      .catch(() => { if (current) { setFailed(true); setRetrying(false) } })
    return () => { current = false }
  }, [runId, attempt])

  if (result && !result.applicable) return null
  const checking = retrying || (!result && !failed)
  const count = result?.still.length ?? 0

  return (
    <section aria-labelledby="still-in-output" className="border-t border-surface-border bg-surface-raised/80 px-4 py-1.5 text-xs">
      <div className="flex flex-wrap items-baseline gap-x-3">
        <h2 id="still-in-output" ref={headingRef} tabIndex={-1} className="rounded font-semibold text-gray-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand">
          Still in the output
        </h2>
        <p role="status" className="text-gray-300">
          {checking ? 'Checking the output…'
            : failed ? 'Couldn’t check the output.'
              : count === 0 ? 'No observations in the output.'
                : `${count} ${count === 1 ? 'observation' : 'observations'}`}
        </p>
        {failed && (
          <button ref={retryRef} type="button" className="btn-ghost border border-surface-border px-2 py-0.5 text-xs"
            aria-disabled={retrying}
            onClick={() => { if (!retrying) { setRetrying(true); setAttempt((n) => n + 1) } }}>Try again</button>
        )}
        {result?.comparisonFailed && <p className="text-gray-300">Couldn’t compare with the last file.</p>}
      </div>
      {result && (count > 0 || result.fixed.length > 0) && (
        <div className="max-h-32 overflow-y-auto">
          {count > 0 && (
            <ul aria-labelledby="still-in-output">
              {result.still.map((o) => {
                const text = `${columnName(o)} · ${countText(o)}`
                return (
                  <li key={observationId(o)} className="flex flex-wrap items-center gap-x-2 text-gray-200 [overflow-wrap:anywhere]">
                    <span>{text}</span>
                    {o.change && <span className="text-gray-400">· {CHANGE[o.change]}</span>}
                    <button type="button" className="btn-ghost px-1.5 py-0.5 text-xs" data-observation={observationId(o)}
                      aria-label={`View affected rows: ${text}`}
                      onClick={() => onOpen({ observation: o, datasetId: result.outputDatasetId!, columns: result.columns })}>
                      View affected rows
                    </button>
                  </li>
                )
              })}
            </ul>
          )}
          {result.fixed.length > 0 && (
            <details className="text-gray-300">
              <summary className="cursor-pointer rounded py-0.5">Fixed by your steps: {result.fixed.length}</summary>
              <ul className="pl-4">
                {result.fixed.map((o) => <li key={observationId(o)} className="[overflow-wrap:anywhere]">{columnName(o)} · {PHRASE[o.type]}</li>)}
              </ul>
            </details>
          )}
        </div>
      )}
    </section>
  )
}

/**
 * The open rows view, held only while contextKey is the one it was opened in,
 * so a new run or another point in the workflow never keeps stale rows.
 */
export function useOutputRows(contextKey: string) {
  const [held, setHeld] = useState<{ context: string; opened: OpenedObservation } | null>(null)
  if (held && held.context !== contextKey) setHeld(null)
  return {
    opened: held?.context === contextKey ? held.opened : null,
    open: (opened: OpenedObservation) => setHeld({ context: contextKey, opened }),
    dismiss: () => setHeld(null),
    /** Closes the rows and returns focus to the button that opened them. */
    back: () => {
      const id = held && observationId(held.opened.observation)
      setHeld(null)
      focusWhenShown(() => Array.from(document.querySelectorAll<HTMLElement>('[data-observation]'))
        .find((el) => el.getAttribute('data-observation') === id))
    },
  }
}

export function OutputRows({ opened, onBack }: { opened: OpenedObservation; onBack: () => void }) {
  const { observation: o, datasetId, columns } = opened
  const [gone, setGone] = useState(false)
  return <RowsView
    key={observationId(o)}
    heading={`Affected rows: ${columnName(o)} · ${PHRASE[o.type]}`}
    summary={(total) => `${rowCountText(total)} · Output of this run`}
    columns={columns}
    sourceKey={JSON.stringify([datasetId, o.type, o.column])}
    load={(offset, limit) => profilerApi.affectedRows(datasetId, o.type, o.column ?? '', offset, limit).catch((err: unknown) => {
      if (err instanceof ApiError && err.status === 404) setGone(true)
      throw err
    })}
    unavailableText={gone ? 'These rows are no longer available. Run again.' : undefined}
    backLabel="Back to results"
    onBack={onBack}
  />
}
