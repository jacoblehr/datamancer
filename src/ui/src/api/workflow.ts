import { invoke } from '@tauri-apps/api/core'
import { api, toApiError } from './index'
import type { Automation, AutomationSettings, ColumnContract, ColumnMapping, ReplacementDraft, DatasetSource, FindingRow, FindingsResponse, InboxApproval, InputBinding, MaterializeResult, Run, SourceRowsResponse, StepCursor, Workflow, WorkflowStep, Column, Row, PublishState } from '../types'

function normalizeFindingRow(row: FindingRow): FindingRow {
  const normalized = { ...row }
  const aliases: Array<[keyof FindingRow, string]> = [
    ['fieldResult', 'field_result'],
    ['rowCount', 'row_count'],
    ['expectedRowIds', 'expected_row_ids'],
    ['actualRowIds', 'actual_row_ids'],
    ['expectedRawKey', 'expected_raw_key'],
    ['actualRawKey', 'actual_raw_key'],
    ['expectedType', 'expected_type'],
    ['actualType', 'actual_type'],
  ]
  for (const [camelKey, wireKey] of aliases) {
    if (normalized[camelKey] === undefined && normalized[wireKey] !== undefined) {
      normalized[camelKey] = normalized[wireKey] as never
    }
  }
  return normalized
}

function normalizeFindingsResponse(response: FindingsResponse): FindingsResponse {
  return { ...response, page: { ...response.page, rows: (response.page.rows ?? []).map(normalizeFindingRow) } }
}

export type DraftRecipe = { version: number; fingerprint?: string }

/** The reference inputs chosen with a primary one, and any reviewed mappings for them. */
export type ReferenceSelections = Record<string, { datasetId: string; columnMappings?: ColumnMapping[] }>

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

  /** Appends a step, or inserts it at `insertAt`. */
  addStep(workflowId: string, step: Partial<WorkflowStep>, insertAt?: number, expectedRecipe?: DraftRecipe): Promise<WorkflowStep> {
    return api('POST', `/workflows/${workflowId}/steps`, { ...step, insertAt, expectedRecipe })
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

  previewReplacement(workflowId: string, datasetId: string, references: Record<string, string>, draftReplacement: ReplacementDraft): Promise<MaterializeResult> {
    return api('POST', `/workflows/${workflowId}/materialize`, { datasetId, references, draftReplacement })
  },

  saveReplacement(workflowId: string, referenceId: string, draft: ReplacementDraft, expectedRecipe?: DraftRecipe): Promise<Workflow> {
    return api('POST', `/workflows/${workflowId}/replacements`, { referenceId, ...draft, expectedRecipe })
  },

  /** Remember the datasets selected for the workflow's inputs (not a recipe change). */
  selectInputs(workflowId: string, inputs: Record<string, string>): Promise<Workflow> {
    return api('PUT', `/workflows/${workflowId}/inputs`, { inputs })
  },

  listRuns(workflowId: string, limit: number, before: string | null, options?: { status?: Run['status']; timeoutMs: number }): Promise<Run[]> {
    const cursor = before === null ? '' : `&before=${encodeURIComponent(before)}`
    const status = options?.status ? `&status=${options.status}` : ''
    return api('GET', `/workflows/${workflowId}/runs?limit=${limit}${cursor}${status}`, undefined, options?.timeoutMs)
  },

  async latestSuccessfulRun(workflowId: string): Promise<Run | null> {
    const [run] = await api<Run[]>('GET', `/workflows/${workflowId}/runs?limit=1&status=succeeded`)
    return run ?? null
  },

  /** Compute schema binding for a workflow + incoming dataset. */
  bind(workflowId: string, datasetId: string, columnMappings?: ColumnMapping[], inputId?: string, references?: ReferenceSelections): Promise<InputBinding> {
    return api('POST', '/bind', { workflowId, datasetId, ...(columnMappings ? { columnMappings } : {}), ...(inputId ? { inputId } : {}), ...(references && Object.keys(references).length ? { references } : {}) })
  },

  /** Kick off an async run. Returns immediately with a pending Run. */
  run(workflowId: string, inputFiles: Record<string, string>, binding?: InputBinding, referenceBindings?: Record<string, InputBinding>, timeoutMs?: number): Promise<Run> {
    return api('POST', `/workflows/${workflowId}/run`, { inputFiles, ...(binding ? { binding } : {}), ...(referenceBindings ? { referenceBindings } : {}) }, timeoutMs)
  },

  /** Write a run's self-contained HTML report to outputPath. */
  runReport(runId: string, outputPath: string, readiness = false): Promise<{ outputPath: string }> {
    return api('POST', `/runs/${runId}/report`, { outputPath, ...(readiness ? { readiness } : {}) })
  },

  /** Cancel a queued or running run. */
  cancelRun(runId: string, timeoutMs?: number): Promise<Run> {
    return api('POST', `/runs/${encodeURIComponent(runId)}/cancel`, undefined, timeoutMs)
  },

  getRun(runId: string, timeoutMs?: number): Promise<Run> {
    return api('GET', `/runs/${encodeURIComponent(runId)}`, undefined, timeoutMs)
  },

  findings(runId: string, stepId: string, filters: { category?: string; fieldResult?: string; field?: string; key?: Record<string, string>; offset?: number }): Promise<FindingsResponse> {
    const parts: string[] = []
    if (filters.category) parts.push(`category=${encodeURIComponent(filters.category)}`)
    if (filters.fieldResult) parts.push(`fieldResult=${encodeURIComponent(filters.fieldResult)}`)
    if (filters.field) parts.push(`field=${encodeURIComponent(filters.field)}`)
    if (filters.key) parts.push(`key=${encodeURIComponent(JSON.stringify(filters.key))}`)
    parts.push(`offset=${Math.max(0, filters.offset ?? 0)}`, 'limit=100')
    return api<FindingsResponse>('GET', `/runs/${encodeURIComponent(runId)}/compare/${encodeURIComponent(stepId)}/findings?${parts.join('&')}`).then(normalizeFindingsResponse)
  },

  sourceRows(runId: string, stepId: string, ids: string[], field?: string): Promise<SourceRowsResponse> {
    const query = new URLSearchParams({ ids: ids.join(',') })
    if (field) query.set('field', field)
    return api('GET', `/runs/${encodeURIComponent(runId)}/compare/${encodeURIComponent(stepId)}/source-rows?${query}`)
  },

  /** Write a compare step's findings to outputPath as canonical CSV (.csv) or JSON lines (.json). */
  exportFindings(runId: string, stepId: string, outputPath: string): Promise<{ outputPath: string }> {
    return api('POST', `/runs/${encodeURIComponent(runId)}/compare/${encodeURIComponent(stepId)}/export`, { outputPath })
  },

  publishState(workflowId: string, inputs: Record<string, string>): Promise<PublishState> {
    return api('POST', `/workflows/${encodeURIComponent(workflowId)}/publish-state`, { inputs }, 30_000)
  },

  /** Write the latest passing run's recorded output. The backend refuses any other run. */
  publish(workflowId: string, request: { runId: string; outputPath: string; replace: boolean; inputs: Record<string, string> }): Promise<PublishState & { failure?: { message: string; detail: string } }> {
    return api('POST', `/workflows/${encodeURIComponent(workflowId)}/publish`, request, 120_000)
  },

  /** Export a dataset to the given output path. */
  exportDataset(datasetId: string, outputPath: string): Promise<{ outputPath: string }> {
    return api('POST', '/export', { datasetId, outputPath })
  },

  /** Export a dataset to a structured file/database target. */
  exportDatasetToSource(datasetId: string, target: DatasetSource): Promise<{ target: DatasetSource }> {
    return api('POST', '/export', { datasetId, target })
  },

  /** The workflow as recipe YAML, as written to its recipe file. */
  async recipe(workflowId: string): Promise<string> {
    return (await api<{ recipe: string }>('GET', `/workflows/${encodeURIComponent(workflowId)}/recipe`)).recipe
  },

  /** Open a workflow's recipe file in the system's default editor. */
  async openRecipeFile(path: string): Promise<void> {
    try {
      await invoke('open_recipe_file', { path })
    } catch (reason) {
      throw toApiError(reason)
    }
  },

  /** Import a YAML recipe with a new workflow ID. */
  importWorkflow(filePath: string, projectId?: string): Promise<Workflow> {
    return api('POST', '/workflows/import', { filePath, ...(projectId ? { projectId } : {}) })
  },

  /** One page of the rows a failed check rejected, with their values for display. */
  checkSample(runId: string, page: { offset: number; limit: number }): Promise<{ positions: number[]; total: number; rows: Row[]; columns: Column[] }> {
    return api('GET', `/runs/${runId}/check-sample?rows=true&offset=${page.offset}&limit=${page.limit}`)
  },

  replayRun(runId: string, timeoutMs?: number): Promise<Run> {
    return api('POST', `/runs/${encodeURIComponent(runId)}/replay`, undefined, timeoutMs)
  },

  /** The workflow's watched folder, or null. */
  getAutomation(workflowId: string): Promise<Automation | null> {
    return api('GET', `/workflows/${workflowId}/automation`)
  },

  saveAutomation(workflowId: string, settings: AutomationSettings): Promise<Automation> {
    return api('PUT', `/workflows/${workflowId}/automation`, settings)
  },

  deleteAutomation(workflowId: string): Promise<void> {
    return api('DELETE', `/workflows/${workflowId}/automation`)
  },

  /** Queue a check for settled files that have not been attempted. */
  runAutomationNow(workflowId: string): Promise<{ accepted: true }> {
    return api('POST', `/workflows/${workflowId}/automation/run`)
  },

  retryAutomationJob(workflowId: string, jobId: string, approval?: InboxApproval): Promise<{ accepted: true }> {
    return api('POST', `/workflows/${workflowId}/automation/jobs/${jobId}/retry`, approval)
  },
}
