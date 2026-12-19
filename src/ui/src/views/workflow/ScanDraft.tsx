import { useState } from 'react'
import { Sparkles } from 'lucide-react'
import { recipeApi, type DraftItem, type RecipeDraft } from '../../api/recipes'
import { transformApi } from '../../api/transform'
import { Dialog } from '../../components/Dialog'
import type { DiffResult } from '../../types'
import { errorMessage } from '../../lib/errors'
import { chosenSteps, defaultSelection, isExisting, previewSpec, type StepDraft } from './scanDraftSteps'

/**
 * Suggest steps: drafts cleanup steps from the dataset's issue scan, with
 * the columns already chosen. Nothing is added until the user previews and
 * accepts; steps the scan cannot judge safe start unticked.
 */
export function ScanDraft({ datasetId, existing, onAdd }: { datasetId: string; existing: Set<string>; onAdd: (steps: StepDraft[]) => Promise<void> }) {
  const [draft, setDraft] = useState<RecipeDraft | null>(null)
  const [selected, setSelected] = useState<number[]>([])
  const [results, setResults] = useState<DiffResult[] | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const steps = draft?.steps ?? []
  const picked = chosenSteps(steps, selected)

  function close() {
    setDraft(null)
    setResults(null)
    setError('')
  }
  async function open() {
    setBusy(true)
    setError('')
    try {
      const next = await recipeApi.generate(datasetId)
      setDraft(next)
      setSelected(defaultSelection(next.steps, existing))
      setResults(null)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  async function review() {
    setBusy(true)
    setError('')
    try {
      setResults(await Promise.all(picked.map((step) => transformApi.preview(datasetId, previewSpec(step), 20))))
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  async function accept() {
    setBusy(true)
    setError('')
    try {
      await onAdd(picked)
      close()
    } catch (err) {
      setError(errorMessage(err))
      setResults(null)
    } finally {
      setBusy(false)
    }
  }

  const indexed = steps.map((step, index) => ({ step, index }))
  const fresh = indexed.filter(({ step }) => !isExisting(step, existing))
  const present = indexed.filter(({ step }) => isExisting(step, existing))
  function renderStep({ step, index }: { step: DraftItem; index: number }) {
    return <label key={`${step.name}-${index}`} className="block">
      <span className="flex items-center gap-2">
        <input type="checkbox" checked={selected.includes(index)} disabled={busy} onChange={(event) => {
          setSelected(event.target.checked ? [...selected, index] : selected.filter((i) => i !== index))
          setResults(null)
        }} />
        {step.name}{isExisting(step, existing) ? <em className="text-gray-400"> (already in this workflow)</em> : step.disabled && <em className="text-gray-400"> (off by default)</em>}
      </span>
      {step.reason && <span className="block text-gray-400">{step.reason}</span>}
      {results && selected.includes(index) && <span className="block text-gray-400">
        {results[picked.findIndex((p) => p.name === step.name && p.config === step.config)]?.summary.changedRows ?? 0} changed rows in the first 20 rows
      </span>}
    </label>
  }

  return <>
    <button type="button" className="btn-ghost gap-1.5 whitespace-nowrap px-2 py-0.5 text-xs" disabled={busy} onClick={() => void open()}
      aria-label="Suggest steps" title="Propose cleanup steps from the issues found in this data">
      {/* A short label in a narrow data pane, so the cursor label keeps its room; never icon-only. */}
      <Sparkles size={12} className="text-brand" aria-hidden />
      <span className="@3xl:hidden">Suggest</span><span className="hidden @3xl:inline">Suggest steps</span>
    </button>
    {error && !draft && <span role="alert" className="text-xs text-danger">{error}</span>}
    {draft && <Dialog open onClose={() => { if (!busy) close() }} title="Suggest steps"
      description="Steps proposed from the issues found in this snapshot. No cell values leave the app. Preview, then add the ones you want.">
      <div className="mt-3 space-y-2 text-xs">
        {steps.length === 0 && <p>The scan found nothing to fix.</p>}
        {fresh.length === 0 && steps.length > 0 && <p className="text-gray-300">Nothing new to add: every proposed step is already in this workflow.</p>}
        {fresh.map(renderStep)}
        {/* Steps the workflow already has stay available (a second pass can be wanted) but out of the way. */}
        {present.length > 0 && <details>
          <summary className="cursor-pointer text-gray-400">Already in this workflow ({present.length})</summary>
          <div className="mt-2 space-y-2 pl-1">{present.map(renderStep)}</div>
        </details>}
        {draft.review.length > 0 && <div>
          <p className="font-medium">Needs your decision (no step proposed)</p>
          <ul className="list-disc pl-4 text-gray-400">{draft.review.map((item, i) => <li key={i}>{item.reason}</li>)}</ul>
        </div>}
        {!draft.validation.valid && <p role="alert" className="text-danger">The draft did not validate: {draft.validation.errors[0]?.message}</p>}
        {error && <p role="alert" className="text-danger">{error}</p>}
        <div className="flex gap-2">
          <button type="button" className="btn-ghost mr-auto" disabled={busy} onClick={close}>Cancel</button>
          <button type="button" className="btn-secondary" disabled={picked.length === 0 || busy} onClick={() => void review()}>Preview selected</button>
          <button type="button" className="btn-primary" disabled={!results || busy} onClick={() => void accept()}>Add selected {picked.length === 1 ? 'step' : 'steps'}</button>
        </div>
      </div>
    </Dialog>}
  </>
}
