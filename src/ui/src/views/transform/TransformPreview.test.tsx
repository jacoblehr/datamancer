import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vitest'
import type { DiffResult, TransformOp } from '../../types'
import { TransformPreview } from './TransformPreview'

vi.mock('../GridView', () => ({ GridView: () => null }))

const rows = (ids: string[]) => ({ columns: [{ name: 'member_id' }], rows: ids.map((member_id) => ({ member_id })), rowCount: ids.length })

function render(op: TransformOp, after: string[], summary: Partial<DiffResult['summary']> = {}) {
  const preview = {
    before: rows(['1', '1', '2']),
    after: rows(after),
    summary: { totalRows: 3, changedRows: 0, addedRows: 0, removedRows: 0, columnDiffs: [], ...summary },
  } as unknown as DiffResult
  return renderToStaticMarkup(<TransformPreview preview={preview} previewLoading={false} error={null} op={op}
    columns={['member_id']} outputColumn="" canPreview />)
}

describe('TransformPreview', () => {
  it('shows removed rows and the result, not a positional diff, for a row operation', () => {
    const html = render('dedup_rows', ['1', '2'], { removedRows: 1 })
    expect(html).toContain('1 row removed. First 2 rows of the result:')
    expect(html).not.toContain('(before)')
    expect(html).not.toContain('No rows would be changed')
    expect(html).not.toContain('Changed rows only')
  })

  it('does not claim a reorder changes nothing', () => {
    expect(render('sort_rows', ['2', '1', '1'])).not.toContain('No rows would be changed')
  })

  it('keeps the before/after diff and the no-change note for cell operations', () => {
    const html = render('trim', ['1', '1', '2'])
    expect(html).toContain('member_id (before)')
    expect(html).toContain('No rows would be changed')
  })

  it('reports dropped and repeated rows for a join, with no changed count', () => {
    const html = render('join', ['1', '1'], { removedRows: 1, addedRows: 1 })
    expect(html).toContain('1 row removed (no match). 1 row added by repeated keys.')
    expect(html).not.toMatch(/\d changed/)
    expect(html).not.toContain('(before)')
  })

  it('asks for what a join still needs instead of columns', () => {
    const html = renderToStaticMarkup(<TransformPreview preview={null} previewLoading={false} error={null} op="join"
      columns={[]} outputColumn="" canPreview={false} inputDatasetId="d" pendingHint="Choose what happens to rows without a match, then preview." />)
    expect(html).toContain('Choose what happens to rows without a match')
    expect(html).not.toContain('Choose columns')
  })

  it('counts the preview rows on one line', () => {
    const html = render('trim', ['1'], { totalRows: 39, changedRows: 19 })
    const line = html.slice(html.indexOf('data-testid="preview-summary"')).split('</p>')[0]
    expect(line).toMatch(/>39 rows<\/span>.* · .*>19 changed<\/span> · .*>0 new<\/span> · .*>0 removed<\/span>/)
  })
})
