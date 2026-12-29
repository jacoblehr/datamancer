import { useEffect, useEffectEvent, useId, useRef, useState } from 'react'
import { transformApi } from '../api/transform'
import { Dialog } from './Dialog'
import { VisibleWhitespace } from './VisibleWhitespace'
import { createRequestTracker } from './requestTracking'
import { errorMessage } from '../lib/errors'
import type { DiffResult, TransformSpec } from '../types'

/** Rows sampled for the before/after comparison; counts cover the whole input. */
export const FIX_PREVIEW_SAMPLE_ROWS = 25

/** Changed sample pairs shown at most; the count above is over the whole input. */
const SAMPLE_PAIRS_MAX = 8

/** What one fix route will apply, and the real input it will read. Callers build it from live props on every render, so a change marks the preview stale. */
export interface FixPreviewTarget {
  /** Heading, e.g. "Trim whitespace in customer_id". */
  title: string
  spec: TransformSpec
  /** The dataset the new step will read: the real input at its position. With `readInput`, the dataset it is derived from. */
  inputDatasetId: string
  /** Builds the step's real input on each preview, when no dataset holds it yet. */
  readInput?: () => Promise<string>
  /** Changes when something else the preview depends on does, e.g. the steps before the position. */
  revision?: string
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

/** Rows the step changes over the whole input: edited, removed or added. */
function affectedRowCount(result: DiffResult): number {
  const { changedRows, removedRows, addedRows } = result.summary
  return changedRows + removedRows + addedRows
}

/**
 * One preview before any fix is applied: the change the step would make to
 * its real input, counted over the whole input. Nothing is saved here; Apply
 * runs `onApply` once, and Cancel or Escape leaves the workflow alone. Cancel
 * is the first control, so it takes initial focus.
 */
export function FixPreviewDialog({ target, applyLabel, onApply, onClose }: {
  target: FixPreviewTarget
  applyLabel: string
  onApply: () => Promise<void>
  onClose: () => void
}) {
  // The key covers everything the result depends on; a result for another key is stale.
  const key = JSON.stringify([target.inputDatasetId, target.spec, target.placementNote, target.revision])
  const [state, setState] = useState<PreviewState>({ key, status: 'loading' })
  const [applyError, setApplyError] = useState('')
  const [applying, setApplying] = useState(false)
  const statusId = useId()
  const trackerRef = useRef(createRequestTracker())
  // Blocks a second activation before React re-renders with `applying`.
  const applyingRef = useRef(false)
  // Set just before a successful apply: the step's own focus must survive the close.
  const appliedRef = useRef(false)

  async function run() {
    const tracker = trackerRef.current
    const token = tracker.begin()
    setState({ key, status: 'loading' })
    try {
      const inputId = target.readInput ? await target.readInput() : target.inputDatasetId
      if (!tracker.isCurrent(token)) return
      const result = await transformApi.preview(inputId, target.spec, FIX_PREVIEW_SAMPLE_ROWS)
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
  const stale = state.key !== key
  const affected = current?.status === 'ready' ? affectedRowCount(current.result) : null
  const totalRows = current?.status === 'ready' ? current.result.summary.totalRows : null
  // A step that only drops rows has nothing to compare cell by cell.
  const removedOnly = current?.status === 'ready' && current.result.summary.removedRows > 0 && affected === current.result.summary.removedRows
  const canApply = current?.status === 'ready' && affected !== null && affected > 0 && !applying

  // Why Apply is off, in words; the same text is announced and linked to the button.
  const statusText = stale ? 'The data changed. Preview again.'
    : current?.status === 'loading' ? 'Preparing preview…'
    : current?.status === 'error' ? 'Couldn’t preview this change.'
    : affected === 0 ? 'This step changes no rows.'
    : `${affected?.toLocaleString()} of ${totalRows?.toLocaleString()} rows will ${removedOnly ? 'be removed' : 'change'}.`

  async function apply() {
    if (applyingRef.current || !canApply) return
    applyingRef.current = true
    appliedRef.current = true
    setApplying(true)
    setApplyError('')
    try {
      await onApply()
    } catch {
      // The dialog stays open so the user can retry or cancel; nothing was saved.
      appliedRef.current = false
      setApplyError('Couldn’t apply the step. Nothing was changed.')
      applyingRef.current = false
      setApplying(false)
    }
  }

  return (
    <Dialog
      open
      onClose={() => { if (!applying) onClose() }}
      title={target.title}
      description="No changes have been applied."
      className="w-full max-w-2xl p-4"
      restoreFocus={() => !appliedRef.current}
    >
      {target.placementNote && <p className="mt-1 text-gray-400">{target.placementNote}</p>}
      <p id={statusId} className="mt-2 text-gray-300" role="status" aria-live="polite">{statusText}</p>
      {current?.status === 'error' && <p className="mt-1 text-danger" role="alert">{current.message}</p>}
      {current?.status === 'ready' && (removedOnly
        ? <RemovedSamples result={current.result} />
        : <PreviewSamples result={current.result} column={target.spec.column} />)}
      {applyError && <p className="mt-2 text-danger" role="alert">{applyError}</p>}
      <div className="mt-3 flex flex-wrap items-center justify-end gap-2">
        <button type="button" className="btn-ghost" disabled={applying} onClick={onClose}>Cancel</button>
        {(stale || current?.status === 'error') && (
          <button type="button" className="btn-ghost" disabled={current?.status === 'loading'} onClick={() => void run()}>
            {current?.status === 'error' ? 'Retry preview' : 'Preview again'}
          </button>
        )}
        {/* Off is focusable with aria-disabled and its reason linked, not the disabled attribute. */}
        <button type="button" className="btn-primary" aria-disabled={!canApply} aria-describedby={statusId} onClick={() => void apply()}>
          {applyLabel}
        </button>
      </div>
    </Dialog>
  )
}

/** Sampled rows whose value the step changes, shown before and after with spaces marked. */
function PreviewSamples({ result, column }: { result: DiffResult; column: string }) {
  const pairs = result.before.rows.map((row, index) => ({
    before: row[column],
    after: result.after.rows[index]?.[column],
  })).filter((pair) => pair.before !== pair.after)
  if (pairs.length === 0) {
    return <p className="mt-2 text-gray-400">None of the first {FIX_PREVIEW_SAMPLE_ROWS} rows change in this column. Changed rows are further down.</p>
  }
  return <table className="mt-2 w-full border-collapse text-left">
    <caption className="sr-only">Sampled rows that change: values before and after</caption>
    <thead><tr><th scope="col" className="border-b border-surface-border p-1.5 font-medium text-gray-400">before</th><th scope="col" className="border-b border-surface-border p-1.5 font-medium text-gray-400">after</th></tr></thead>
    <tbody>
      {pairs.slice(0, SAMPLE_PAIRS_MAX).map((pair, index) => <tr key={index}>
        <td className="p-1.5 font-mono text-gray-300"><SampleValue value={pair.before} /></td>
        <td className="p-1.5 font-mono text-gray-300"><SampleValue value={pair.after} /></td>
      </tr>)}
    </tbody>
  </table>
}

/** Sampled rows the step removes, every column shown. */
function RemovedSamples({ result }: { result: DiffResult }) {
  const captionId = useId()
  // The counts stand without the sample, so Apply stays available.
  if (!result.removed) return <p className="mt-2 text-gray-400">A sample of the removed rows isn’t available for this data.</p>
  const { columns } = result.removed
  const rows = result.removed.rows.slice(0, SAMPLE_PAIRS_MAX)
  return <>
    <p id={captionId} className="mt-2 text-gray-400">Sample of the rows that will be removed:</p>
    <div className="mt-1 overflow-x-auto">
      <table className="w-full border-collapse text-left" aria-labelledby={captionId}>
        <thead><tr>{columns.map((column) => <th key={column.name} scope="col" className="border-b border-surface-border p-1.5 font-medium text-gray-400">{column.name}</th>)}</tr></thead>
        <tbody>
          {rows.map((row, index) => <tr key={index}>
            {columns.map((column) => <td key={column.name} className="p-1.5 font-mono text-gray-300"><SampleValue value={row[column.name]} /></td>)}
          </tr>)}
        </tbody>
      </table>
    </div>
  </>
}

function SampleValue({ value }: { value: unknown }) {
  if (value == null) return <span className="text-gray-500">(empty)</span>
  return <span className="whitespace-pre"><VisibleWhitespace value={String(value)} /></span>
}
