import { describe, expect, it } from 'vitest'
import { gridToSteps } from './toSteps'
import { NULL_KEY } from './model'
import { valueKey } from './utils'

describe('gridToSteps', () => {
  it('turns value selections, conditions and sort into steps', () => {
    const steps = gridToSteps(
      {
        region: { selected: ['North', "O'Neil", NULL_KEY], condition: '' },
        amount: { selected: null, condition: '>= 100' },
        email: { selected: null, condition: 'example' },
      },
      'amount',
      'desc',
    )
    expect(steps).toHaveLength(2)
    expect(steps[0].name).toBe("Keep rows where region is North or O'Neil or blank; amount >= 100; email example")
    expect((steps[0].config.params as { query: string }).query).toBe([
      'SELECT * FROM input',
      `WHERE (coalesce(CAST("region" AS VARCHAR), '') IN ('North', 'O''Neil') OR (coalesce(CAST("region" AS VARCHAR), '') = ''))`,
      `  AND (CASE WHEN TRY_CAST(NULLIF(coalesce(CAST("amount" AS VARCHAR), ''), '') AS DOUBLE) IS NOT NULL`
        + ` THEN TRY_CAST(NULLIF(coalesce(CAST("amount" AS VARCHAR), ''), '') AS DOUBLE) >= 100`
        + ` ELSE coalesce(CAST("amount" AS VARCHAR), '') >= '100' END)`,
      `  AND (contains(lower(coalesce(CAST("email" AS VARCHAR), '')), 'example'))`,
    ].join('\n'))
    expect(steps[1]).toEqual({ name: 'Sort by amount (descending)', config: { op: 'sort_rows', column: '', columns: [], params: { column: 'amount', direction: 'desc' } } })
  })

  it('returns nothing for an unfiltered, unsorted grid', () => {
    expect(gridToSteps({ a: { selected: null, condition: '  ' } }, null, 'asc')).toEqual([])
  })

  it('keeps a literal marker value distinct from blank', () => {
    const [step] = gridToSteps({ region: { selected: [valueKey(NULL_KEY)], condition: '' } }, null, 'asc')
    const query = (step.config.params as { query: string }).query
    expect(query).toContain(`IN ('${NULL_KEY}')`)
    expect(query).not.toContain("= ''")
  })

  const query = (filters: Parameters<typeof gridToSteps>[0]) => {
    const [step] = gridToSteps(filters, null, 'asc')
    return { name: step.name, sql: (step.config.params as { query: string }).query }
  }
  const T = (c: string) => `coalesce(CAST("${c}" AS VARCHAR), '')`

  it('compiles blank conditions in every spelling', () => {
    for (const condition of ['blank', 'BLANK', '=blank', ' =Blank ']) {
      expect(query({ c: { selected: null, condition } }).sql).toBe(`SELECT * FROM input\nWHERE ((${T('c')} = ''))`)
    }
    for (const condition of ['!=blank', '<>BLANK']) {
      expect(query({ c: { selected: null, condition } }).sql).toBe(`SELECT * FROM input\nWHERE (NOT (${T('c')} = ''))`)
    }
  })

  it('compares as text unless both sides are numbers', () => {
    expect(query({ c: { selected: null, condition: "<> o'x" } }).sql).toBe(`SELECT * FROM input\nWHERE (${T('c')} != 'o''x')`)
    expect(query({ c: { selected: null, condition: '= abc' } }).sql).toBe(`SELECT * FROM input\nWHERE (${T('c')} = 'abc')`)
    expect(query({ c: { selected: null, condition: '<>' } }).sql).toBe(`SELECT * FROM input\nWHERE (${T('c')} != '')`)
    const num = `TRY_CAST(NULLIF(${T('c')}, '') AS DOUBLE)`
    expect(query({ c: { selected: null, condition: '<> 2.5' } }).sql)
      .toBe(`SELECT * FROM input\nWHERE (CASE WHEN ${num} IS NOT NULL THEN ${num} != 2.5 ELSE ${T('c')} != '2.5' END)`)
    expect(query({ c: { selected: null, condition: '>= 0x' } }).sql).toBe(`SELECT * FROM input\nWHERE (${T('c')} >= '0x')`)
  })

  it('matches a plain condition as a case-insensitive substring and escapes names', () => {
    expect(query({ 'a"b': { selected: null, condition: 'It\'s' } }).sql)
      .toBe(`SELECT * FROM input\nWHERE (contains(lower(coalesce(CAST("a""b" AS VARCHAR), '')), 'it''s'))`)
  })

  it('summarises selections and conditions in the step name', () => {
    expect(query({ r: { selected: ['a', 'b', 'c'], condition: '' } }).name).toBe('Keep rows where r is a or b or c')
    expect(query({ r: { selected: ['a', 'b', 'c', 'd', 'e'], condition: '' } }).name).toBe('Keep rows where r is a, b, c +2')
    expect(query({ r: { selected: [], condition: '' } })).toEqual({ name: 'Keep rows where r is ', sql: 'SELECT * FROM input\nWHERE false' })
    expect(query({ r: { selected: ['a'], condition: ' x ' }, s: { selected: null, condition: '' } }).name).toBe('Keep rows where r is a and r x')
    expect(gridToSteps({ r: { selected: ['a'], condition: '' } }, 'n', 'asc')[1].name).toBe('Sort by n')
  })

  it('ANDs several columns together', () => {
    const { sql } = query({ a: { selected: ['1'], condition: '' }, b: { selected: null, condition: 'blank' } })
    expect(sql).toBe(`SELECT * FROM input\nWHERE (${T('a')} IN ('1'))\n  AND ((${T('b')} = ''))`)
  })

  it('treats an operator that is not at the start as plain text', () => {
    expect(query({ c: { selected: null, condition: 'a>=3' } }).sql).toContain("contains(lower(")
    expect(query({ c: { selected: null, condition: '>=3 x' } }).sql).not.toContain('TRY_CAST(NULLIF(coalesce(CAST("c" AS VARCHAR), \'\'), \'\') AS DOUBLE) IS NOT NULL THEN')
  })

  it('does not truncate a multiline filter into a numeric comparison', () => {
    expect(query({ c: { selected: null, condition: '>=3\nnext' } }).sql)
      .toBe(`SELECT * FROM input\nWHERE (contains(lower(${T('c')}), '>=3\nnext'))`)
  })

  it('does not name a step after a blank condition', () => {
    expect(query({ r: { selected: ['a'], condition: '   ' } }).name).toBe('Keep rows where r is a')
  })
})
