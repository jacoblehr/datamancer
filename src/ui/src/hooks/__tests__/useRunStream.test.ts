import { describe, expect, it } from 'vitest'
import { applyRunEvent, MAX_LOG_LINES } from '../useRunStream'

const empty: string[] = []

describe('applyRunEvent', () => {
  it('appends messages for its run', () => {
    let logs = applyRunEvent(empty, 'r1', { runId: 'r1', message: 'run started' })
    logs = applyRunEvent(logs, 'r1', { message: 'drift: amount' }) // payloads without runId apply
    expect(logs).toEqual(['run started', 'drift: amount'])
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
    let logs = empty
    for (let i = 0; i < MAX_LOG_LINES + 5; i++) logs = applyRunEvent(logs, 'r1', { message: `line ${i}` })
    expect(logs).toHaveLength(MAX_LOG_LINES)
    expect(logs[0]).toBe('line 5')
    expect(logs[logs.length - 1]).toBe(`line ${MAX_LOG_LINES + 4}`)
  })
})
