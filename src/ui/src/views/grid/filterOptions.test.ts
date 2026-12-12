import { expect, it } from 'vitest'
import { filterOptions, selectedFilterValues } from './filterOptions'
import { lastPageOffset } from './model'

it('reports actual page counts alongside profile totals', () => {
  const options = filterOptions(['common', 'rare', 'rare'], {
    name: 'label', inferredType: 'string', nullRate: 0, uniqueRate: 0.1,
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
  const options = filterOptions(['__REFINERY_NULL__', '', 'x'])
  const keys = options.map((o) => o.key)
  expect(new Set(keys).size).toBe(3)
  expect(options.filter((o) => o.label === '(Blanks)')).toHaveLength(1)
  expect(options.some((o) => o.label === '__REFINERY_NULL__')).toBe(true)
})
