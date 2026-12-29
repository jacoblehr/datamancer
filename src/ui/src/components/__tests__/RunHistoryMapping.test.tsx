// Goal: a run whose file lacked a column must not read as an exact match, and the
// history row and run summary must say the same and name the column (item 114).
import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { mappingSummary } from '../RunHistory'
import { RunSummary } from '../RunSummary'
import type { Run } from '../../types'

function run(missing: string[], present = ['id', 'name']): Run {
  const columnMappings = [
    ...present.map((name) => ({ expectedName: name, actualName: name, confidence: 1, missing: false })),
    ...missing.map((name) => ({ expectedName: name, actualName: '', confidence: 0, missing: true, unused: true })),
  ]
  return { id: 'r2', status: 'succeeded', binding: { contractId: 'primary', status: 'ready', columnMappings } } as unknown as Run
}

describe('run column match', () => {
  it('names a missing column the same way in the history row and the summary', () => {
    const lacking = run(['signup_date'])
    const { label } = mappingSummary(lacking)
    expect(label).toBe('Matched 2/3 columns · not in this file: signup_date')
    expect(renderToStaticMarkup(<RunSummary run={lacking} />)).toContain(label)
  })

  it('still says columns matched exactly when none is missing', () => {
    expect(mappingSummary(run([])).label).toBe('columns matched exactly')
    expect(renderToStaticMarkup(<RunSummary run={run([])} />)).toContain('Matched 2/2 columns')
  })

  it('counts missing reference columns and caps the names', () => {
    const lacking = run([])
    lacking.referenceInputs = { prices: { binding: run(['a', 'b', 'c', 'd', 'e', 'f'], []).binding } } as unknown as Run['referenceInputs']
    expect(mappingSummary(lacking).label).toBe('Matched 2/8 columns · not in this file: a, b, c, d, e and 1 more')
  })
})
