import { workflowApi } from '../../api/workflow'
import type { InputBinding, Run } from '../../types'

const TERMINAL: Run['status'][] = ['succeeded', 'failed', 'cancelled']
const POLL_INTERVAL = 1000

export async function startRun(workflowId: string, inputFiles: Record<string, string>, binding: InputBinding, referenceBindings?: Record<string, InputBinding>): Promise<Run> {
  const matches = (key: string, approval: InputBinding) =>
    approval.status === 'ready' && !approval.problems?.length && approval.contractId === key && inputFiles[key] === approval.datasetId
  const refs = Object.entries(referenceBindings ?? {})
  if (!matches(binding.contractId, binding) || Object.keys(inputFiles).length !== refs.length + 1 ||
    refs.some(([key, approval]) => key === binding.contractId || !matches(key, approval))) {
    throw new Error('Review the schema mapping for each selected input before running.')
  }
  return workflowApi.run(workflowId, inputFiles, binding, referenceBindings)
}

export async function pollUntilDone(started: Run, onUpdate: (run: Run) => void, timeoutMs = 120_000): Promise<Run> {
  const deadline = Date.now() + timeoutMs
  let run = started
  while (!TERMINAL.includes(run.status)) {
    if (Date.now() > deadline) throw new Error('run timed out')
    await new Promise((resolve) => setTimeout(resolve, POLL_INTERVAL))
    run = await workflowApi.getRun(started.id)
    onUpdate(run)
  }
  return run
}
