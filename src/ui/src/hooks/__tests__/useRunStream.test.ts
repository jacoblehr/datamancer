import { describe, expect, it } from 'vitest'
import { applyRunEvent, MAX_LOG_LINES, type RunStreamState } from '../useRunStream'

const empty: RunStreamState = { logs: [], rowsProcessed: 0 }

describe('applyRunEvent', () => {
  it('appends messages and tracks rows for its run', () => {
    let state = applyRunEvent(empty, 'r1', { runId: 'r1', message: 'run started' })
    state = applyRunEvent(state, 'r1', { runId: 'r1', rowsProcessed: 40 })
    state = applyRunEvent(state, 'r1', { message: 'drift: amount' }) // payloads without runId apply
    expect(state).toEqual({ logs: ['run started', 'drift: amount'], rowsProcessed: 40 })
  })

  it.each([
    ['another run', { runId: 'r2', message: 'other' }],
    ['an empty message', { runId: 'r1', message: '' }],
    ['a non-object payload', 'run started'],
    ['a null payload', null],
  ])('ignores %s', (_, payload) => {
    expect(applyRunEvent(empty, 'r1', payload)).toBe(empty)
  })

  it(`keeps only the last ${MAX_LOG_LINES} lines`, () => {
    let state = empty
    for (let i = 0; i < MAX_LOG_LINES + 5; i++) state = applyRunEvent(state, 'r1', { message: `line ${i}` })
    expect(state.logs).toHaveLength(MAX_LOG_LINES)
    expect(state.logs[0]).toBe('line 5')
    expect(state.logs[state.logs.length - 1]).toBe(`line ${MAX_LOG_LINES + 4}`)
  })
})
