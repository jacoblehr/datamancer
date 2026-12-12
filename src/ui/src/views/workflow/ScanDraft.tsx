import { useState } from 'react'
import type { AssistResult } from '../../api/assist'
import { recipeApi, type RecipeDraft } from '../../api/recipes'
import { transformApi } from '../../api/transform'
import { Dialog } from '../../components/Dialog'
import type { DiffResult } from '../../types'
import { errorMessage } from '../../lib/errors'
import { AssistPanel } from './AssistPanel'
import { chosenSteps, defaultSelection, isExisting, previewSpec, type StepDraft } from './scanDraft'

/**
 * Drafts cleanup steps from the dataset's issue scan. Nothing is added until the
 * user previews and accepts; steps the scan cannot judge safe start unticked.
 */
export function ScanDraft({ datasetId, existing, onAdd }: { datasetId: string; existing: Set<string>; onAdd: (steps: StepDraft[]) => Promise<void> }) {
  const [draft, setDraft] = useState<RecipeDraft | null>(null)
  const [selected, setSelected] = useState<number[]>([])
  const [results, setResults] = useState<DiffResult[] | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [refinedBy, setRefinedBy] = useState('')
  const steps = draft?.steps ?? []
  const picked = chosenSteps(steps, selected)

  function close() {
    setDraft(null)
    setResults(null)
    setError('')
    setRefinedBy('')
  }
  function refined(result: AssistResult) {
    if (!draft) return
    setDraft({ ...draft, recipe: result.recipe, steps: result.steps, validation: result.validation })
    setSelected(defaultSelection(result.steps, existing))
    setResults(null)
    setRefinedBy(result.provider)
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

  return <>
    <button type="button" className="btn-ghost text-xs" disabled={busy} onClick={() => void open()}>Draft from scan</button>
    {error && !draft && <span role="alert" className="text-xs text-danger">{error}</span>}
    {draft && <Dialog open onClose={() => { if (!busy) close() }} title="Draft from scan"
      description="Steps proposed from the issues found in this snapshot. No cell values leave the app. Preview, then add the ones you want.">
      <div className="mt-3 space-y-2 text-xs">
        {refinedBy && <p role="status" className="text-gray-400">Refined by {refinedBy}. Preview before adding: these steps came from a model.</p>}
        {steps.length === 0 && <p>The scan found nothing to fix.</p>}
        {steps.map((step, index) => <label key={`${step.name}-${index}`} className="block">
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
        </label>)}
        {draft.review.length > 0 && <div>
          <p className="font-medium">Needs your decision (no step proposed)</p>
          <ul className="list-disc pl-4 text-gray-400">{draft.review.map((item, i) => <li key={i}>{item.reason}</li>)}</ul>
        </div>}
        {!draft.validation.valid && <p role="alert" className="text-danger">The draft did not validate: {draft.validation.errors[0]?.message}</p>}
        {error && <p role="alert" className="text-danger">{error}</p>}
        <AssistPanel datasetId={datasetId} onRefined={refined} />
        <div className="flex gap-2">
          <button type="button" className="btn-ghost" disabled={picked.length === 0 || busy} onClick={() => void review()}>Preview selected</button>
          <button type="button" className="btn-primary" disabled={!results || busy} onClick={() => void accept()}>Add selected {picked.length === 1 ? 'step' : 'steps'}</button>
        </div>
      </div>
    </Dialog>}
  </>
}
