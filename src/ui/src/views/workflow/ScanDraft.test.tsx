import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import type { DraftItem } from '../../api/recipes'
import { ScanDraft } from './ScanDraft'
import { chosenSteps, coveredKeys, defaultSelection, previewSpec, stepKey } from './scanDraftSteps'

const steps: DraftItem[] = [
  { name: 'Trim name', op: 'trim', column: 'name', reason: 'whitespace', config: { op: 'trim', column: 'name' } },
  { name: 'Parse date signup', op: 'parse_date', column: 'signup', reason: 'mixed formats', disabled: true, config: { op: 'parse_date', column: 'signup' } },
  { name: 'Dedup rows', op: 'dedup_rows', reason: '3 duplicates', config: { op: 'dedup_rows' } },
]

describe('scan draft selection', () => {
  it('ticks everything except steps the scan could not judge safe', () => {
    expect(defaultSelection(steps)).toEqual([0, 2])
  })

  it('leaves unticked a step the workflow already has, whatever it is named', () => {
    const existing = new Set([stepKey({ op: 'trim', column: 'name' }), stepKey({ op: 'dedup_rows' })])
    expect(defaultSelection(steps, existing)).toEqual([])
    expect(defaultSelection(steps, new Set([stepKey({ op: 'trim', column: 'other' })]))).toEqual([0, 2])
  })

  it('treats a multi-column step as covering each of its columns', () => {
    const keys = new Set(coveredKeys({ op: 'trim', columns: ['name', 'email'], column: 'name' }))
    expect(keys).toEqual(new Set([stepKey({ op: 'trim', column: 'name' }), stepKey({ op: 'trim', column: 'email' })]))
    expect(coveredKeys({ op: 'dedup_rows' })).toEqual([stepKey({ op: 'dedup_rows' })])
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
    const html = renderToStaticMarkup(<ScanDraft datasetId="d1" existing={new Set()} onAdd={async () => {}} />)
    expect(html).toContain('Suggest steps')
    expect(html).not.toContain('Preview selected')
  })
})
