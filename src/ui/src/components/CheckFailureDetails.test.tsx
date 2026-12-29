import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vitest'
import type { Run } from '../types'
import { CheckFailureDetails } from './CheckFailureDetails'

vi.mock('./FixSuggestions', () => ({ FixSuggestions: () => null }))

// The verdict states one count, in words that agree with it.
function render(rows: number) {
  const run = { id: 'r', checkFailure: { stepId: 's', stepName: 'Check id', check: 'unique', summary: '9 duplicate value(s) of id (expected 0)', snapshotId: 'd', columns: ['id'], rows, laterChecks: 2 } }
  // SAFETY: the card reads only the id and checkFailure of a run.
  return renderToStaticMarkup(<CheckFailureDetails run={run as unknown as Run} onOpen={() => {}} />)
}

describe('CheckFailureDetails', () => {
  it('says one row fails, several rows fail, and nothing that counts differently', () => {
    expect(render(1)).toContain('Check id · id · 1 row fails<')
    expect(render(2)).toContain('Check id · id · 2 rows fail<')
    expect(render(2)).toContain('Later rules were not checked.<')
    expect(render(2)).not.toContain('duplicate value(s)')
  })
})
