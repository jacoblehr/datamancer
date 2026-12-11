import { beforeEach, describe, expect, it, vi } from 'vitest'
import { workflowApi } from '../../api/workflow'
import { useRunStore } from '../runStore'
import type { InputBinding, Run } from '../../types'

const binding: InputBinding = {
  datasetId: 'raw-input', contractId: 'customers', status: 'ready', confidence: 1, columnMappings: [],
}
const started: Run = {
  id: 'run', workflowId: 'workflow', inputFiles: { customers: 'raw-input' }, status: 'running', phase: 'validate',
  startedAt: new Date().toISOString(), metrics: { rowsIn: 0, rowsOut: 0, rowsChanged: 0, duration: 0, cacheHits: 0 },
}

describe('schema-bound run submission', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    useRunStore.setState({ runs: {}, activeRunId: null, isPolling: false })
  })

  it('keeps the captured raw input and approval in the request', async () => {
    const run = vi.spyOn(workflowApi, 'run').mockResolvedValue(started)
    await useRunStore.getState().startRun('workflow', { customers: 'raw-input' }, binding)
    expect(run).toHaveBeenCalledWith('workflow', { customers: 'raw-input' }, binding)
  })

  it('submits named approvals only for their corresponding selected snapshots', async () => {
    const run = vi.spyOn(workflowApi, 'run').mockResolvedValue(started)
    const files = { customers: 'raw-input', prices: 'look-up' }
    const prices = { ...binding, contractId: 'prices', datasetId: 'look-up' }
    await expect(useRunStore.getState().startRun('workflow', files, binding)).rejects.toThrow('Review')
    await expect(useRunStore.getState().startRun('workflow', files, binding, {
      prices: { ...prices, datasetId: 'last-month' },
    })).rejects.toThrow('Review')
    expect(run).not.toHaveBeenCalled()
    await useRunStore.getState().startRun('workflow', files, binding, { prices })
    expect(run).toHaveBeenCalledWith('workflow', files, binding, { prices })
  })

  it.each(['blocked', 'needs_review'] as const)('does not submit a %s mapping', async (status) => {
    const run = vi.spyOn(workflowApi, 'run').mockResolvedValue(started)
    await expect(useRunStore.getState().startRun('workflow', { customers: 'raw-input' }, { ...binding, status })).rejects.toThrow('Review')
    expect(run).not.toHaveBeenCalled()
  })

  it('does not reuse approval for an output or a different input', async () => {
    const run = vi.spyOn(workflowApi, 'run').mockResolvedValue(started)
    await expect(useRunStore.getState().startRun('workflow', { customers: 'cleaned-output' }, binding)).rejects.toThrow('Review')
    expect(run).not.toHaveBeenCalled()
  })
})
