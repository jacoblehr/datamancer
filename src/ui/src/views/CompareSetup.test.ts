import { describe, expect, it } from 'vitest'
import type { Column, Dataset } from '../types'
import { fieldStem, suggestFields, suggestKey } from './CompareSetup'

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

describe('suggestFields', () => {
  const typed = (name: string, type: string) => ({ name, type, uniqueCount: 1, nullCount: 0 }) as Column

  it('matches names across case, separators and common aliases, whatever their types', () => {
    const legacy = dataset(1, [typed('Email', 'string'), typed('qty', 'integer'), typed('cust_no', 'string'), typed('notes', 'string')])
    const replacement = dataset(1, [typed('email', 'string'), typed('Quantity', 'string'), typed('customerNumber', 'string'), typed('memo', 'string')])
    expect(suggestFields(legacy, replacement)).toEqual({ Email: 'email', qty: 'Quantity', cust_no: 'customerNumber' })
  })

  it('prefers the exact name and uses each replacement column once', () => {
    const legacy = dataset(1, [typed('amount', 'float'), typed('Amount', 'float')])
    const replacement = dataset(1, [typed('Amount', 'float')])
    expect(suggestFields(legacy, replacement)).toEqual({ Amount: 'Amount' })
  })

  it('folds spellings of the same field', () => {
    expect(fieldStem('E-Mail')).toBe('email')
    expect(fieldStem('e_mail')).toBe('email')
    expect(fieldStem('Postcode')).toBe(fieldStem('zip'))
  })
})
