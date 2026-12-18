import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import type { Run } from '../../types'
import { RunBar, ranEarlierRecipe } from './RunBar'

const run = {
  id: 'r', workflowId: 'w', status: 'succeeded', phase: 'done', inputFiles: {}, startedAt: '2025-01-01T00:00:00Z',
  metrics: { rowsIn: 3, rowsOut: 3, duration: 1_000_000 },
  provenance: { recipeSha256: 'abc', engine: 'test' },
} as unknown as Run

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
