import { afterEach, describe, expect, it, vi } from 'vitest'
import { workflowApi } from '../../api/workflow'
import { pollUntilDone, startRun } from './runExecution'
import type { InputBinding, Run } from '../../types'

const binding: InputBinding = {
  datasetId: 'raw-input', contractId: 'customers', status: 'ready', confidence: 1, columnMappings: [],
}
const started: Run = {
  id: 'run', workflowId: 'workflow', inputFiles: { customers: 'raw-input' }, status: 'running', phase: 'validate',
  startedAt: new Date().toISOString(), metrics: { rowsIn: 0, rowsOut: 0, rowsChanged: 0, duration: 0, cacheHits: 0 },
}

afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
})

describe('schema-bound run submission', () => {

  it('keeps the captured raw input and approval in the request', async () => {
    const run = vi.spyOn(workflowApi, 'run').mockResolvedValue(started)
    await expect(startRun('workflow', { customers: 'raw-input' }, binding)).resolves.toEqual(started)
    expect(run).toHaveBeenCalledWith('workflow', { customers: 'raw-input' }, binding, undefined)
  })

  it('submits named approvals only for their corresponding selected snapshots', async () => {
    const run = vi.spyOn(workflowApi, 'run').mockResolvedValue(started)
    const files = { customers: 'raw-input', prices: 'look-up' }
    const prices = { ...binding, contractId: 'prices', datasetId: 'look-up' }
    await expect(startRun('workflow', files, binding)).rejects.toThrow('Review')
    await expect(startRun('workflow', files, binding, {
      prices: { ...prices, datasetId: 'last-month' },
    })).rejects.toThrow('Review')
    expect(run).not.toHaveBeenCalled()
    await startRun('workflow', files, binding, { prices })
    expect(run).toHaveBeenCalledWith('workflow', files, binding, { prices })
  })

  it.each(['blocked', 'needs_review'] as const)('does not submit a %s mapping', async (status) => {
    const run = vi.spyOn(workflowApi, 'run').mockResolvedValue(started)
    await expect(startRun('workflow', { customers: 'raw-input' }, { ...binding, status })).rejects.toThrow('Review')
    expect(run).not.toHaveBeenCalled()
  })

  it('does not reuse approval for an output or a different input', async () => {
    const run = vi.spyOn(workflowApi, 'run').mockResolvedValue(started)
    await expect(startRun('workflow', { customers: 'cleaned-output' }, binding)).rejects.toThrow('Review')
    expect(run).not.toHaveBeenCalled()
  })
})

describe('workflow run polling', () => {
  it.each(['succeeded', 'failed', 'cancelled'] as const)('does not fetch an already %s run', async (status) => {
    const getRun = vi.spyOn(workflowApi, 'getRun')
    const update = vi.fn()
    const terminal = { ...started, status }
    await expect(pollUntilDone(terminal, update)).resolves.toBe(terminal)
    expect(getRun).not.toHaveBeenCalled()
    expect(update).not.toHaveBeenCalled()
  })

  it('reports updates and returns the final run', async () => {
    vi.useFakeTimers()
    const completed = { ...started, status: 'succeeded' } as const
    const getRun = vi.spyOn(workflowApi, 'getRun').mockResolvedValueOnce(started).mockResolvedValueOnce(completed)
    const update = vi.fn()
    const result = pollUntilDone(started, update)
    await vi.advanceTimersByTimeAsync(2000)
    await expect(result).resolves.toBe(completed)
    expect(getRun.mock.calls).toEqual([[started.id], [started.id]])
    expect(update.mock.calls).toEqual([[started], [completed]])
  })

  it('stops polling after the deadline', async () => {
    vi.useFakeTimers()
    const getRun = vi.spyOn(workflowApi, 'getRun').mockResolvedValue(started)
    const rejection = expect(pollUntilDone(started, vi.fn(), 500)).rejects.toThrow('run timed out')
    await vi.advanceTimersByTimeAsync(2000)
    await rejection
    expect(getRun).toHaveBeenCalledTimes(1)
  })
})
