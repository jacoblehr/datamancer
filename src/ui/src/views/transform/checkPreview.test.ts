import { describe, expect, it } from 'vitest'
import { checkPreviewText } from './checkPreview'

describe('checkPreviewText', () => {
  it('says a passing rule passes now', () => {
    expect(checkPreviewText({ passes: true, check: 'nonblank', rows: 0 })).toEqual({ passes: true, text: 'All rows pass this rule now.' })
  })
  it('counts failing rows in words, with a singular form', () => {
    expect(checkPreviewText({ passes: false, check: 'nonblank', rows: 4 }).text).toBe('⚠ This rule fails on 4 rows now. You can still add it.')
    expect(checkPreviewText({ passes: false, check: 'unique', rows: 1 }).text).toBe('⚠ This rule fails on 1 row now. You can still add it.')
  })
  it('states a row-count rule with its reason, not a row count', () => {
    const text = checkPreviewText({ passes: false, check: 'row_count', summary: 'check failed: 4 rows, expected at least 5', rows: 0 }).text
    expect(text).toBe('⚠ This rule fails now: 4 rows, expected at least 5. You can still add it.')
  })
})
