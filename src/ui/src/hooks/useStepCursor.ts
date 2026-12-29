import { useEffect, useRef, useState } from 'react'
import { workflowApi } from '../api/workflow'
import { useDatasetStore } from '../store/datasetStore'
import type { MaterializeResult, StepCursor, WorkflowStep } from '../types'
import { errorMessage } from '../lib/errors'

export interface StepCursorState {
  /** Dataset to show at the cursor; the input itself for the 'input' cursor. */
  datasetId: string | null
  result: MaterializeResult | null
  loading: boolean
  error: string | null
  /** Names the request: input, references, cursor and saved steps. */
  key: string
  /** datasetId answers this key; false while an earlier snapshot is still shown. */
  settled: boolean
}

/** Stable key: any saved step change or input change recomputes the cursor. */
function cursorKey(
  workflowId: string,
  steps: WorkflowStep[],
  inputId: string | null,
  references: Record<string, string>,
  cursor: StepCursor,
): string {
  const relevant = [...steps]
    .sort((a, b) => a.position - b.position)
    .map((s) => [s.id, s.enabled, s.position, s.config])
  return JSON.stringify([workflowId, inputId, references, cursor, relevant])
}

/** Ordered enabled steps, numbered from 1 the way the step list shows them. */
function stepNumber(steps: WorkflowStep[], stepId: string): number {
  const sorted = [...steps].sort((a, b) => a.position - b.position)
  return sorted.findIndex((s) => s.id === stepId) + 1
}

/** Human label for what the data view shows, e.g. "After step 3 · Trim names". */
export function describeCursor(cursor: StepCursor, steps: WorkflowStep[]): string {
  const find = (id: string) => steps.find((s) => s.id === id)
  switch (cursor.kind) {
    case 'input':
      return 'Input data'
    case 'end':
      return 'Result of all steps'
    case 'before': {
      const step = find(cursor.stepId)
      return step ? `Before step ${stepNumber(steps, step.id)} · ${step.name}` : 'Input data'
    }
    case 'through': {
      const step = find(cursor.stepId)
      return step ? `After step ${stepNumber(steps, step.id)} · ${step.name}` : 'Input data'
    }
  }
}

/**
 * Materializes the workflow's data at a step cursor so the grid, profile,
 * charts and transform preview all show data as it is at that point.
 */
export function useStepCursor(
  workflowId: string,
  steps: WorkflowStep[],
  inputId: string | null,
  references: Record<string, string>,
  cursor: StepCursor,
): StepCursorState {
  const rememberDataset = useDatasetStore((s) => s.rememberDataset)
  const key = cursorKey(workflowId, steps, inputId, references, cursor)
  const [state, setState] = useState<Omit<StepCursorState, 'key' | 'settled'> & { answers: string }>(
    { datasetId: null, result: null, loading: false, error: null, answers: '' })
  const latest = useRef(key)
  latest.current = key

  useEffect(() => {
    if (!inputId) {
      setState({ datasetId: null, result: null, loading: false, error: null, answers: key })
      return
    }
    if (cursor.kind === 'input') {
      setState({ datasetId: inputId, result: null, loading: false, error: null, answers: key })
      return
    }
    // Keep showing the previous data while the next cursor computes.
    setState((s) => ({ ...s, loading: true, error: null }))
    const requested = key
    const timer = setTimeout(() => {
      workflowApi.materialize(workflowId, inputId, cursor, references)
        .then((result) => {
          if (latest.current !== requested) return
          rememberDataset(result.dataset)
          setState({ datasetId: result.dataset.id, result, loading: false, error: null, answers: requested })
        })
        .catch((err) => {
          if (latest.current !== requested) return
          setState({ datasetId: null, result: null, loading: false, error: errorMessage(err), answers: requested })
        })
    }, 150)
    return () => clearTimeout(timer)
  }, [key]) // oxlint-disable-line react-hooks/exhaustive-deps

  const { answers, ...shown } = state
  return { ...shown, key, settled: answers === key && !shown.loading && !shown.error && shown.datasetId !== null }
}
