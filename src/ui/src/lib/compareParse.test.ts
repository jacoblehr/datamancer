import { describe, expect, it } from 'vitest'
import type { Column } from '../types'
import { comparableTypes, exampleForColumn, parseChoice, parseExpression, typeWord } from './compareParse'
import { compareRunError } from './compareRunError'

const column = (type: Column['type'], dbType?: string) => ({ name: 'c', type, dbType, nullCount: 0, uniqueCount: 0 }) as Column

describe('compare field types', () => {
  it('follows the engine rule', () => {
    expect(comparableTypes(column('integer'), column('float'))).toBe(true)
    expect(comparableTypes(column('string'), column('integer'))).toBe(false)
  })

  it('offers a parse only for text against a number or a date', () => {
    expect(parseChoice(column('integer'), column('string'))).toEqual({ side: 'actual', kind: 'number' })
    expect(parseChoice(column('string'), column('date', 'DATE'))).toEqual({ side: 'expected', kind: 'date' })
    expect(parseChoice(column('string'), column('date', 'TIMESTAMP'))).toBeNull()
    expect(parseChoice(column('boolean'), column('string'))).toBeNull()
    expect(parseChoice(column('integer'), column('date'))).toBeNull()
    expect(typeWord(column('date', 'TIMESTAMP'))).toBe('a date and time')
  })

  it('does not compare a date with a date and time', () => {
    expect(comparableTypes(column('date', 'DATE'), column('date', 'TIMESTAMP'))).toBe(false)
    expect(comparableTypes(column('date', 'TIMESTAMP'), column('date', 'DATE'))).toBe(false)
    expect(comparableTypes(column('date', 'DATE'), column('date', 'DATE'))).toBe(true)
    expect(parseChoice(column('date', 'DATE'), column('date', 'TIMESTAMP'))).toBeNull()
  })

  it('writes strict casts with quoted column names', () => {
    expect(parseExpression('number', 'a"b')).toContain(`ELSE NULLIF(TRIM("a""b"), '') END AS DECIMAL(38,18))`)
    expect(parseExpression('date', 'on', '%m/%d/%Y')).toBe(`CAST(strptime(NULLIF(TRIM("on"), ''), '%m/%d/%Y') AS DATE)`)
  })

  it('puts the mapped column into examples, leaving literals alone', () => {
    expect(exampleForColumn(`coalesce(amount, 'raw amount')`, 'total')).toBe(`coalesce("total", 'raw amount')`)
    expect(exampleForColumn('CAST(raw AS DATE)')).toBe('CAST(raw AS DATE)')
  })

  it('replaces the main stand-in of every strict cookbook example', () => {
    const examples = [
      "regexp_replace(phone, '[^0-9+]', '', 'g')", "regexp_replace(trim(name), '\\s+', ' ', 'g')", 'left(code, 3)',
      "concat_ws(' ', first_name, last_name)", "coalesce(nullif(trim(mobile), ''), phone)", 'round(price * quantity, 2)',
      'qty / nullif(total, 0)', "strftime(ordered, '%Y-%m')", "date_diff('day', ordered, shipped)",
      "CASE WHEN qty >= 100 THEN 'bulk' WHEN qty >= 10 THEN 'regular' ELSE 'small' END", 'lower(strip_accents(name))',
      "split_part(email, '@', 2)", "nullif(trim(name), '')",
    ]
    for (const example of examples) expect(exampleForColumn(example, 'total')).toContain('"total"')
    expect(exampleForColumn("coalesce(nullif(trim(mobile), ''), phone)", 'tel')).toBe(`coalesce(nullif(trim("tel"), ''), phone)`)
    expect(exampleForColumn(examples[9], 'n')).not.toContain('qty')
  })
})

describe('compare run errors', () => {
  it('puts an impossible date in plain words', () => {
    const dates = { params: { keys: [], fields: [{ expected: 'day', actual: 'day', actual_expression: parseExpression('date', 'day', '%d/%m/%Y') }] } }
    expect(compareRunError('Step "Verify exports": Conversion Error: Date out of range: 2025-2-31', dates)).toEqual({ field: 'day', message: 'Some values in “day” can’t be read as a date. Fix the file or change how the column is read.' })
  })

  const config = { params: { keys: [], fields: [{ expected: 'total', actual: 'sum', actual_expression: parseExpression('number', 'sum') }] } }

  it('says which field cannot be compared and why', () => {
    expect(compareRunError('step "Verify exports": compare: field "total" has incompatible types DECIMAL(5,2) and VARCHAR', config)).toEqual({
      field: 'total', message: '“total” can’t be compared: it is a number in Legacy and text in Replacement. Edit the compare step to read them the same way, or remove the field.',
    })
  })

  it('names the parsed column for a strict parse failure', () => {
    expect(compareRunError("Conversion Error: Could not convert string '1,50' to DECIMAL(38,18)", config)?.message)
      .toBe('Some values in “sum” can’t be read as a number. Fix the file or change how the column is read.')
  })

  it('leaves other errors unchanged', () => {
    expect(compareRunError('disk full', config)).toBeNull()
    expect(compareRunError("Conversion Error: Could not convert string 'x' to DECIMAL(38,18)", { params: {} })).toBeNull()
  })
})
