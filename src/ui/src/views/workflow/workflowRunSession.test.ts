import { afterEach, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest'
import { ApiError } from '../../api'
import { workflowApi } from '../../api/workflow'
import type { Run } from '../../types'
import { RUN_READ_TIMEOUT_MS } from './runExecution'
import { runControlsLocked, workflowRunSession } from './workflowRunSession'

let workflowId: string
let sequence = 0
let detach: (() => void) | undefined
let list: MockInstance<typeof workflowApi.listRuns>
let read: MockInstance<typeof workflowApi.getRun>
const inputFiles = { primary: 'input' }
const submission = { inputFiles, binding: { contractId: 'primary', datasetId: 'input', status: 'ready' as const, confidence: 1, columnMappings: [] } }

function record(status: Run['status'], id = 'run-id'): Run {
  return { id, workflowId, status, phase: 'parse', metrics: { rowsIn: 0, rowsOut: 0, duration: 0 }, startedAt: new Date().toISOString(), inputFiles }
}

beforeEach(() => {
  vi.useFakeTimers()
  workflowId = `workflow-${++sequence}`
  list = vi.spyOn(workflowApi, 'listRuns').mockResolvedValue([])
  read = vi.spyOn(workflowApi, 'getRun').mockResolvedValue(record('pending'))
})
afterEach(() => {
  detach?.()
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

async function open() {
  const session = workflowRunSession(workflowId)
  detach = session.getState().attach()
  await vi.advanceTimersByTimeAsync(0)
  return session
}

async function start(session: ReturnType<typeof workflowRunSession>, run = record('pending')) {
  await session.getState().submit('input-context', submission, { start: async () => run })
}

const unavailable = new ApiError(503, 'offline')

describe('workflow run status', () => {
  it('tracks a three-minute queue without unlocking or inventing an outcome', async () => {
    const session = await open()
    await start(session)
    await vi.advanceTimersByTimeAsync(180_000)
    expect(session.getState().tracking.kind).toBe('slow')
    expect(runControlsLocked(session.getState().tracking.kind)).toBe(true)
    expect(session.getState().tracking.run?.status).toBe('pending')
    expect(read).toHaveBeenLastCalledWith('run-id', RUN_READ_TIMEOUT_MS)
  })

  it('backs off after read failures and resets the backoff on a good record', async () => {
    const session = await open()
    read.mockRejectedValueOnce(unavailable).mockRejectedValueOnce(unavailable)
      .mockResolvedValueOnce(record('running')).mockRejectedValueOnce(unavailable)
    await start(session)
    await vi.advanceTimersByTimeAsync(3999)
    expect(session.getState().tracking.kind).toBe('reconnecting')
    expect(read).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(1)
    expect(session.getState().tracking.kind).toBe('progress')
    await vi.advanceTimersByTimeAsync(1999)
    expect(read).toHaveBeenCalledTimes(4)
    expect(session.getState().tracking.kind).toBe('reconnecting')
    read.mockResolvedValue(record('succeeded'))
    await vi.advanceTimersByTimeAsync(1)
    expect(session.getState().tracking).toMatchObject({ kind: 'terminal', run: { status: 'succeeded' } })
  })

  it('stays unknown after retries, prevents another POST, and recovers on the slow poll', async () => {
    const session = await open()
    read.mockRejectedValue(unavailable)
    await start(session)
    await vi.advanceTimersByTimeAsync(40_000)
    expect(read).toHaveBeenCalledTimes(6)
    expect(session.getState().tracking).toMatchObject({ kind: 'unknown', run: { status: 'pending' } })
    const duplicate = vi.fn(async () => record('running', 'duplicate'))
    const onSubmitted = vi.fn()
    await session.getState().submit('changed-input', submission, { start: duplicate, onSubmitted })
    expect(duplicate).not.toHaveBeenCalled()
    expect(onSubmitted).not.toHaveBeenCalled()
    read.mockResolvedValue(record('failed'))
    await vi.advanceTimersByTimeAsync(7000)
    expect(session.getState().tracking).toMatchObject({ kind: 'terminal', run: { status: 'failed' } })
  })

  it('does not overlap manual status requests and stops scheduling off view', async () => {
    const session = await open()
    let finishRead: (run: Run) => void = () => undefined
    read.mockReturnValue(new Promise((resolve) => { finishRead = resolve }))
    await start(session)
    await vi.advanceTimersByTimeAsync(1000)
    session.getState().reconcile()
    session.getState().reconcile()
    expect(read).toHaveBeenCalledTimes(1)
    detach?.()
    expect(workflowRunSession(workflowId)).toBe(session)
    finishRead(record('running'))
    await vi.advanceTimersByTimeAsync(60_000)
    expect(read).toHaveBeenCalledTimes(1)
  })

  it('discovers an existing run on load and shows the backend interruption after reconnect', async () => {
    list.mockImplementation(async (_workflow, _limit, _before, options) => options?.status === 'running' ? [record('running', 'existing')] : [])
    const session = await open()
    const duplicate = vi.fn(async () => record('running'))
    await session.getState().submit('context', submission, { start: duplicate })
    expect(duplicate).not.toHaveBeenCalled()
    read.mockResolvedValue({ ...record('failed', 'existing'), error: 'interrupted' })
    session.getState().reconcile()
    await vi.advanceTimersByTimeAsync(0)
    expect(session.getState().tracking).toMatchObject({ kind: 'terminal', run: { id: 'existing', status: 'failed', error: 'interrupted' } })
  })

  it('restores the acknowledged ID on reload instead of attaching to a different run', async () => {
    const remembered = JSON.stringify({ kind: 'known', id: 'accepted-before-reload', inputContext: 'original' })
    vi.stubGlobal('sessionStorage', { getItem: () => remembered, removeItem: vi.fn(), setItem: vi.fn() })
    list.mockResolvedValue([record('running', 'unrelated')])
    read.mockResolvedValue(record('running', 'accepted-before-reload'))
    const session = await open()
    expect(list).not.toHaveBeenCalled()
    expect(read).toHaveBeenCalledWith('accepted-before-reload', RUN_READ_TIMEOUT_MS)
    expect(session.getState().tracking).toMatchObject({ kind: 'progress', inputContext: 'original', run: { id: 'accepted-before-reload' } })
  })

  it('does not treat a different ID as the tracked run’s terminal outcome', async () => {
    const session = await open()
    read.mockResolvedValue(record('failed', 'unrelated'))
    await start(session)
    await vi.advanceTimersByTimeAsync(32_000)
    expect(session.getState().tracking).toMatchObject({ kind: 'unknown', run: { id: 'run-id', status: 'pending' } })
  })

  it('does not adopt a same-input automation record after a lost start response', async () => {
    const session = await open()
    const automation = record('running', 'automation')
    list.mockResolvedValue([automation])
    const post = vi.spyOn(workflowApi, 'run').mockRejectedValue(new ApiError(0, 'connection lost'))
    const cancel = vi.spyOn(workflowApi, 'cancelRun')
    await session.getState().submit('context', submission)
    await vi.advanceTimersByTimeAsync(0)
    expect(session.getState().tracking).toMatchObject({ kind: 'unconfirmedActive', run: null })
    await session.getState().cancel()
    await session.getState().confirmRestart()
    expect(cancel).not.toHaveBeenCalled()
    expect(read).not.toHaveBeenCalled()
    expect(post).toHaveBeenCalledTimes(1)
  })

  it.each(['active', 'offline'] as const)('does not restart if the confirmation lookup finds %s', async (outcome) => {
    const session = await open()
    const post = vi.spyOn(workflowApi, 'run').mockRejectedValue(new ApiError(0, 'connection lost'))
    await session.getState().submit('context', submission)
    await vi.advanceTimersByTimeAsync(0)
    expect(session.getState().tracking.kind).toBe('unconfirmedClear')
    if (outcome === 'active') list.mockResolvedValue([record('pending', 'arrived-later')])
    else list.mockRejectedValue(unavailable)
    await session.getState().confirmRestart()
    expect(session.getState().tracking).toMatchObject({ kind: outcome === 'active' ? 'unconfirmedActive' : 'unconfirmedOffline', run: null })
    expect(post).toHaveBeenCalledTimes(1)
  })

  it('keeps normal Start locked and sends exactly one POST after double confirmation', async () => {
    const session = await open()
    const post = vi.spyOn(workflowApi, 'run').mockRejectedValueOnce(new ApiError(0, 'connection lost')).mockResolvedValue(record('pending', 'retry'))
    await session.getState().submit('context', submission)
    await vi.advanceTimersByTimeAsync(0)
    expect(session.getState().tracking.kind).toBe('unconfirmedClear')
    await session.getState().submit('context', submission)
    expect(post).toHaveBeenCalledTimes(1)
    const checksBefore = list.mock.calls.length
    await Promise.all([session.getState().confirmRestart(), session.getState().confirmRestart()])
    expect(list.mock.calls.length - checksBefore).toBe(2)
    expect(post).toHaveBeenCalledTimes(2)
    expect(session.getState().tracking).toMatchObject({ kind: 'progress', run: { id: 'retry' } })
  })

  it('keeps a gone record distinct from failure, locked until dismissed', async () => {
    const session = await open()
    read.mockRejectedValue(new ApiError(404, 'not found'))
    await start(session)
    await vi.advanceTimersByTimeAsync(1000)
    expect(session.getState().tracking).toMatchObject({ kind: 'gone', run: null })
    expect(runControlsLocked(session.getState().tracking.kind)).toBe(true)
    session.getState().dismiss()
    expect(runControlsLocked(session.getState().tracking.kind)).toBe(false)
  })

  it.each(['cancelled', 'succeeded', 'unknown'] as const)('reconciles a cancel with %s, never a fabricated result', async (outcome) => {
    const session = await open()
    const cancel = vi.spyOn(workflowApi, 'cancelRun')
    if (outcome === 'cancelled') cancel.mockResolvedValue(record('cancelled'))
    else cancel.mockRejectedValue(unavailable)
    if (outcome === 'succeeded') read.mockResolvedValue(record('succeeded'))
    if (outcome === 'unknown') read.mockRejectedValue(unavailable)
    await start(session)
    await session.getState().cancel()
    expect(cancel).toHaveBeenCalledWith('run-id', RUN_READ_TIMEOUT_MS)
    expect(session.getState().tracking).toMatchObject(outcome === 'unknown'
      ? { kind: 'cancelUnknown', run: { status: 'pending' } }
      : { kind: 'terminal', run: { status: outcome } })
  })
})
