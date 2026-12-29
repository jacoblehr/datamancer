import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { AffectedRowsView, AFFECTED_PAGE_SIZE } from './AffectedRowsView'
import type { Issue } from '../types'

// Method: static render gives the first paint, before the effect fetches the page. It checks the
// heading, the back control and the loading text; paging and error states need a DOM and are covered elsewhere.
const issue: Issue = {
  id: 'ds1:code:leading_trailing_whitespace',
  datasetId: 'ds1',
  column: 'code',
  type: 'leading_trailing_whitespace',
  severity: 'info',
  message: '3 rows in "code" have leading/trailing whitespace',
  affectedRows: 3,
}

describe('affected rows view', () => {
  it('first paint shows the heading, Back to profile and the loading text', () => {
    const html = renderToStaticMarkup(
      <AffectedRowsView datasetId="ds1" datasetName="customers.csv" columns={[{ name: 'code', type: 'string', nullCount: 0, uniqueCount: 0 }]} issue={issue} onBack={() => {}} />,
    )
    expect(html).toContain('Affected rows: 3 rows in &quot;code&quot; have leading/trailing whitespace')
    expect(html).toContain('Back to profile')
    expect(html).toContain('Loading affected rows…')
  })

  it('pages at the grid page size so later pages are reachable', () => {
    expect(AFFECTED_PAGE_SIZE).toBe(100)
  })
})
