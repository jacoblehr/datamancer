import { workflowApi, type ReferenceSelections } from '../../api/workflow'
import type { ColumnMapping, InputBinding, WorkflowStep } from '../../types'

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
  // The primary check sees the selected references: a column they also have
  // cannot be left out of the input.
  const selected = Object.fromEntries(references.map(([inputId, datasetId]) => [inputId, { datasetId }]))
  const bindings = [await workflowApi.bind(workflowId, primary, undefined, undefined, selected)]
  // Capture new contracts in sequence so each check reads the previous capture.
  for (const [inputId, datasetId] of references) {
    bindings.push(await workflowApi.bind(workflowId, datasetId, undefined, inputId))
  }
  return bindings
}

/**
 * Validate the mappings picked for one input. The primary is checked against
 * the references as reviewed, so it is checked again after a reference is.
 */
export async function confirmRunInput(workflowId: string, bindings: InputBinding[], index: number): Promise<InputBinding[]> {
  const selections = (all: InputBinding[]): ReferenceSelections =>
    Object.fromEntries(all.slice(1).map((b) => [b.contractId, { datasetId: b.datasetId, columnMappings: b.columnMappings }]))
  const current = bindings[index]!
  const checkPrimary = (all: InputBinding[], mappings?: ColumnMapping[]) =>
    workflowApi.bind(workflowId, all[0]!.datasetId, mappings, all[0]!.contractId, selections(all))
  const reviewed = index === 0
    ? await checkPrimary(bindings, current.columnMappings)
    : await workflowApi.bind(workflowId, current.datasetId, current.columnMappings, current.contractId)
  const next = bindings.map((b, i) => i === index ? reviewed : b)
  if (index > 0 && reviewed.status === 'ready') {
    // Keep the primary's reviewed mappings; an unreviewed one is matched afresh.
    const manual = next[0]!.columnMappings.some((m) => m.reason === 'manual')
    next[0] = await checkPrimary(next, manual ? next[0]!.columnMappings : undefined)
  }
  return next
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
