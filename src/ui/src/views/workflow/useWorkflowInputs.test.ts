import { describe, expect, it } from 'vitest'
import { initialSelection } from './useWorkflowInputs'
import type { Run } from '../../types'

const run = (status: Run['status'], inputFiles: Record<string, string>) => ({ status, inputFiles } as Run)

describe('initialSelection', () => {
  const known = (id: string) => !id.startsWith('gone')

  it('prefers the saved selection over the latest run', () => {
    const sel = initialSelection(
      { selectedInputs: { _primary: 'feb', prices: 'prices-v2' } },
      [run('succeeded', { main: 'jan', prices: 'prices-v1' })],
      ['prices'],
      known,
    )
    expect(sel).toEqual({ primary: 'feb', references: { prices: 'prices-v2' } })
  })

  it('falls back to the latest successful run, skipping failed runs and deleted datasets', () => {
    const sel = initialSelection(
      { selectedInputs: { _primary: 'gone-1' } },
      [run('failed', { main: 'mar' }), run('succeeded', { main: 'jan', prices: 'prices-v1' })],
      ['prices'],
      known,
    )
    expect(sel).toEqual({ primary: 'jan', references: { prices: 'prices-v1' } })
  })

  it('drops references the workflow no longer uses', () => {
    const sel = initialSelection({ selectedInputs: { _primary: 'jan', old: 'x' } }, [], [], known)
    expect(sel).toEqual({ primary: 'jan', references: {} })
  })

  it('starts empty for a new workflow', () => {
    expect(initialSelection({}, [], ['prices'], known)).toEqual({ primary: null, references: {} })
  })
})
