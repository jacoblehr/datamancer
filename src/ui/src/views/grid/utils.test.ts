import { describe, expect, it } from 'vitest'
import { NULL_KEY } from './model'
import { columnLabel, formatTsvCell, isActiveColumnFilter, keyValue, valueKey, valueLabel } from './utils'

describe('grid utils', () => {
  it('detects an active filter from a selection or a non-blank condition', () => {
    expect(isActiveColumnFilter(undefined)).toBe(false)
    expect(isActiveColumnFilter({ selected: null, condition: '   ' })).toBe(false)
    expect(isActiveColumnFilter({ selected: null, condition: '>1' })).toBe(true)
    expect(isActiveColumnFilter({ selected: [], condition: '' })).toBe(true)
  })

  it('keys blanks, values and marker-like values', () => {
    expect(valueKey(null)).toBe(NULL_KEY)
    expect(valueKey(undefined)).toBe(NULL_KEY)
    expect(valueKey('')).toBe(NULL_KEY)
    expect(valueKey(0)).toBe('0')
    expect(valueKey(false)).toBe('false')
    expect(valueKey(NULL_KEY)).not.toBe(NULL_KEY)
    expect(keyValue(valueKey(NULL_KEY))).toBe(NULL_KEY)
    expect(keyValue(valueKey('\u0001x'))).toBe('\u0001x')
    expect(valueLabel(NULL_KEY)).toBe('(Blanks)')
    expect(valueLabel(valueKey(NULL_KEY))).toBe(NULL_KEY)
  })

  it('keeps blanks, the literal marker and prefixed values distinct', () => {
    const values = [NULL_KEY, `\u0001${NULL_KEY}`, '\u0001', '\u0001\u0001']
    const keys = [valueKey(null), ...values.map(valueKey)]
    expect(new Set(keys).size).toBe(keys.length)
    expect(keys.slice(1).map(keyValue)).toEqual(values)
    expect(keys.slice(1).map(valueLabel)).toEqual(values)
  })

  it('flattens tabs and newlines for clipboard cells', () => {
    expect(formatTsvCell(null)).toBe('')
    expect(formatTsvCell(undefined)).toBe('')
    expect(formatTsvCell(7)).toBe('7')
    expect(formatTsvCell('a\tb\r\nc\nd')).toBe('a b c d')
  })

  it('labels columns like a spreadsheet', () => {
    expect([0, 1, 25, 26, 27, 51, 52, 701, 702].map(columnLabel)).toEqual(['A', 'B', 'Z', 'AA', 'AB', 'AZ', 'BA', 'ZZ', 'AAA'])
  })
})
