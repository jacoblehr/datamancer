import { NULL_KEY, type ColumnFilterState, type SortDir } from './model'

export function isActiveColumnFilter(filter: ColumnFilterState | undefined) {
  return !!filter && (filter.selected !== null || filter.condition.trim() !== '')
}

export function valueKey(value: unknown) {
  return value == null || value === '' ? NULL_KEY : String(value)
}

export function valueLabel(key: string) {
  return key === NULL_KEY ? '(Blanks)' : key
}

export function matchesCondition(value: unknown, rawCondition: string) {
  const condition = rawCondition.trim()
  if (!condition) return true
  const lowerCondition = condition.toLowerCase()
  const key = valueKey(value)
  const valueString = key === NULL_KEY ? '' : String(value)

  if (lowerCondition === 'blank' || lowerCondition === '=blank') return key === NULL_KEY
  if (lowerCondition === '!=blank' || lowerCondition === '<>blank') return key !== NULL_KEY

  const opMatch = condition.match(/^(>=|<=|!=|<>|=|>|<)(.*)$/)
  if (!opMatch) return valueString.toLowerCase().includes(lowerCondition)

  const [, op, rhsRaw] = opMatch
  const rhs = rhsRaw.trim()
  const lhsNum = Number(valueString)
  const rhsNum = Number(rhs)
  const bothNumeric = valueString !== '' && rhs !== '' && !Number.isNaN(lhsNum) && !Number.isNaN(rhsNum)

  if (bothNumeric) {
    if (op === '>') return lhsNum > rhsNum
    if (op === '<') return lhsNum < rhsNum
    if (op === '>=') return lhsNum >= rhsNum
    if (op === '<=') return lhsNum <= rhsNum
    if (op === '!=' || op === '<>') return lhsNum !== rhsNum
    if (op === '=') return lhsNum === rhsNum
  }

  const cmp = valueString.localeCompare(rhs)
  if (op === '>') return cmp > 0
  if (op === '<') return cmp < 0
  if (op === '>=') return cmp >= 0
  if (op === '<=') return cmp <= 0
  if (op === '!=' || op === '<>') return valueString !== rhs
  if (op === '=') return valueString === rhs
  return true
}

export function compareValues(a: unknown, b: unknown, dir: SortDir) {
  if (a == null && b == null) return 0
  if (a == null) return dir === 'asc' ? 1 : -1
  if (b == null) return dir === 'asc' ? -1 : 1
  const n = Number(a)
  const m = Number(b)
  if (!Number.isNaN(n) && !Number.isNaN(m)) return dir === 'asc' ? n - m : m - n
  return dir === 'asc' ? String(a).localeCompare(String(b)) : String(b).localeCompare(String(a))
}

export function formatTsvCell(value: unknown) {
  if (value == null) return ''
  return String(value).replace(/\t/g, ' ').replace(/\r?\n/g, ' ')
}

export function columnLabel(index: number) {
  let label = ''
  let n = index + 1
  while (n > 0) {
    const rem = (n - 1) % 26
    label = String.fromCharCode(65 + rem) + label
    n = Math.floor((n - 1) / 26)
  }
  return label
}
