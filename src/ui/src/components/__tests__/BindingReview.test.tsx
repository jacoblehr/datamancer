import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vitest'
import { BindingReview } from '../BindingReview'
import type { InputBinding } from '../../types'

const binding: InputBinding = {
  datasetId: 'month-2', contractId: 'main', confidence: 0, status: 'blocked',
  problems: ['Required name is missing'],
  columnMappings: [{ expectedName: 'name', actualName: '', confidence: 0, missing: true, typeMismatch: false, reason: '' }],
}

describe('BindingReview', () => {
  it('shows blocking problems and real source choices, with nothing to confirm', () => {
    const html = renderToStaticMarkup(<BindingReview binding={binding} availableColumns={['Customer']} onConfirm={vi.fn()} onUpdateMapping={vi.fn()} onChooseInput={vi.fn()} />)
    expect(html).toContain('Required name is missing')
    expect(html).toContain('value="Customer"')
    expect(html).toContain('Not in this file')
    expect(html).toContain('Choose another input')
    expect(html).not.toContain('Confirm')
  })

  it('leads with the columns needing a decision and folds exact matches away', () => {
    const mixed: InputBinding = { ...binding, status: 'needs_review', columnMappings: [
      { expectedName: 'id', actualName: 'id', confidence: 1, missing: false, typeMismatch: false, reason: '' },
      { expectedName: 'qty', actualName: 'quantity', confidence: 0.72, missing: false, typeMismatch: false, reason: '' },
    ] }
    const html = renderToStaticMarkup(<BindingReview binding={mixed} availableColumns={['id', 'quantity']} onConfirm={vi.fn()} onUpdateMapping={vi.fn()} />)
    expect(html).toContain('Guessed (72% sure)')
    expect(html).toContain('1 column matched exactly')
    expect(html.indexOf('qty')).toBeLessThan(html.indexOf('<details'))
  })

  it('names what uses a missing column and keeps unused ones out of the decisions', () => {
    const scoped: InputBinding = { ...binding, columnMappings: [
      { ...binding.columnMappings[0]!, usedBy: ['Trim whitespace', 'Unique rule'] },
      { ...binding.columnMappings[0]!, expectedName: 'notes', unused: true },
    ] }
    const html = renderToStaticMarkup(<BindingReview binding={scoped} availableColumns={['Customer']} onConfirm={vi.fn()} onUpdateMapping={vi.fn()} />)
    expect(html).toContain('used by Trim whitespace, Unique rule')
    expect(html).toContain('Not used by this workflow: notes')
    expect(html.indexOf('Source for notes')).toBeGreaterThan(html.indexOf('<details'))
  })

  it('allows changed mappings to be validated and freezes controls during validation', () => {
    const props = { binding: { ...binding, status: 'needs_review' as const }, availableColumns: ['Customer'], onConfirm: vi.fn(), onUpdateMapping: vi.fn() }
    const reviewing = renderToStaticMarkup(<BindingReview {...props} />)
    expect(reviewing).toContain('Confirm and run')
    const busy = renderToStaticMarkup(<BindingReview {...props} busy />)
    expect(busy).toContain('Validating…')
    expect(busy).toMatch(/<select[^>]*disabled=""/)
    expect(busy).toMatch(/<button[^>]*aria-disabled="true"/)
  })
})
