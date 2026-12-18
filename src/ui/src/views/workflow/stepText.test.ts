import { describe, expect, it } from 'vitest'
import { describeConfig, OP_LABELS, opLabel, stepSubtitle } from './stepText'
import type { WorkflowStep } from '../../types'

describe('stepSubtitle', () => {
  const step = (name: string, config: Record<string, unknown>) => ({ name, config } as unknown as WorkflowStep)
  it('hides a summary that only repeats the name', () => {
    expect(stepSubtitle(step('Lowercase emails', { op: 'lowercase', column: 'email' }))).toBeNull()
    expect(stepSubtitle(step('Lowercase email', { op: 'lowercase', column: 'email' }))).toBeNull()
  })
  it('keeps a summary that adds detail', () => {
    expect(stepSubtitle(step('Trim whitespace', { op: 'trim', columns: ['customer', 'email'] })))
      .toBe('Trim whitespace in customer, email')
    expect(stepSubtitle(step('New step', {}))).toBe('Not configured yet')
  })
})

describe('describeConfig', () => {
  it('summarises the sample workflow steps in plain language', () => {
    expect(describeConfig({ op: 'trim', columns: ['customer', 'email', 'region'], column: 'customer' }))
      .toBe('Trim whitespace in customer, email +1')
    expect(describeConfig({ op: 'map_enum', column: 'region', params: { mapping: { N: 'North', S: 'South' } } }))
      .toBe('Map 2 values in region')
    expect(describeConfig({ op: 'filter_rows', params: { expression: 'status == "test"', mode: 'remove' } }))
      .toBe('Remove rows where status == "test"')
    expect(describeConfig({ op: 'dedup_rows', params: { columns: ['order_id'], keep: 'first' } }))
      .toBe('Remove duplicate rows by order_id')
    expect(describeConfig({ op: 'join', params: { input: 'prices', on: ['sku'], how: 'left' } }))
      .toBe('Left join prices on sku')
    expect(describeConfig({ op: 'replace', column: 'amount', params: { from: ' USD', to: '' } }))
      .toBe('Replace " USD" with "" in amount')
    expect(describeConfig({ op: 'validate_email', column: 'email' })).toBe('Blank invalid emails in email')
    expect(describeConfig({ op: 'aggregate', params: { groupBy: ['region'], aggregations: [{ fn: 'count' }, { fn: 'sum', column: 'amount' }] } }))
      .toBe('Summarise 2 values by region')
    expect(describeConfig({ op: 'rename_columns', params: { mapping: { qty: 'quantity' } } })).toBe('Rename qty → quantity')
    expect(describeConfig({ op: 'select_columns', params: { columns: ['a', 'b', 'c'], mode: 'drop' } })).toBe('Drop a, b +1')
    expect(describeConfig({ op: 'cast', column: 'qty', params: { type: 'integer' } })).toBe('Convert qty to integer')
  })

  it('names keyed reference replacements', () => {
    expect(describeConfig({ op: 'replace_from_input', column: 'email', params: { input: 'fixes', key: 'id', value: 'email' } }))
      .toBe('Replace email from fixes by id')
  })

  // Saved recipes can hold partial or hand-edited configs; the step list
  // must still render a summary for every operation.
  it.each(Object.keys(OP_LABELS))('summarises %s with missing or malformed params', (op) => {
    for (const params of [undefined, {}, { columns: 'a', mapping: 3, aggregations: 'x', groupBy: null, on: 1, check: 'unique' }]) {
      const text = describeConfig({ op, params, columns: params ? 7 : undefined })
      expect(typeof text).toBe('string')
      expect(text.length).toBeGreaterThan(0)
      expect(text).not.toMatch(/undefined|\[object Object\]/)
    }
  })

  it('handles unconfigured steps', () => {
    expect(describeConfig({})).toBe('Not configured yet')
    expect(describeConfig({ op: 'trim' })).toBe('Trim whitespace in …')
  })
})

describe('opLabel', () => {
  it('states the effect of value-blanking operations', () => {
    expect(opLabel('validate_email')).toContain('blank invalid')
    expect(opLabel('unknown_op')).toBe('unknown op')
  })
})
