import type { DraftItem } from '../../api/recipes'
import type { TransformOp, TransformSpec } from '../../types'

export type StepDraft = { name: string; config: Record<string, unknown> }

/** Steps ticked by default: everything the scan judged safe. */
export function defaultSelection(steps: DraftItem[]): number[] {
  return steps.flatMap((step, index) => (step.disabled ? [] : [index]))
}

/** The steps to add for the chosen indexes, in draft order. */
export function chosenSteps(steps: DraftItem[], selected: number[]): StepDraft[] {
  return steps.flatMap((step, index) =>
    selected.includes(index) && step.config ? [{ name: step.name ?? String(step.config.op), config: step.config }] : [])
}

/** The preview request for a step; row-level steps have no column. */
export function previewSpec(step: StepDraft): TransformSpec {
  const { column, op, params } = step.config as { column?: string; op: TransformOp; params?: Record<string, unknown> }
  return { column: column ?? '', op, params }
}
