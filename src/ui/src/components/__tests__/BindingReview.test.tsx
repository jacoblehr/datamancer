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
  it('shows blocking problems, real source choices and a disabled submit', () => {
    const html = renderToStaticMarkup(<BindingReview binding={binding} availableColumns={['Customer']} onConfirm={vi.fn()} onUpdateMapping={vi.fn()} />)
    expect(html).toContain('Required name is missing')
    expect(html).toContain('value="Customer"')
    expect(html).toMatch(/<button[^>]*disabled=""/)
  })

  it('allows changed mappings to be validated and freezes controls during validation', () => {
    const props = { binding: { ...binding, status: 'needs_review' as const }, availableColumns: ['Customer'], onConfirm: vi.fn(), onUpdateMapping: vi.fn() }
    const reviewing = renderToStaticMarkup(<BindingReview {...props} />)
    expect(reviewing).toContain('Validate &amp; Run')
    const busy = renderToStaticMarkup(<BindingReview {...props} busy />)
    expect(busy).toContain('Validating…')
    expect(busy).toMatch(/<select[^>]*disabled=""/)
    expect(busy).toMatch(/<button[^>]*disabled=""/)
  })
})
