import { describe, expect, it } from 'vitest'
import { TYPE_LEGEND, columnTypeMeta, typeMismatch } from './ColumnType'

describe('column types', () => {
  it('flags text that holds another type', () => {
    expect(typeMismatch('string', 'date')).toBe('Stored as string; values look like date')
  })

  it('stays quiet when the types agree, are unknown, or only widen a number', () => {
    expect(typeMismatch('date', 'date')).toBeNull()
    expect(typeMismatch(undefined, 'date')).toBeNull()
    expect(typeMismatch('integer', 'float')).toBeNull()
  })

  it('lists every glyph in the legend', () => {
    expect(TYPE_LEGEND).toBe('T string · # integer · ~ float · ⊞ boolean · D date · {} json')
  })

  it('falls back for an unknown type', () => {
    expect(columnTypeMeta('geometry').label).toBe('Unknown')
  })
})
