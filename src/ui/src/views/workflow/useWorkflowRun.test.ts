import { describe, expect, it } from 'vitest'
import { contextOwns } from './useWorkflowRun'

describe('useWorkflowRun context ownership', () => {
  it('keeps obsolete run and binding completions from owning cleanup', () => {
    expect(contextOwns('old-inputs', 1, 'new-inputs', 2)).toBe(false)
    expect(contextOwns('same-inputs', 1, 'same-inputs', 2)).toBe(false)
    expect(contextOwns('same-inputs', 2, 'same-inputs', 2)).toBe(true)
  })
})
