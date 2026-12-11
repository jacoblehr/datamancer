import { describe, expect, it } from 'vitest'
import { diffStats, lineDiff } from './lineDiff'

describe('lineDiff', () => {
  it('marks added and removed lines around common ones', () => {
    const lines = lineDiff('a\nb\nc\n', 'a\nc\nd\n')
    expect(lines).toEqual([
      { kind: 'same', text: 'a' },
      { kind: 'removed', text: 'b' },
      { kind: 'same', text: 'c' },
      { kind: 'added', text: 'd' },
    ])
    expect(diffStats(lines)).toEqual({ added: 1, removed: 1 })
  })

  it('reports no changes for equal texts', () => {
    expect(diffStats(lineDiff('x\ny', 'x\ny'))).toEqual({ added: 0, removed: 0 })
  })
})
