import { useCallback, useEffect, useRef, useState } from 'react'
import { workflowApi } from '../../api/workflow'
import { SELECTED_PRIMARY_INPUT, type Run, type Workflow } from '../../types'

export interface InputSelection {
  primary: string | null
  references: Record<string, string>
}

/**
 * The inputs a workflow starts with: what was last selected in the app, or
 * else the inputs of the latest successful run. Only datasets that still
 * exist (known IDs) are used, and references only for inputs the workflow
 * currently uses.
 */
export function initialSelection(
  workflow: Pick<Workflow, 'selectedInputs'>,
  runs: Run[],
  referenceIds: string[],
  known: (datasetId: string) => boolean,
): InputSelection {
  const saved = workflow.selectedInputs ?? {}
  const latest = runs.find((run) => run.status === 'succeeded')
  const fromRun: Record<string, string> = {}
  if (latest) {
    for (const [key, value] of Object.entries(latest.inputFiles ?? {})) {
      fromRun[referenceIds.includes(key) ? key : SELECTED_PRIMARY_INPUT] = value
    }
  }
  const pick = (key: string) => [saved[key], fromRun[key]].find((id) => id && known(id)) ?? null
  const references: Record<string, string> = {}
  for (const id of referenceIds) {
    const chosen = pick(id)
    if (chosen) references[id] = chosen
  }
  return { primary: pick(SELECTED_PRIMARY_INPUT), references }
}

/** Dataset IDs initialSelection could pick, to verify before choosing. */
function candidateIds(workflow: Pick<Workflow, 'selectedInputs'>, runs: Run[]): string[] {
  const latest = runs.find((run) => run.status === 'succeeded')
  return [...new Set([...Object.values(workflow.selectedInputs ?? {}), ...Object.values(latest?.inputFiles ?? {})])]
}

/**
 * Selected primary and reference inputs for a workflow, restored on open and
 * saved on change. `exists` checks that a remembered dataset still exists.
 */
export function useWorkflowInputs(
  workflow: Workflow | null,
  referenceIds: string[],
  exists: (datasetId: string) => Promise<boolean>,
) {
  const [selection, setSelection] = useState<InputSelection>({ primary: null, references: {} })
  const selectionRef = useRef(selection)
  const replaceSelection = useCallback((next: InputSelection) => {
    selectionRef.current = next
    setSelection(next)
  }, [])
  const [restored, setRestored] = useState(false)
  const restoredFor = useRef<string | null>(null)
  const workflowId = workflow?.id ?? null
  const existsRef = useRef(exists)
  existsRef.current = exists
  const referenceKey = referenceIds.join('\u0000')

  useEffect(() => {
    if (!workflow || restoredFor.current === workflow.id) return
    restoredFor.current = null
    setRestored(false)
    replaceSelection({ primary: null, references: {} })
    let current = true
    void (async () => {
      const runs = await workflowApi.listRuns(workflow.id).catch(() => [] as Run[])
      const ids = candidateIds(workflow, runs)
      const found = await Promise.all(ids.map((id) => existsRef.current(id).catch(() => false)))
      const known = new Set(ids.filter((_, i) => found[i]))
      if (!current) return
      restoredFor.current = workflow.id
      replaceSelection(initialSelection(workflow, runs, referenceIds, (id) => known.has(id)))
      setRestored(true)
    })()
    return () => { current = false }
  }, [workflowId, referenceKey, replaceSelection]) // oxlint-disable-line react-hooks/exhaustive-deps

  const select = useCallback((next: InputSelection) => {
    replaceSelection(next)
    if (!workflowId) return
    const inputs: Record<string, string> = { ...next.references }
    if (next.primary) inputs[SELECTED_PRIMARY_INPUT] = next.primary
    void workflowApi.selectInputs(workflowId, inputs).catch(() => { /* best effort: selection is a convenience */ })
  }, [workflowId, replaceSelection])

  const setPrimary = useCallback((datasetId: string | null) => {
    select({ ...selectionRef.current, primary: datasetId })
  }, [select])

  const setReference = useCallback((inputId: string, datasetId: string) => {
    const current = selectionRef.current
    select({ ...current, references: { ...current.references, [inputId]: datasetId } })
  }, [select])

  return { ...selection, restored, setPrimary, setReference }
}
