import { api } from './index'
import type { ColumnContract, ColumnMapping, DatasetSource, InputBinding, Run, Workflow, WorkflowStep } from '../types'

export const workflowApi = {
  list(): Promise<Workflow[]> {
    return api('GET', '/workflows')
  },

  get(id: string): Promise<Workflow> {
    return api('GET', `/workflows/${id}`)
  },

  create(wf: Partial<Workflow>): Promise<Workflow> {
    return api('POST', '/workflows', wf)
  },

  update(id: string, wf: Partial<Workflow>): Promise<Workflow> {
    return api('PUT', `/workflows/${id}`, wf)
  },

  delete(id: string): Promise<void> {
    return api('DELETE', `/workflows/${id}`)
  },

  addStep(workflowId: string, step: Partial<WorkflowStep>): Promise<WorkflowStep> {
    return api('POST', `/workflows/${workflowId}/steps`, step)
  },

  removeStep(workflowId: string, stepId: string): Promise<void> {
    return api('DELETE', `/workflows/${workflowId}/steps/${stepId}`)
  },

  reorderStep(workflowId: string, stepId: string, position: number): Promise<Workflow> {
    return api('PUT', `/workflows/${workflowId}/steps/${stepId}/position`, { position })
  },

  updateStep(workflowId: string, stepId: string, patch: Partial<WorkflowStep>): Promise<Workflow> {
    return api('PUT', `/workflows/${workflowId}/steps/${stepId}`, patch)
  },

  /** Replace an input contract's columns (names, types, required, aliases). */
  updateContractSchema(workflowId: string, contractId: string, schema: ColumnContract[]): Promise<Workflow> {
    return api('PUT', `/workflows/${workflowId}/contracts/${contractId}/schema`, { schema })
  },

  listRuns(workflowId: string): Promise<Run[]> {
    return api('GET', `/workflows/${workflowId}/runs`)
  },

  /** Compute schema binding for a workflow + incoming dataset. */
  bind(workflowId: string, datasetId: string, columnMappings?: ColumnMapping[], inputId?: string): Promise<InputBinding> {
    return api('POST', '/bind', { workflowId, datasetId, ...(columnMappings ? { columnMappings } : {}), ...(inputId ? { inputId } : {}) })
  },

  /** Kick off an async run. Returns immediately with a pending Run. */
  run(workflowId: string, inputFiles: Record<string, string>, binding?: InputBinding, referenceBindings?: Record<string, InputBinding>): Promise<Run> {
    return api('POST', `/workflows/${workflowId}/run`, { inputFiles, ...(binding ? { binding } : {}), ...(referenceBindings ? { referenceBindings } : {}) })
  },

  getRun(runId: string): Promise<Run> {
    return api('GET', `/runs/${runId}`)
  },

  /** Export a dataset to the given output path. */
  exportDataset(datasetId: string, outputPath: string): Promise<{ outputPath: string }> {
    return api('POST', '/export', { datasetId, outputPath })
  },

  /** Export a dataset to a structured file/database target. */
  exportDatasetToSource(datasetId: string, target: DatasetSource): Promise<{ target: DatasetSource }> {
    return api('POST', '/export', { datasetId, target })
  },

  /** Import a YAML recipe or a legacy JSON workflow with a new ID. */
  importWorkflow(filePath: string, projectId?: string): Promise<Workflow> {
    return api('POST', '/workflows/import', { filePath, ...(projectId ? { projectId } : {}) })
  },

  /** Export a workflow as YAML for .yaml/.yml, or JSON for legacy callers. */
  exportWorkflow(id: string, outputPath: string): Promise<{ outputPath: string }> {
    return api('POST', `/workflows/${id}/export`, { outputPath })
  },
}
