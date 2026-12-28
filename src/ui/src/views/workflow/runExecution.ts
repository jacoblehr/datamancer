import { ApiError } from '../../api'
import { workflowApi } from '../../api/workflow'
import type { InputBinding, Run } from '../../types'

export const RUN_READ_TIMEOUT_MS = 10_000
export const RUN_SUBMIT_TIMEOUT_MS = 20_000
export const RUN_NORMAL_POLL_MS = 1000
export const RUN_SLOW_POLL_MS = 15_000
export const RUN_LONG_WAIT_MS = 120_000
export const RUN_ERROR_BACKOFF_MS = [1000, 2000, 4000, 8000, 16_000] as const

export function isLiveRun(run: Run): boolean {
  return run.status === 'pending' || run.status === 'running'
}

export function validRun(run: Run | undefined, workflowId: string, runId?: string): run is Run {
  return Boolean(run && typeof run.id === 'string' && run.id !== '' && run.workflowId === workflowId && (!runId || run.id === runId)
    && typeof run.startedAt === 'string' && run.metrics && (isLiveRun(run) || run.status === 'succeeded' || run.status === 'failed' || run.status === 'cancelled'))
}

export function isMissingRun(err: unknown): boolean {
  return err instanceof ApiError && (err.status === 404 || err.status === 410)
}

export function submitWasRejected(err: unknown): boolean {
  // A transport error, unreadable 2xx or server error does not prove rejection.
  return err instanceof ApiError && err.status >= 400 && err.status < 500 && err.status !== 408
}

export async function startRun(workflowId: string, inputFiles: Record<string, string>, binding: InputBinding, referenceBindings?: Record<string, InputBinding>): Promise<Run> {
  const matches = (key: string, approval: InputBinding) =>
    approval.status === 'ready' && !approval.problems?.length && approval.contractId === key && inputFiles[key] === approval.datasetId
  const refs = Object.entries(referenceBindings ?? {})
  if (!matches(binding.contractId, binding) || Object.keys(inputFiles).length !== refs.length + 1 ||
    refs.some(([key, approval]) => key === binding.contractId || !matches(key, approval))) {
    throw new ApiError(400, 'Review the schema mapping for each selected input before running.')
  }
  return workflowApi.run(workflowId, inputFiles, binding, referenceBindings, RUN_SUBMIT_TIMEOUT_MS)
}
