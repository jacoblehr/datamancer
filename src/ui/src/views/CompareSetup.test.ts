import { describe, expect, it } from 'vitest'
import type { Column, Dataset } from '../types'
import { suggestKey } from './CompareSetup'

const column = (name: string, uniqueCount: number, nullCount = 0) => ({ name, type: 'string', uniqueCount, nullCount }) as Column
const dataset = (rowCount: number, columns: Column[]) => ({ id: 'd', name: 'd', rowCount, columns }) as Dataset

describe('suggestKey', () => {
  it('picks a same-named column that identifies every row on both sides, preferring ID-like names', () => {
    const legacy = dataset(3, [column('status', 3), column('Customer_ID', 3), column('region', 2)])
    const replacement = dataset(4, [column('customer_id', 4), column('status', 4)])
    expect(suggestKey(legacy, replacement)).toEqual({ expected: 'Customer_ID', actual: 'customer_id' })
  })

  it('suggests nothing when no column is a clean key on both sides', () => {
    expect(suggestKey(dataset(3, [column('id', 2)]), dataset(3, [column('id', 3)]))).toBeNull()
    expect(suggestKey(dataset(3, [column('id', 3, 1)]), dataset(3, [column('id', 3)]))).toBeNull()
    expect(suggestKey(dataset(3, [column('id', 3)]), dataset(3, [column('external_id', 3)]))).toBeNull()
  })
})
