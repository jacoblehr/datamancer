import type { DraftRecipe } from '../../api/workflow'
import { useToast } from '../../components/ToastProvider'
import { errorMessage } from '../../lib/errors'
import { useTabStore } from '../../store/tabStore'
import { useWorkflowStore } from '../../store/workflowStore'
import type { StepCursor, TransformSpec, WorkflowStep } from '../../types'
import { focusAfterStepRemoved, focusStepWhenShown } from '../../components/focusStep'

export function insertionIndex(steps: WorkflowStep[], cursor: StepCursor) {
  if (cursor.kind === 'input') return 0
  if (cursor.kind === 'end') return steps.length
  const sorted = [...steps].sort((a, b) => a.position - b.position)
  return sorted.findIndex((step) => step.id === cursor.stepId) + (cursor.kind === 'through' ? 1 : 0)
}

export function useStepMutations({ workflowId, steps, cursor, activeStepId, onSelect, onClear }: {
  workflowId: string
  steps: WorkflowStep[]
  cursor: StepCursor
  activeStepId: string | undefined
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

  /** Removes a step and offers to put it back where it was. */
  async function removeStepWithUndo(stepId: string) {
    const ordered = [...steps].sort((x, y) => x.position - y.position)
    const index = ordered.findIndex((s) => s.id === stepId)
    const removed = ordered[index]
    const name = removed?.name ?? 'step'
    await removeStep(workflowId, stepId)
    focusAfterStepRemoved(stepId, (ordered[index + 1] ?? ordered[index - 1])?.id)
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

  /**
   * From a fix's Apply after its preview: add a pre-configured step where the
   * cursor shows its input (the same position the preview read), and open it.
   */
  async function handleApplyFix(spec: TransformSpec) {
    const created = await createStep({
      name: `Fix: ${spec.op}${spec.column ? ` (${spec.column})` : ''}`,
      config: {
        column: spec.column,
        op: spec.op,
        ...(spec.params ? { params: spec.params } : {}),
        ...(spec.outputColumn ? { outputColumn: spec.outputColumn } : {}),
      },
    }, insertionIndex(steps, cursor))
    toast.success(`Saved to ${useWorkflowStore.getState().byId[workflowId]?.name ?? 'the workflow'}`)
    onSelect(created, true)
    focusStepWhenShown(created.id)
  }

  return { mutate, removeStepWithUndo, createStep, insertStepsAtCursor, handleApplyFix }
}
