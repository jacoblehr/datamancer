import { workflowApi } from '../../api/workflow'
import type { InputBinding, WorkflowStep } from '../../types'

/** Enabled named-reference steps request inputs; a fixed dataset doesn't. */
export function referenceInputIds(steps: WorkflowStep[]): string[] {
  const ids = new Set<string>()
  for (const step of steps) {
    if (!step.enabled || step.type !== 'transform' || !['join', 'union', 'apply_corrections'].includes(String(step.config.op))) continue
    const params = step.config.params
    if (params && typeof params === 'object' && 'input' in params && typeof params.input === 'string' && params.input) {
      ids.add(params.input)
    }
  }
  return [...ids].sort()
}

export async function checkRunInputs(workflowId: string, primary: string, references: ReadonlyArray<readonly [string, string]>): Promise<InputBinding[]> {
  if (references.some(([, datasetId]) => !datasetId)) throw new Error('Select a dataset for each reference input before running.')
  const bindings = [await workflowApi.bind(workflowId, primary)]
  // Capture new contracts in sequence so each check reads the previous capture.
  for (const [inputId, datasetId] of references) {
    bindings.push(await workflowApi.bind(workflowId, datasetId, undefined, inputId))
  }
  return bindings
}
