import { useRef, useState, useEffect, useEffectEvent } from 'react'
import { transformApi } from '../api/transform'
import { Dialog } from './Dialog'
import { VisibleWhitespace } from './VisibleWhitespace'
import { createRequestTracker } from './requestTracking'
import { errorMessage } from '../lib/errors'
import type { DiffResult, TransformSpec } from '../types'

/** Rows sampled for the before/after comparison; counts cover the whole input. */
export const FIX_PREVIEW_SAMPLE_ROWS = 25

/** What one fix route will apply, and the real input it will read. */
export interface FixPreviewTarget {
  /** Heading, e.g. "Trim whitespace in customer_id". */
  title: string
  spec: TransformSpec
  /** The dataset the new step will read: the real input at its position. */
  inputDatasetId: string
  /** "Applies after step 2: Trim names." or null when the step goes first. */
  placementNote: string | null
}

/** Maps a saved-step config (as the workflow editor stores it) to the spec the preview runs. */
export function specFromStepConfig(config: Record<string, unknown>): TransformSpec {
  const column = typeof config.column === 'string' ? config.column : ''
  const op = typeof config.op === 'string' ? config.op : ''
  const outputColumn = typeof config.outputColumn === 'string' ? config.outputColumn : undefined
  const params = config.params && typeof config.params === 'object' ? config.params as Record<string, unknown> : undefined
  return { column, op, ...(params ? { params } : {}), ...(outputColumn ? { outputColumn } : {}) } as TransformSpec
}

type PreviewState =
  | { key: string; status: 'loading' }
  | { key: string; status: 'ready'; result: DiffResult }
  | { key: string; status: 'error'; message: string }

/**
 * One preview before any fix is applied: the change the step would make to
 * its real input, counted over the whole input. Nothing is saved here;
 * Apply runs `onApply` once, and Cancel or Escape leaves the workflow alone.
 */
export function FixPreviewDialog({ target, applyLabel, onApply, onClose }: {
  target: FixPreviewTarget
  applyLabel: string
  onApply: () => Promise<void>
  onClose: () => void
}) {
  // The key covers everything the result depends on; a result for another key is stale.
  const key = JSON.stringify([target.inputDatasetId, target.spec, target.placementNote])
  const [state, setState] = useState<PreviewState>({ key, status: 'loading' })
  const [applyError, setApplyError] = useState('')
  const [applying, setApplying] = useState(false)
  const trackerRef = useRef(createRequestTracker())
  // Blocks a second activation before React re-renders with `applying`.
  const applyingRef = useRef(false)

  async function run() {
    const tracker = trackerRef.current
    const token = tracker.begin()
    setState({ key, status: 'loading' })
    try {
      const result = await transformApi.preview(target.inputDatasetId, target.spec, FIX_PREVIEW_SAMPLE_ROWS)
      if (tracker.isCurrent(token)) setState({ key, status: 'ready', result })
    } catch (err) {
      if (tracker.isCurrent(token)) setState({ key, status: 'error', message: errorMessage(err) })
    }
  }
  const runFirst = useEffectEvent(run)
  useEffect(() => {
    void runFirst()
    const tracker = trackerRef.current
    return () => tracker.invalidate()
  }, [])

  const current = state.key === key ? state : null
  // A dedup removes rows and a fill can add them; both count as rows the step changes.
  const changedRows = current?.status === 'ready' ? affectedRowCount(current.result) : null
  const canApply = current?.status === 'ready' && changedRows !== null && changedRows > 0 && !applying
  const disabledReason = !current || current.status === 'loading' ? 'Preparing preview…'
    : current.status === 'error' ? 'Couldn’t preview this change.'
    : state.key !== key ? 'The data changed. Preview again.'
    : changedRows === 0 ? 'This step changes no rows.'
    : null

  async function apply() {
    if (applyingRef.current || !canApply) return
    applyingRef.current = true
    setApplying(true)
    setApplyError('')
    try {
      await onApply()
    } catch {
      // The dialog stays open so the user can retry or cancel; nothing was saved.
      setApplyError('Couldn’t apply the step. Nothing was changed.')
      applyingRef.current = false
      setApplying(false)
    }
  }

  return (
    <Dialog open onClose={() => { if (!applying) onClose() }} title={target.title} description="No changes have been applied." className="w-full max-w-2xl p-4">
      {target.placementNote && <p className="mt-1 text-gray-400">{target.placementNote}</p>}
      <p className="mt-2 text-gray-400" role="status" aria-live="polite">
        {current?.status === 'loading' && 'Preparing preview…'}
        {current?.status === 'error' && 'Couldn’t preview this change.'}
        {state.key !== key && 'The data changed. Preview again.'}
        {current?.status === 'ready' && changedRows !== null && (changedRows === 0
          ? 'This step changes no rows.'
          : `${changedRows.toLocaleString()} of ${current.result.summary.totalRows.toLocaleString()} rows will change.`)}
      </p>
      {current?.status === 'error' && <p className="mt-1 text-danger" role="alert">{current.message}</p>}
      {current?.status === 'ready' && <PreviewSamples result={current.result} column={target.spec.column} />}
      {applyError && <p className="mt-2 text-danger" role="alert">{applyError}</p>}
      <div className="mt-3 flex flex-wrap items-center justify-end gap-2">
        {disabledReason && <span className="mr-auto text-gray-400">{disabledReason}</span>}
        {(state.key !== key || current?.status === 'error') && (
          <button type="button" className="btn-ghost" disabled={current?.status === 'loading'} onClick={() => void run()}>
            {current?.status === 'error' ? 'Retry preview' : 'Preview again'}
          </button>
        )}
        <button type="button" className="btn-ghost" disabled={applying} onClick={onClose}>Cancel</button>
        <button type="button" className="btn-primary" aria-disabled={!canApply} disabled={!canApply} onClick={() => void apply()}>
          {applyLabel}
        </button>
      </div>
    </Dialog>
  )
}

/** Rows the step changes over the whole input: edited, removed or added. */
function affectedRowCount(result: DiffResult): number {
  const { changedRows, removedRows, addedRows } = result.summary
  return changedRows + removedRows + addedRows
}

/** Sampled rows whose value the step changes, shown before and after with spaces marked. */
function PreviewSamples({ result, column }: { result: DiffResult; column: string }) {
  const pairs = result.before.rows.map((row, index) => ({
    before: row[column],
    after: result.after.rows[index]?.[column],
  })).filter((pair) => pair.before !== pair.after)
  if (pairs.length === 0) {
    return <p className="mt-2 text-gray-400">None of the first {FIX_PREVIEW_SAMPLE_ROWS} rows change. Changed rows are further down.</p>
  }
  return <table className="mt-2 w-full border-collapse text-left">
    <caption className="sr-only">Sampled rows that change: values before and after</caption>
    <thead><tr><th className="border-b border-surface-border p-1.5 font-medium text-gray-400">before</th><th className="border-b border-surface-border p-1.5 font-medium text-gray-400">after</th></tr></thead>
    <tbody>
      {pairs.slice(0, 8).map((pair, index) => <tr key={index}>
        <td className="p-1.5 font-mono text-gray-300"><SampleValue value={pair.before} /></td>
        <td className="p-1.5 font-mono text-gray-300"><SampleValue value={pair.after} /></td>
      </tr>)}
    </tbody>
  </table>
}

function SampleValue({ value }: { value: unknown }) {
  if (value == null) return <span className="text-gray-500">(empty)</span>
  return <span className="whitespace-pre"><VisibleWhitespace value={String(value)} /></span>
}
