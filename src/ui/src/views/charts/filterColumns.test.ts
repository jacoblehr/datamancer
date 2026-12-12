import { expect, it } from 'vitest'
import { filterColumns } from './filterColumns'
import type { ColumnProfile } from '../../types'

it('filters across both numeric types and sorts without mutating the profile', () => {
  const columns: ColumnProfile[] = [
    { name: 'unit price', inferredType: 'float', nullRate: 0.1, uniqueRate: 0.8 },
    { name: 'unit count', inferredType: 'integer', nullRate: 0.3, uniqueRate: 0.4 },
    { name: 'unit name', inferredType: 'string', nullRate: 0.4, uniqueRate: 0.6 },
    { name: 'total', inferredType: 'integer', nullRate: 0.2, uniqueRate: 0.6 },
  ]
  expect(filterColumns(columns, 'UNIT', 'numeric', 'nullRate').map((c) => c.name)).toEqual(['unit count', 'unit price'])
  expect(columns[0].name).toBe('unit price')
})
