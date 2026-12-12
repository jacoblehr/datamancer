import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import type { DraftItem } from '../../api/recipes'
import { ScanDraft } from './ScanDraft'
import { chosenSteps, defaultSelection, previewSpec } from './scanDraft'

const steps: DraftItem[] = [
  { name: 'Trim name', op: 'trim', column: 'name', reason: 'whitespace', config: { op: 'trim', column: 'name' } },
  { name: 'Parse date signup', op: 'parse_date', column: 'signup', reason: 'mixed formats', disabled: true, config: { op: 'parse_date', column: 'signup' } },
  { name: 'Dedup rows', op: 'dedup_rows', reason: '3 duplicates', config: { op: 'dedup_rows' } },
]

describe('scan draft selection', () => {
  it('ticks everything except steps the scan could not judge safe', () => {
    expect(defaultSelection(steps)).toEqual([0, 2])
  })

  it('adds only the chosen steps, in draft order, with their editor config', () => {
    expect(chosenSteps(steps, [2, 0])).toEqual([
      { name: 'Trim name', config: { op: 'trim', column: 'name' } },
      { name: 'Dedup rows', config: { op: 'dedup_rows' } },
    ])
    expect(chosenSteps(steps, [])).toEqual([])
  })

  it('previews row-level steps without a column', () => {
    expect(previewSpec({ name: 'Dedup rows', config: { op: 'dedup_rows' } })).toEqual({ column: '', op: 'dedup_rows', params: undefined })
  })

  it('renders only the entry button until a draft is requested', () => {
    const html = renderToStaticMarkup(<ScanDraft datasetId="d1" onAdd={async () => {}} />)
    expect(html).toContain('Draft from scan')
    expect(html).not.toContain('Preview selected')
  })
})
