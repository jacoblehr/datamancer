import type { TransformOp } from '../../types'
import { OP_LABELS } from './stepText'

export const QUICK_COLUMN_OPS: readonly TransformOp[] = [
  'trim', 'lowercase', 'uppercase', 'titlecase', 'parse_number', 'parse_currency', 'parse_date', 'parse_boolean',
  'validate_email', 'validate_url', 'extract_domain',
]

export type StepTarget = { op: TransformOp; column: string; selected?: boolean }

export function stepTargets(columns: readonly string[], focusedColumn: string | null): StepTarget[] {
  const ordered = focusedColumn && columns.includes(focusedColumn)
    ? [focusedColumn, ...columns.filter((c) => c !== focusedColumn)] : columns
  return [
    ...ordered.flatMap((column) => QUICK_COLUMN_OPS.map((op) => ({ op, column, selected: column === focusedColumn }))),
    { op: 'dedup_rows', column: '' },
  ]
}

const normalize = (text: string) => text.trim().toLowerCase().replace(/\s+/g, ' ')
const names = [...QUICK_COLUMN_OPS, 'dedup_rows' as const].flatMap((op) => [
  op, op.replace(/_/g, ' '), normalize(OP_LABELS[op]), ...(op === 'dedup_rows' ? ['dedup', 'duplicates', 'distinct'] : []),
].map((name) => ({ name, op })))

/** Null means this isn't an operation query (the command palette can still search other actions). */
export function matchStepTargets<T extends StepTarget>(query: string, targets: readonly T[]): T[] | null {
  const text = normalize(query).replace(/^add step:?\s+/, '')
  if (!text) return null
  const exact = names.filter(({ name }) => text === name || text.startsWith(`${name} `))
  const [first, ...rest] = text.split(' ')
  // E.g. "trim whitespace" may mean a column literally called "whitespace".
  const explicit = exact.filter(({ name, op }) => targets.some((target) => target.op === op && target.column &&
    normalize(target.column) === text.slice(name.length).trim()))
  const prefixes = explicit.length ? explicit : exact
  const longest = Math.max(...prefixes.map(({ name }) => name.length))
  const ops = prefixes.length ? prefixes.filter(({ name }) => name.length === longest) : names.filter(({ name }) => name.startsWith(first))
  if (!ops.length) return null
  const column = exact.length ? text.slice(longest).trim() : rest.join(' ')
  const matching = targets.filter(({ op }) => ops.some((candidate) => candidate.op === op))
  if (column) {
    const named = matching.filter((target) => normalize(target.column) === column)
    return named.length ? named : matching.filter((target) => target.column && normalize(target.column).includes(column))
  }
  // Only use the selected column when no column was typed. Whole-row ops need none.
  return matching.some((target) => target.selected) ? matching.filter((target) => target.selected || !target.column) : matching
}

export function stepTargetConfig({ op, column }: StepTarget) {
  return { op, column, columns: column ? [column] : [] }
}
