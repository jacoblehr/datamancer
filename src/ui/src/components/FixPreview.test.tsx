import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { FixPreviewDialog, specFromStepConfig } from './FixPreview'

// The dialog's first render, before its preview request returns: nothing is
// applicable, Cancel is the first control, and the reason Apply is off is shown.
describe('fix preview dialog', () => {
  it('opens on a loading preview with Cancel first and Apply disabled', () => {
    const html = renderToStaticMarkup(
      <FixPreviewDialog
        target={{ title: 'Trim whitespace in customer_id', spec: { column: 'customer_id', op: 'trim' }, inputDatasetId: 'ds1', placementNote: null }}
        applyLabel="Apply and create workflow"
        onApply={async () => {}}
        onClose={() => {}}
      />,
    )
    expect(html).toContain('Trim whitespace in customer_id')
    expect(html).toContain('No changes have been applied.')
    expect(html).toContain('Preparing preview…')
    expect(html.indexOf('>Cancel<')).toBeLessThan(html.indexOf('Apply and create workflow'))
    expect(html).toMatch(/<button[^>]*disabled[^>]*>Apply and create workflow</)
  })

  it('names the step it will be placed after', () => {
    const html = renderToStaticMarkup(
      <FixPreviewDialog
        target={{ title: 'Trim whitespace in id', spec: { column: 'id', op: 'trim' }, inputDatasetId: 'ds2', placementNote: 'Applies after step 2: Trim names.' }}
        applyLabel="Apply step"
        onApply={async () => {}}
        onClose={() => {}}
      />,
    )
    expect(html).toContain('Applies after step 2: Trim names.')
  })
})

// A saved step config becomes the spec the preview runs, so the preview and
// the added step cannot diverge.
describe('specFromStepConfig', () => {
  it('keeps the column, op, params and output column the step will save', () => {
    expect(specFromStepConfig({ column: 'id', op: 'trim', params: { x: 1 }, outputColumn: 'id2' }))
      .toEqual({ column: 'id', op: 'trim', params: { x: 1 }, outputColumn: 'id2' })
  })

  it('leaves out what the config does not set, and never invents a column', () => {
    expect(specFromStepConfig({ op: 'dedup_rows' })).toEqual({ column: '', op: 'dedup_rows' })
  })
})
