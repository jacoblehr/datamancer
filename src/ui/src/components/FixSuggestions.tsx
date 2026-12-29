import { useState } from 'react'
import { fixApi, type Diagnosis, type FixSuggestion } from '../api/fixes'
import { workflowApi } from '../api/workflow'
import { errorMessage } from '../lib/errors'
import { useWorkflowStore } from '../store/workflowStore'
import type { Run, WorkflowStep } from '../types'
import { focusStepWhenShown } from './focusStep'
import { indexBefore } from './fixPlacement'
import { FixPreviewDialog, specFromStepConfig } from './FixPreview'
import { useToast } from './ToastProvider'

/** Where a step goes before the failed step, and what that position reads: "Applies after step k: name." */
function placementFor(steps: WorkflowStep[], insertBeforeStepId: string | undefined): { at: number; note: string | null } {
  const at = indexBefore(steps, insertBeforeStepId)
  if (at <= 0) return { at, note: null }
  const sorted = [...steps].sort((a, b) => a.position - b.position)
  return { at, note: `Applies after step ${at}: ${sorted[at - 1].name}.` }
}

/**
 * Explains why a run failed and offers fixes, from what the run recorded. A
 * suggested step is previewed against the failed step's real input, and added
 * only when the user applies that preview; running again shows whether it worked.
 */
export function FixSuggestions({ run }: { run: Run }) {
  const [diagnosis, setDiagnosis] = useState<Diagnosis | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [added, setAdded] = useState<number[]>([])
  const [pending, setPending] = useState<{ index: number; suggestion: FixSuggestion } | null>(null)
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

  /** Opens the preview of one suggestion. */
  function review(index: number, suggestion: FixSuggestion) {
    if (!suggestion.step || placementFor(steps ?? [], suggestion.insertBeforeStepId).at < 0) return
    if (!run.inputDatasetId) {
      setError('This run has no recorded input, so the fix cannot be previewed.')
      return
    }
    setError('')
    setPending({ index, suggestion })
  }

  /** Builds the failed step's real input: the steps before it, run on the run's input. */
  async function readInput(beforeStepId: string): Promise<string> {
    // Steps before the failed one may compare against reference inputs; the run recorded which datasets those were.
    const references = Object.fromEntries(Object.entries(run.referenceInputs ?? {}).flatMap(([name, reference]) => reference.datasetId ? [[name, reference.datasetId] as const] : []))
    const input = await workflowApi.materialize(run.workflowId, run.inputDatasetId!, { kind: 'before', stepId: beforeStepId }, references)
    return input.dataset.id
  }

  async function applyPending() {
    const current = pending
    if (!current?.suggestion.step) return
    const { at } = placementFor(steps ?? [], current.suggestion.insertBeforeStepId)
    if (at < 0) throw new Error('The failed step is no longer in this workflow.')
    const step = current.suggestion.step
    const created = await addStep(run.workflowId, { type: 'transform', enabled: true, name: step.name, config: step.config }, at)
    setAdded((prev) => [...prev, current.index])
    setPending(null)
    focusStepWhenShown(created.id)
    toast.success(`Saved to ${useWorkflowStore.getState().byId[run.workflowId]?.name ?? 'the workflow'}. Run again to see whether it fixed the failure.`)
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
        const placed = suggestion.step ? placementFor(steps ?? [], suggestion.insertBeforeStepId).at >= 0 : false
        return <li key={i}>
          <p className="font-medium">{suggestion.title}</p>
          <p className="text-gray-400">{suggestion.explanation}</p>
          {suggestion.step && <button type="button" className="btn-ghost text-xs" disabled={busy || !placed || added.includes(i)} onClick={() => review(i, suggestion)}>
            {added.includes(i) ? 'Added' : 'Add this step before the failed step'}
          </button>}
          {suggestion.step && !placed && <span className="text-gray-400"> The failed step is no longer in this workflow.</span>}
        </li>
      })}
    </ol>
    {error && <p role="alert" className="text-danger">{error}</p>}
    {pending && <FixPreviewDialog
      target={{
        title: pending.suggestion.title,
        spec: specFromStepConfig(pending.suggestion.step!.config),
        inputDatasetId: run.inputDatasetId!,
        readInput: () => readInput(pending.suggestion.insertBeforeStepId!),
        placementNote: placementFor(steps ?? [], pending.suggestion.insertBeforeStepId).note,
        // An edit to any step can change what the failed step reads.
        revision: JSON.stringify((steps ?? []).map((step) => [step.id, step.position, step.enabled, step.config])),
      }}
      applyLabel="Apply step"
      onClose={() => setPending(null)}
      onApply={applyPending}
    />}
  </div>
}
