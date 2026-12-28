import { workflowApi } from '../../api/workflow'
import type { InputBinding, WorkflowStep } from '../../types'

/** Enabled named-reference steps request inputs; a fixed dataset doesn't. */
export function referenceInputIds(steps: WorkflowStep[]): string[] {
  const ids = new Set<string>()
  for (const step of steps) {
    if (!step.enabled || step.type !== 'transform' || !['join', 'union', 'compare', 'replace_from_input'].includes(String(step.config.op))) continue
    const params = step.config.params
    if (params && typeof params === 'object' && 'input' in params && typeof params.input === 'string' && params.input) {
      ids.add(params.input)
    }
  }
  return [...ids].sort()
}

/** The reference input a saved join or union names, with the dataset it was previewed against. */
export function previewedReference(config: WorkflowStep['config'] | undefined): { input: string; datasetId: string } | null {
  if (!config || !['join', 'union'].includes(String(config.op))) return null
  const params = (config.params ?? {}) as Record<string, unknown>
  const { input, dataset } = params
  return typeof input === 'string' && input && typeof dataset === 'string' && dataset ? { input, datasetId: dataset } : null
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

/**
 * A binding after the user picks a column for one expected name. The backend
 * recomputes every flag and collision on confirmation, so the binding goes
 * back to needing review with its problems cleared.
 */
export function remapBinding(binding: InputBinding, expectedName: string, actualName: string): InputBinding {
  return {
    ...binding,
    columnMappings: binding.columnMappings.map((m) =>
      m.expectedName === expectedName ? { ...m, actualName, missing: actualName === '', typeMismatch: false, reason: 'manual' } : m),
    status: 'needs_review',
    problems: [],
  }
}
