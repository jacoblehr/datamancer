import { describe, expect, it } from 'vitest'
import { affectedRowsKindOf } from './affectedRows'
import { rowCountText } from './AffectedRowsView'
import type { Issue } from '../types'

// Method: one issue per profile type, plus the edge cases that must not open a
// rows view (no affected rows, or a column kind without a column).
function issue(overrides: Partial<Issue>): Issue {
  return { id: 'ds:c:t', datasetId: 'ds', column: 'code', type: 'leading_trailing_whitespace', severity: 'info', message: 'm', affectedRows: 3, ...overrides }
}

describe('affected rows kinds', () => {
  it('maps whitespace, null-rate and duplicate issues to their kinds', () => {
    expect(affectedRowsKindOf(issue({}))).toBe('leading_trailing_whitespace')
    expect(affectedRowsKindOf(issue({ type: 'high_null_rate', severity: 'warning' }))).toBe('high_null_rate')
    expect(affectedRowsKindOf(issue({ type: 'duplicate_rows', column: undefined }))).toBe('duplicate_rows')
  })

  it('opens nothing for an issue with no affected rows or no column', () => {
    expect(affectedRowsKindOf(issue({ affectedRows: 0 }))).toBeNull()
    expect(affectedRowsKindOf(issue({ column: undefined }))).toBeNull()
    expect(affectedRowsKindOf(issue({ type: 'invalid_email', severity: 'warning' }))).toBeNull()
  })
})

describe('row count text', () => {
  it('uses the singular for one row', () => {
    expect(rowCountText(1)).toBe('1 row')
    expect(rowCountText(130)).toBe('130 rows')
  })
})
