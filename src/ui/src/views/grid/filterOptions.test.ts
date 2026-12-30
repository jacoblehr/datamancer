import { expect, it } from 'vitest'
import type { ColumnProfile } from '../../types'
import { filterOptions, selectedFilterValues } from './filterOptions'
import { lastPageOffset, NULL_KEY } from './model'

it('reports actual page counts alongside profile totals', () => {
  const options = filterOptions(['common', 'rare', 'rare'], {
    name: 'label', inferredType: 'string', nullRate: 0, nullCount: 0, blankCount: 0, blankRate: 0, uniqueRate: 0.1,
    topValues: [{ value: 'common', count: 30, pct: 0.5 }],
  })
  expect(options).toEqual([
    { key: 'common', label: 'common', count: 30, scope: 'dataset' },
    { key: 'rare', label: 'rare', count: 2, scope: 'page' },
  ])
})

it('preserves an active filter when it includes every value on the filtered page', () => {
  const options = filterOptions(['rare'])
  expect(selectedFilterValues(new Set(['rare']), options, ['rare'])).toEqual(['rare'])
  expect(selectedFilterValues(new Set(['rare']), options, null)).toBeNull()
  expect(selectedFilterValues(new Set(), options, null)).toEqual([])
})

it('starts the final page at a page boundary, without duplicating earlier rows', () => {
  expect(lastPageOffset(149, 50)).toBe(100)
  expect(lastPageOffset(100, 50)).toBe(50)
  expect(lastPageOffset(0, 50)).toBe(0)
})

it('lists a literal marker value separately from blanks', () => {
  const options = filterOptions(['__DATAMANCER_NULL__', '', 'x'])
  const keys = options.map((o) => o.key)
  expect(new Set(keys).size).toBe(3)
  expect(options.filter((o) => o.label === '(Empty or null)')).toHaveLength(1)
  expect(options.some((o) => o.label === '__DATAMANCER_NULL__')).toBe(true)
})

const profile = (nullRate: number, topValues: { value: string; count: number }[] = []): ColumnProfile => ({
  name: 'c', inferredType: 'string', nullRate, nullCount: 0, blankCount: 0, blankRate: 0, uniqueRate: 0.5, topValues: topValues.map((t) => ({ ...t, pct: 0 })),
})

it('offers a blank option only when the profile reports blanks, counted per page', () => {
  expect(filterOptions(['x'], profile(0), 100).map((o) => o.key)).toEqual(['x'])
  expect(filterOptions(['x'], profile(0.5), 0).map((o) => o.key)).toEqual(['x'])
  expect(filterOptions(['x'], undefined, 100).map((o) => o.key)).toEqual(['x'])
  const blank = filterOptions(['x'], profile(0.25), 100)[0]
  expect(blank).toEqual({ key: NULL_KEY, label: '(Empty or null)', count: 0, scope: 'page' })
})

it('puts blanks first, then orders by count and label', () => {
  const keys = (values: string[]) => filterOptions(values).map((o) => o.key)
  expect(keys(['b', 'a', 'a', '', 'c', 'c', 'c'])).toEqual([NULL_KEY, 'c', 'a', 'b'])
  expect(keys(['b', 'a'])).toEqual(['a', 'b'])
  expect(filterOptions(['x'], profile(0.1, [{ value: 'x', count: 9 }]), 10)[0].key).toBe(NULL_KEY)
})

it('keeps dataset counts and adds page-only values', () => {
  const options = filterOptions(['common', 'common', 'rare'], profile(0, [{ value: 'common', count: 30 }]))
  expect(options.find((o) => o.key === 'common')).toMatchObject({ count: 30, scope: 'dataset' })
  expect(options.find((o) => o.key === 'rare')).toMatchObject({ count: 1, scope: 'page' })
})

it('only reuses the previous selection when it is the same set', () => {
  const options = filterOptions(['a', 'b'])
  expect(selectedFilterValues(new Set(['a', 'b']), options, ['a'])).toBeNull()
  expect(selectedFilterValues(new Set(['a']), options, ['a', 'b'])).toEqual(['a'])
  expect(selectedFilterValues(new Set(['a']), options, ['b'])).toEqual(['a'])
  expect(selectedFilterValues(new Set(['a', 'b']), options, ['b', 'a'])).toEqual(['b', 'a'])
})

it('does not reuse a previous selection that only partly overlaps', () => {
  const options = filterOptions(['a', 'b', 'c'])
  expect(selectedFilterValues(new Set(['a', 'b']), options, ['a', 'c'])).toEqual(['a', 'b'])
})
