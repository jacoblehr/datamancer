import { describe, expect, it } from 'vitest'
import { getRunLogLine } from '../useRunStream'

describe('getRunLogLine', () => {
  it('reads legacy line payloads', () => {
    expect(getRunLogLine({ line: 'loaded 10 rows' })).toBe('loaded 10 rows')
  })

  it('reads backend message payloads', () => {
    expect(getRunLogLine({ message: 'run started' })).toBe('run started')
  })

  it('ignores empty or malformed payloads', () => {
    expect(getRunLogLine({ message: '' })).toBeNull()
    expect(getRunLogLine(null)).toBeNull()
    expect(getRunLogLine('run started')).toBeNull()
  })
})
