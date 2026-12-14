import { describe, expect, it } from 'vitest'
import { initialSelection } from './useWorkflowInputs'

describe('initialSelection', () => {
  const known = (id: string) => !id.startsWith('gone')

  it('prefers the saved selection over the latest run', () => {
    const sel = initialSelection(
      { selectedInputs: { _primary: 'feb', prices: 'prices-v2' } },
      { main: 'jan', prices: 'prices-v1' },
      ['prices'],
      known,
    )
    expect(sel).toEqual({ primary: 'feb', references: { prices: 'prices-v2' } })
  })

  it('falls back to the successful run when the saved dataset was deleted', () => {
    const sel = initialSelection(
      { selectedInputs: { _primary: 'gone-1' } },
      { main: 'jan', prices: 'prices-v1' },
      ['prices'],
      known,
    )
    expect(sel).toEqual({ primary: 'jan', references: { prices: 'prices-v1' } })
  })

  it('drops references the workflow no longer uses', () => {
    const sel = initialSelection({ selectedInputs: { _primary: 'jan', old: 'x' } }, undefined, [], known)
    expect(sel).toEqual({ primary: 'jan', references: {} })
  })

  it('starts empty for a new workflow', () => {
    expect(initialSelection({}, undefined, ['prices'], known)).toEqual({ primary: null, references: {} })
  })
})
