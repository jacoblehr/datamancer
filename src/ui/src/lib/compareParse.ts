import type { Column } from '../types'

export type ParseKind = 'number' | 'date'
export type CompareSide = 'expected' | 'actual'
export const DATE_ORDERS = [
  { format: '%d/%m/%Y', label: 'Day/Month/Year', example: '31/12/2025' },
  { format: '%m/%d/%Y', label: 'Month/Day/Year', example: '12/31/2025' },
  { format: '%Y-%m-%d', label: 'Year-Month-Day', example: '2025-12-31' },
] as const

export const SIDE_NAME: Record<CompareSide, string> = { expected: 'Legacy', actual: 'Replacement' }
export const KIND_WORD: Record<ParseKind, string> = { number: 'a number', date: 'a date' }

const isNumber = (column: Column) => column.type === 'integer' || column.type === 'float'
const isTimestamp = (column: Column) => column.type === 'date' && /TIMESTAMP/i.test(column.dbType ?? '')

/** As compare.go: equal types, or integer and float. A date and time also needs a time zone, so it is no plain date. */
export function comparableTypes(a: Column, b: Column): boolean {
  return (a.type === b.type && isTimestamp(a) === isTimestamp(b)) || (isNumber(a) && isNumber(b))
}

export function typeWord(column: Column): string {
  if (isNumber(column)) return 'a number'
  if (column.type === 'string') return 'text'
  if (column.type === 'date') return isTimestamp(column) ? 'a date and time' : 'a date'
  if (column.type === 'boolean') return 'true/false'
  return 'an unknown type'
}

/** Which side can be read as the other's type: only text against a number or a date. */
export function parseChoice(legacy: Column, replacement: Column): { side: CompareSide; kind: ParseKind } | null {
  const [side, other] = legacy.type === 'string' ? ['expected' as const, replacement] : ['actual' as const, legacy]
  if ((side === 'actual' && replacement.type !== 'string') || other.type === 'string') return null
  if (isNumber(other)) return { side, kind: 'number' }
  return other.type === 'date' && !isTimestamp(other) ? { side, kind: 'date' } : null
}

export function quoteColumn(name: string): string {
  return `"${name.replace(/"/g, '""')}"`
}

/** Strict on purpose: a value that cannot be read exactly must fail, never become empty or rounded. */
export function parseExpression(kind: ParseKind, column: string, format?: string): string {
  const text = `NULLIF(TRIM(${quoteColumn(column)}), '')`
  if (kind === 'date') return `CAST(strptime(${text}, '${format}') AS DATE)`
  // The same rule as strictDecimalSQL in compare.go: a plain cast rounds past 18 decimal places.
  const digits = `replace(${text}, '_', '')`
  const shape = String.raw`'\s*[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]+)?\s*'`
  const fraction = String.raw`'\.([0-9]*?)0*([eE]|\s*$)'`
  const exponent = String.raw`'[eE]([+-]?[0-9]+)\s*$'`
  const places = `length(regexp_extract(${digits}, ${fraction}, 1)) - coalesce(CAST(nullif(regexp_extract(${digits}, ${exponent}, 1), '') AS INTEGER), 0)`
  return `CAST(CASE WHEN NOT regexp_full_match(${digits}, ${shape}) OR ${places} > 18 THEN 'not an exact number: ' || ${text} ELSE ${text} END AS DECIMAL(38,18))`
}

// The column each cookbook example is mainly about.
const STAND_INS = /^(?:amount|raw|phone|name|code|first_name|mobile|price|qty|ordered|email)$/

/** An example expression with its main stand-in column replaced by the mapped column. */
export function exampleForColumn(expression: string, column?: string): string {
  if (!column) return expression
  let standIn = ''
  return expression.replace(/'(?:[^']|'')*'|"(?:[^"]|"")*"|\b\w+\b/g, (token) => {
    if (!standIn && STAND_INS.test(token)) standIn = token
    return token === standIn ? quoteColumn(column) : token
  })
}
