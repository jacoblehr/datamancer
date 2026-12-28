import type { DiffSummary } from '../../types'
import type { DraftItem } from '../../api/recipes'
import type { TransformOp, TransformSpec } from '../../types'

export type StepDraft = { name: string; config: Record<string, unknown> }

/** Identifies a step on one column by what it does, so an existing step is recognised however it is named. */
export function stepKey(config: { op?: unknown; column?: unknown }): string {
  return `${String(config.op)}\u0000${typeof config.column === 'string' ? config.column : ''}`
}

/** Every op-and-column pair a saved step covers; a multi-column step covers each of its columns. */
export function coveredKeys(config: { op?: unknown; column?: unknown; columns?: unknown }): string[] {
  const columns = Array.isArray(config.columns) ? config.columns.filter((c): c is string => typeof c === 'string') : []
  if (typeof config.column === 'string') columns.push(config.column)
  return columns.length === 0 ? [stepKey(config)] : columns.map((column) => stepKey({ op: config.op, column }))
}

/** Whether the workflow already has a step doing what the draft step does. */
export function isExisting(step: DraftItem, existing: Set<string>): boolean {
  return step.config !== undefined && existing.has(stepKey(step.config))
}

/** Steps ticked by default: what the scan judged safe and the workflow does not already do. */
export function defaultSelection(steps: DraftItem[], existing: Set<string> = new Set()): number[] {
  return steps.flatMap((step, index) => (step.disabled || isExisting(step, existing) ? [] : [index]))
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

/** Preview counts cover the whole snapshot; a row-removing step changes no cell. */
export function previewCounts(summary: DiffSummary | undefined): string {
  const removed = summary?.removedRows ?? 0
  return `${summary?.changedRows ?? 0} changed rows${removed > 0 ? `, ${removed} removed` : ''} across the whole dataset`
}
