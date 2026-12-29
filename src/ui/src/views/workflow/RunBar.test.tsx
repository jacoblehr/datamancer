import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import type { Run, StepMetrics } from '../../types'
import { RunBar, ranEarlierRecipe } from './RunBar'

const run = {
  id: 'r', workflowId: 'w', status: 'succeeded', phase: 'done', inputFiles: {}, startedAt: '2025-01-01T00:00:00Z',
  metrics: { rowsIn: 3, rowsOut: 3, duration: 1_000_000 },
  provenance: { recipeSha256: 'abc', engine: 'test' },
} as unknown as Run

describe('RunBar output count', () => {
  const compare: StepMetrics = { stepId: 'cmp', name: 'Compare', op: 'compare', rowsIn: 3, rowsOut: 0 }
  const later: StepMetrics = { stepId: 'sort', name: 'Sort', op: 'sort', rowsIn: 0, rowsOut: 0 }

  // A zero count still counts findings, but only when compare produced the final output.
  it.each([
    { stepMetrics: [compare], expected: '0 findings written' },
    { stepMetrics: [compare, later], expected: '0 out' },
    { stepMetrics: undefined, expected: '0 out' },
  ])('shows $expected for the last executed step', ({ stepMetrics, expected }) => {
    const finished = { ...run, stepMetrics, metrics: { ...run.metrics, rowsOut: 0 } }
    expect(renderToStaticMarkup(<RunBar run={finished} onOpenDetails={() => {}} />)).toContain(expected)
  })
})

describe('ranEarlierRecipe', () => {
  it('compares the run fingerprint with the current recipe', () => {
    expect(ranEarlierRecipe(run, 'abc')).toBe(false)
    expect(ranEarlierRecipe(run, 'def')).toBe(true)
    expect(ranEarlierRecipe(run, undefined)).toBe(false)
    expect(ranEarlierRecipe({ ...run, provenance: undefined }, 'def')).toBe(false)
  })

  it('says so in the run bar', () => {
    expect(renderToStaticMarkup(<RunBar run={run} recipeChanged onOpenDetails={() => {}} />)).toContain('Recipe changed since this run')
    expect(renderToStaticMarkup(<RunBar run={run} onOpenDetails={() => {}} />)).not.toContain('Recipe changed')
  })
})
