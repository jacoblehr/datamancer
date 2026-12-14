import { api } from './index'
import type { Automation, AutomationEvent, AutomationJob, AutomationSettings, ColumnContract, ColumnMapping, CorrectionDraft, DatasetSource, InboxApproval, InputBinding, MaterializeResult, Run, StepCursor, Workflow, WorkflowStep, WorkflowVersion } from '../types'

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

  /** Appends a step, or inserts it at `insertAt`, as one recipe version. */
  addStep(workflowId: string, step: Partial<WorkflowStep>, insertAt?: number): Promise<WorkflowStep> {
    return api('POST', `/workflows/${workflowId}/steps`, insertAt === undefined ? step : { ...step, insertAt })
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

  /**
   * Materialize the data a workflow produces from an input at a step cursor:
   * the raw input, the input to a step, the output of a step, or the output
   * of every enabled step. Earlier steps come from the step cache.
   */
  materialize(workflowId: string, datasetId: string, cursor: StepCursor, references?: Record<string, string>, toggleStepId?: string): Promise<MaterializeResult> {
    return api('POST', `/workflows/${workflowId}/materialize`, {
      datasetId,
      ...(toggleStepId ? { toggleStepId } : {}),
      ...(references && Object.keys(references).length ? { references } : {}),
      ...(cursor.kind === 'before' ? { beforeStepId: cursor.stepId } : {}),
      ...(cursor.kind === 'through' ? { throughStepId: cursor.stepId } : {}),
      ...(cursor.kind === 'end' ? { throughStepId: 'end' } : {}),
    })
  },

  previewCorrection(workflowId: string, datasetId: string, references: Record<string, string>, draftCorrection: CorrectionDraft): Promise<MaterializeResult> {
    return api('POST', `/workflows/${workflowId}/materialize`, { datasetId, references, draftCorrection })
  },

  saveCorrection(workflowId: string, referenceId: string, draft: CorrectionDraft): Promise<Workflow> {
    return api('POST', `/workflows/${workflowId}/corrections`, { referenceId, ...draft })
  },

  /** Remember the datasets selected for the workflow's inputs (not a recipe change). */
  selectInputs(workflowId: string, inputs: Record<string, string>): Promise<Workflow> {
    return api('PUT', `/workflows/${workflowId}/inputs`, { inputs })
  },

  listRuns(workflowId: string, limit: number, before: string | null): Promise<Run[]> {
    const cursor = before === null ? '' : `&before=${encodeURIComponent(before)}`
    return api('GET', `/workflows/${workflowId}/runs?limit=${limit}${cursor}`)
  },

  async latestSuccessfulRun(workflowId: string): Promise<Run | null> {
    const [run] = await api<Run[]>('GET', `/workflows/${workflowId}/runs?limit=1&status=succeeded`)
    return run ?? null
  },

  /** Compute schema binding for a workflow + incoming dataset. */
  bind(workflowId: string, datasetId: string, columnMappings?: ColumnMapping[], inputId?: string): Promise<InputBinding> {
    return api('POST', '/bind', { workflowId, datasetId, ...(columnMappings ? { columnMappings } : {}), ...(inputId ? { inputId } : {}) })
  },

  /** Kick off an async run. Returns immediately with a pending Run. */
  run(workflowId: string, inputFiles: Record<string, string>, binding?: InputBinding, referenceBindings?: Record<string, InputBinding>): Promise<Run> {
    return api('POST', `/workflows/${workflowId}/run`, { inputFiles, ...(binding ? { binding } : {}), ...(referenceBindings ? { referenceBindings } : {}) })
  },

  /** Write a run's self-contained HTML report to outputPath. */
  runReport(runId: string, outputPath: string): Promise<{ outputPath: string }> {
    return api('POST', `/runs/${runId}/report`, { outputPath })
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

  /** Import a YAML recipe with a new workflow ID. */
  importWorkflow(filePath: string, projectId?: string): Promise<Workflow> {
    return api('POST', '/workflows/import', { filePath, ...(projectId ? { projectId } : {}) })
  },

  checkSample(runId: string): Promise<{ positions: number[]; datasetId: string }> {
    return api('GET', `/runs/${runId}/check-sample`)
  },

  replayRun(runId: string): Promise<Run> {
    return api('POST', `/runs/${runId}/replay`)
  },

  /** The workflow's watched folder / schedule, or null. */
  getAutomation(workflowId: string): Promise<Automation | null> {
    return api('GET', `/workflows/${workflowId}/automation`)
  },

  saveAutomation(workflowId: string, settings: AutomationSettings): Promise<Automation> {
    return api('PUT', `/workflows/${workflowId}/automation`, settings)
  },

  deleteAutomation(workflowId: string): Promise<void> {
    return api('DELETE', `/workflows/${workflowId}/automation`)
  },

  /** Process settled files that have not been attempted. */
  runAutomationNow(workflowId: string): Promise<{ automation: Automation; events: AutomationEvent[] }> {
    return api('POST', `/workflows/${workflowId}/automation/run`)
  },

  retryAutomationJob(workflowId: string, jobId: string, approval?: InboxApproval): Promise<AutomationJob> {
    return api('POST', `/workflows/${workflowId}/automation/jobs/${jobId}/retry`, approval)
  },

  /** Saved versions of the workflow's recipe, newest first. */
  listVersions(workflowId: string): Promise<WorkflowVersion[]> {
    return api('GET', `/workflows/${workflowId}/versions`)
  },

  /** The YAML recipe as it was at a version. */
  versionRecipe(workflowId: string, version: number): Promise<{ version: number; recipe: string }> {
    return api('GET', `/workflows/${workflowId}/versions/${version}/recipe`)
  },

  /** Make an old version's steps and contracts current again (as a new version). */
  restoreVersion(workflowId: string, version: number, expectedVersion?: number): Promise<Workflow> {
    const query = expectedVersion === undefined ? '' : `?expectedVersion=${expectedVersion}`
    return api('POST', `/workflows/${workflowId}/versions/${version}/restore${query}`)
  },

  /** Export a workflow as a YAML recipe (.yaml or .yml). */
  exportWorkflow(id: string, outputPath: string): Promise<{ outputPath: string }> {
    return api('POST', `/workflows/${id}/export`, { outputPath })
  },
}
