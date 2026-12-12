import { expect, it } from 'vitest'
import { insertionIndex } from './useStepMutations'
import type { WorkflowStep } from '../../types'

it('uses recipe order for insertion, not the incoming array order', () => {
  const step = (id: string, position: number): WorkflowStep => ({ id, position, type: 'transform', enabled: true, name: id, config: {} })
  const steps = [step('last', 2), step('first', 0), step('middle', 1)]
  expect(insertionIndex(steps, { kind: 'input' })).toBe(0)
  expect(insertionIndex(steps, { kind: 'before', stepId: 'middle' })).toBe(1)
  expect(insertionIndex(steps, { kind: 'through', stepId: 'middle' })).toBe(2)
  expect(insertionIndex(steps, { kind: 'end' })).toBe(3)
})
