import { useEffect, useRef } from 'react'
import type { DraftRecipe } from '../../api/workflow'
import { useToast } from '../../components/ToastProvider'
import { errorMessage } from '../../lib/errors'
import { useTabStore } from '../../store/tabStore'
import { useWorkflowStore } from '../../store/workflowStore'
import type { StepCursor, TransformSpec, WorkflowStep } from '../../types'

export function insertionIndex(steps: WorkflowStep[], cursor: StepCursor) {
  if (cursor.kind === 'input') return 0
  if (cursor.kind === 'end') return steps.length
  const sorted = [...steps].sort((a, b) => a.position - b.position)
  return sorted.findIndex((step) => step.id === cursor.stepId) + (cursor.kind === 'through' ? 1 : 0)
}

export function useStepMutations({ workflowId, steps, cursor, activeStepId, editing = true, onSelect, onClear }: {
  workflowId: string
  steps: WorkflowStep[]
  cursor: StepCursor
  activeStepId: string | undefined
  /** Whether the step editor is open. Closing it unsaved discards a blank step. */
  editing?: boolean
  onSelect: (step: WorkflowStep, edit: boolean) => void
  onClear: () => void
}) {
  const addStep = useWorkflowStore((s) => s.addStep)
  const removeStep = useWorkflowStore((s) => s.removeStep)
  const updateStep = useWorkflowStore((s) => s.updateStep)
  const toast = useToast()
  /** Runs a step mutation in the background and reports a failure. */
  function mutate(action: Promise<unknown>) {
    action.catch((err: unknown) => toast.error(errorMessage(err)))
  }

  // A step added blank (the + button) is removed again if the user closes the
  // editor, moves to another step, or leaves the workflow before configuring
  // it, so an empty step never stays in the recipe file or breaks the data view.
  const blankStepRef = useRef<string | null>(null)
  const stepsRef = useRef(steps)
  stepsRef.current = steps
  const discardBlank = useRef<() => boolean>(() => false)
  discardBlank.current = () => {
    const id = blankStepRef.current
    blankStepRef.current = null
    const step = id ? stepsRef.current.find((s) => s.id === id) : undefined
    if (!step || step.config?.op) return false
    mutate(removeStep(workflowId, step.id))
    return true
  }
  useEffect(() => {
    if (blankStepRef.current && blankStepRef.current !== activeStepId) discardBlank.current()
  }, [activeStepId])
  const onClearRef = useRef(onClear)
  onClearRef.current = onClear
  useEffect(() => {
    if (editing || !blankStepRef.current) return
    const wasActive = blankStepRef.current === activeStepId
    if (discardBlank.current() && wasActive) onClearRef.current()
    // Only the editor closing triggers this; activeStepId changes are handled above.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [editing])
  useEffect(() => () => { discardBlank.current() }, [])

  /** Removes a step and offers to put it back where it was. */
  async function removeStepWithUndo(stepId: string) {
    const ordered = [...steps].sort((x, y) => x.position - y.position)
    const index = ordered.findIndex((s) => s.id === stepId)
    const removed = ordered[index]
    const name = removed?.name ?? 'step'
    if (blankStepRef.current === stepId) blankStepRef.current = null
    await removeStep(workflowId, stepId)
    if (activeStepId === stepId) onClear()
    if (!removed) { toast.success(`Removed "${name}"`); return }
    toast.withAction(`Removed "${name}"`, {
      label: 'Undo',
      onClick: () => {
        if (useTabStore.getState().dirty[workflowId]) {
          toast.error('Save or discard your step changes before undoing.')
          return
        }
        const { type, name: stepName, config, enabled } = removed
        mutate(addStep(workflowId, { type, name: stepName, config }, index).then((restored) =>
          enabled ? undefined : updateStep(workflowId, restored.id, { enabled: false })))
      },
    })
  }

  function createStep(step: Partial<WorkflowStep>, insertAt?: number, expectedRecipe?: DraftRecipe) {
    return addStep(workflowId, { type: 'transform', enabled: true, ...step }, insertAt, expectedRecipe)
  }

  async function addNewStep(step: Partial<WorkflowStep>, insertAt?: number) {
    const created = await createStep(step, insertAt)
    if (!created.config?.op) {
      discardBlank.current()
      blankStepRef.current = created.id
    }
    onSelect(created, true)
    return created
  }

  /**
   * Adds steps right after the point the data view shows (the start for the
   * input, the end for the result), in order, then shows their result.
   */
  async function insertStepsAtCursor(drafts: { name: string; config: Record<string, unknown> }[]) {
    if (drafts.length === 0) return
    let index = insertionIndex(steps, cursor)
    let last: WorkflowStep | null = null
    for (const draft of drafts) {
      const created = await addStep(workflowId, { type: 'transform', enabled: true, ...draft }, index)
      index++
      last = created
    }
    if (last) onSelect(last, false)
    toast.success(`Added ${drafts.length} step${drafts.length === 1 ? '' : 's'}`)
  }

  /** From ProfileView "Apply fix": add a pre-configured step and open it. */
  async function handleApplyFix(spec: TransformSpec) {
    await addNewStep({
      name: `Fix: ${spec.op}${spec.column ? ` (${spec.column})` : ''}`,
      config: {
        column: spec.column,
        op: spec.op,
        ...(spec.params ? { params: spec.params } : {}),
        ...(spec.outputColumn ? { outputColumn: spec.outputColumn } : {}),
      },
    })
  }

  return { mutate, removeStepWithUndo, createStep, addNewStep, insertStepsAtCursor, handleApplyFix }
}
