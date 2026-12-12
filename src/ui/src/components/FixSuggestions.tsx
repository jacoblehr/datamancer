import { useState } from 'react'
import { fixApi, type Diagnosis, type FixSuggestion } from '../api/fixes'
import { errorMessage } from '../lib/errors'
import { useWorkflowStore } from '../store/workflowStore'
import type { Run } from '../types'
import { indexBefore } from './fixPlacement'
import { useToast } from './ToastProvider'

/**
 * Explains why a run failed and offers fixes, from what the run recorded. A
 * suggested step is added only when the user chooses to, in front of the step
 * that failed; running again shows whether it worked.
 */
export function FixSuggestions({ run }: { run: Run }) {
  const [diagnosis, setDiagnosis] = useState<Diagnosis | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [added, setAdded] = useState<number[]>([])
  const steps = useWorkflowStore((state) => state.byId[run.workflowId]?.steps)
  const addStep = useWorkflowStore((state) => state.addStep)
  const toast = useToast()

  async function load() {
    setBusy(true)
    setError('')
    try {
      setDiagnosis(await fixApi.forRun(run.id))
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  async function add(index: number, suggestion: FixSuggestion) {
    const step = suggestion.step
    const at = indexBefore(steps ?? [], suggestion.insertBeforeStepId)
    if (!step || at < 0) return
    setBusy(true)
    setError('')
    try {
      await addStep(run.workflowId, { type: 'transform', enabled: true, name: step.name, config: step.config }, at)
      setAdded([...added, index])
      toast.success(`Added "${step.name}". Run again to see whether it fixed the failure.`)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  if (!diagnosis) {
    return <>
      <button type="button" className="btn-ghost text-xs" disabled={busy} onClick={() => void load()}>Suggest a fix</button>
      {error && <p role="alert" className="text-danger">{error}</p>}
    </>
  }
  return <div className="space-y-2 rounded border border-gray-700 p-2" aria-label="Suggested fixes">
    <p>{diagnosis.summary}</p>
    {diagnosis.evidence.length > 0 && <ul className="list-disc pl-4 text-gray-400">
      {diagnosis.evidence.map((line, i) => <li key={i}>{line}</li>)}
    </ul>}
    <ol className="space-y-2">
      {diagnosis.suggestions.map((suggestion, i) => {
        const placed = suggestion.step ? indexBefore(steps ?? [], suggestion.insertBeforeStepId) >= 0 : false
        return <li key={i}>
          <p className="font-medium">{suggestion.title}</p>
          <p className="text-gray-400">{suggestion.explanation}</p>
          {suggestion.step && <button type="button" className="btn-ghost text-xs" disabled={busy || !placed || added.includes(i)} onClick={() => void add(i, suggestion)}>
            {added.includes(i) ? 'Added' : 'Add this step before the failed step'}
          </button>}
          {suggestion.step && !placed && <span className="text-gray-400"> The failed step is no longer in this workflow.</span>}
        </li>
      })}
    </ol>
    {error && <p role="alert" className="text-danger">{error}</p>}
  </div>
}
