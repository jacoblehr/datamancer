import type { WorkflowStep } from '../types'

/** Where to insert a step so it runs right before `stepId`, or -1 if that step is gone. */
export function indexBefore(steps: WorkflowStep[], stepId: string | undefined): number {
  if (!stepId) return -1
  return [...steps].sort((a, b) => a.position - b.position).findIndex((step) => step.id === stepId)
}
