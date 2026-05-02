import { describe, it, expect, beforeEach } from 'vitest'
import { useRunStore } from '../runStore'
import type { Run } from '../../types'

function makeRun(id: string, status: 'succeeded' | 'failed' | 'running', minutesAgo?: number): Run {
  const finishedAt = minutesAgo !== undefined
    ? new Date(Date.now() - minutesAgo * 60 * 1000).toISOString()
    : undefined
  return {
    id,
    status,
    finishedAt,
    startedAt: new Date().toISOString(),
    workflowId: 'wf1',
    phase: 'execute',
    inputFiles: {},
    artifacts: [],
    metrics: { rowsIn: 0, rowsOut: 0, rowsChanged: 0, duration: 0, cacheHits: 0 },
    error: undefined,
  }
}

describe('runStore.pruneRuns', () => {
  beforeEach(() => {
    useRunStore.setState({ runs: {}, activeRunId: null, isPolling: false })
  })

  it('removes terminal runs older than 5 min', () => {
    useRunStore.setState({
      runs: {
        old: makeRun('old', 'succeeded', 10),    // 10 min ago → prune
        recent: makeRun('recent', 'succeeded', 2), // 2 min ago → keep
        active: makeRun('active', 'running'),      // running → keep
      },
    })
    useRunStore.getState().pruneRuns()
    const runs = useRunStore.getState().runs
    expect(Object.keys(runs)).not.toContain('old')
    expect(Object.keys(runs)).toContain('recent')
    expect(Object.keys(runs)).toContain('active')
  })

  it('keeps at most 10 runs', () => {
    const many = Object.fromEntries(
      Array.from({ length: 15 }, (_, i) => {
        const r = makeRun(`r${i}`, 'succeeded', i) // 0..14 min ago
        return [r.id, r]
      }),
    )
    useRunStore.setState({ runs: many })
    useRunStore.getState().pruneRuns()
    expect(Object.keys(useRunStore.getState().runs).length).toBeLessThanOrEqual(10)
  })
})
