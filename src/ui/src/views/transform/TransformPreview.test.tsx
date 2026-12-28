import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import type { DiffResult, TransformOp } from '../../types'
import { TransformPreview } from './TransformPreview'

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
})
