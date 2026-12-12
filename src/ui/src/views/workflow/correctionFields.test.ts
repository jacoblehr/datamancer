import { describe, expect, it } from 'vitest'
import { nextCorrectionInput, suggestCorrectionFields } from './correctionFields'

describe('quick add keyed corrections', () => {
  it('prefills one clear mapping without asking for a blank step', () => {
    expect(suggestCorrectionFields(['id', 'label'], ['id', 'replacement']))
      .toEqual({ key: 'id', target: 'label', value: 'replacement' })
  })

  it('does not pick multiple targets or guess between them', () => {
    expect(suggestCorrectionFields(['id', 'label', 'note'], ['id', 'label', 'note']))
      .toEqual({ key: 'id', target: '', value: '' })
  })

  it('gives independently added corrections separate reference slots', () => {
    expect(nextCorrectionInput([])).toBe('corrections')
    expect(nextCorrectionInput(['corrections', 'corrections-2'])).toBe('corrections-3')
  })
})
