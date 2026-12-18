import { describe, expect, it } from 'vitest'
import { nextReplacementInput, suggestReplacementFields } from './replacementFields'

describe('replace from input field suggestions', () => {
  it('prefills one clear mapping without asking for a blank step', () => {
    expect(suggestReplacementFields(['id', 'label'], ['id', 'replacement']))
      .toEqual({ key: 'id', target: 'label', value: 'replacement' })
  })

  it('does not pick multiple targets or guess between them', () => {
    expect(suggestReplacementFields(['id', 'label', 'note'], ['id', 'label', 'note']))
      .toEqual({ key: 'id', target: '', value: '' })
  })

  it('gives independently added replacement steps separate reference slots', () => {
    expect(nextReplacementInput([])).toBe('replacements')
    expect(nextReplacementInput(['replacements', 'replacements-2'])).toBe('replacements-3')
  })
})
