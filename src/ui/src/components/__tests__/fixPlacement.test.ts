import { describe, expect, it } from 'vitest'
import type { WorkflowStep } from '../../types'
import { indexBefore } from '../fixPlacement'

const step = (id: string, position: number) => ({ id, position, name: id, type: 'transform', enabled: true, config: {} }) as WorkflowStep

describe('indexBefore', () => {
  it('finds the slot just before a step, by position rather than array order', () => {
    const steps = [step('c', 2), step('a', 0), step('b', 1)]
    expect(indexBefore(steps, 'a')).toBe(0)
    expect(indexBefore(steps, 'c')).toBe(2)
  })

  it('reports a step that is gone, so a fix is never added in the wrong place', () => {
    expect(indexBefore([step('a', 0)], 'missing')).toBe(-1)
    expect(indexBefore([step('a', 0)], undefined)).toBe(-1)
    expect(indexBefore([], 'a')).toBe(-1)
  })
})
