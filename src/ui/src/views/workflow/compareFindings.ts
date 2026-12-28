import type { CompareSummary, FindingRow } from '../../types'

// Status text on the finding tints, where the shared danger and warning tokens fall below 4.5:1.
// Written as values because these shades are only for tinted finding values: red-400 dark, red-800 and amber-800 light.
export const RED_TEXT = 'text-[rgb(248_113_113)] [[data-theme=light]_&]:text-[rgb(153_27_27)]'
export const AMBER_TEXT = 'text-warning [[data-theme=light]_&]:text-[rgb(146_64_14)]'

const META_KEYS = new Set(['id', 'category', 'fieldResult', 'field_result', 'field', 'expected', 'actual', 'delta', 'tolerance', 'reason', 'rowCount', 'row_count', 'expectedRowIds', 'actualRowIds', 'expected_row_ids', 'actual_row_ids', 'expectedRawKey', 'actualRawKey', 'expectedType', 'actualType', 'expected_raw_key', 'actual_raw_key', 'expected_type', 'actual_type'])

export function completeKey(row: FindingRow): Record<string, string> {
  return Object.fromEntries(Object.entries(row)
    .filter(([key, value]) => !META_KEYS.has(key) && value !== undefined && value !== null)
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([key, value]) => [key, String(value)]))
}

export function serializeCompleteKey(key: Record<string, unknown>): string {
  return JSON.stringify(Object.fromEntries(Object.entries(key).sort(([a], [b]) => a.localeCompare(b))))
}

export function findingIdentity(row: FindingRow): string {
  return [row.category ?? '', serializeCompleteKey(completeKey(row)), row.field ?? ''].join('|')
}

function findingValues(row: FindingRow): string {
  return JSON.stringify([row.category ?? '', row.fieldResult ?? '', row.expected ?? null, row.actual ?? null])
}

export type RerunFindingStatus = 'Cleared' | 'Still present' | 'Changed'

export function rerunFindingStatus(original: FindingRow, next: FindingRow[], persisted = true): RerunFindingStatus | null {
  if (!persisted) return null
  const identity = findingIdentity(original)
  const match = next.find((row) => findingIdentity(row) === identity)
    ?? next.find((row) => serializeCompleteKey(completeKey(row)) === serializeCompleteKey(completeKey(original)) && row.field === original.field)
  if (!match) return 'Cleared'
  return findingValues(match) === findingValues(original) ? 'Still present' : 'Changed'
}

function summaryVector(summary: CompareSummary): number[] {
  return [summary.discrepant, summary.tolerated, summary.missing, summary.unexpected, summary.expectedDuplicateKeys + summary.actualDuplicateKeys]
}

export function rerunSummaryStatus(previous: CompareSummary | null | undefined, current: CompareSummary | null | undefined): RerunFindingStatus | null {
  if (!previous || !current) return null
  const before = summaryVector(previous)
  const after = summaryVector(current)
  if (before.some((count) => count > 0) && after.every((count) => count === 0)) return 'Cleared'
  return before.every((count, index) => count === after[index]) ? 'Still present' : 'Changed'
}

export function categoryDeltas(previous: CompareSummary, current: CompareSummary): Record<string, number> {
  return {
    value_discrepancy: (current.discrepant - current.tolerated) - (previous.discrepant - previous.tolerated),
    tolerated: current.tolerated - previous.tolerated,
    missing: current.missing - previous.missing,
    unexpected: current.unexpected - previous.unexpected,
    duplicate_key: (current.expectedDuplicateKeys + current.actualDuplicateKeys) - (previous.expectedDuplicateKeys + previous.actualDuplicateKeys),
  }
}

export function summaryCategories(summary: CompareSummary): Array<{ id: string; label: string; count: number }> {
  return [
    { id: 'value_discrepancy', label: 'Different', count: Math.max(0, summary.discrepant - summary.tolerated) },
    { id: 'tolerated', label: 'Tolerated', count: summary.tolerated },
    { id: 'missing', label: 'Missing', count: summary.missing },
    { id: 'unexpected', label: 'Unexpected', count: summary.unexpected },
    { id: 'duplicate_key', label: 'Duplicate key', count: summary.expectedDuplicateKeys + summary.actualDuplicateKeys },
  ]
}

export function categoryLabel(category?: string): string {
  return ({ value_discrepancy: 'Different', tolerated: 'Tolerated', missing: 'Missing', unexpected: 'Unexpected', duplicate_key: 'Duplicate key', match: 'Key matched' } as Record<string, string>)[category ?? ''] ?? category ?? 'Finding'
}

export function isCompleteKey(key: Record<string, string>, keyColumns: string[]): boolean {
  return keyColumns.length > 0 && keyColumns.every((column) => key[column]?.trim())
}

export function queryKeyIfComplete(key: Record<string, string>, keyColumns: string[]): Record<string, string> | undefined {
  return isCompleteKey(key, keyColumns) ? Object.fromEntries(keyColumns.map((column) => [column, key[column].trim()])) : undefined
}

export function sourceGroupLabel(row: FindingRow): string | undefined {
  if (!row.reason && row.category !== 'duplicate_key') return undefined
  const count = row.rowCount ?? row.expectedRowIds?.length ?? row.actualRowIds?.length ?? 0
  return `${row.reason ?? 'duplicate'} · ${count} rows${count > 50 ? ' (showing up to 50)' : ''}`
}

/** One mapped column pair of a compare step: a key or a compared field. */
export interface ColumnPair { expected: string; actual: string }

/** The key and field pairs a compare step's config maps, keys first. */
export function comparePairs(config: Record<string, unknown> | undefined): ColumnPair[] {
  const params = (config?.params ?? {}) as { keys?: unknown; fields?: unknown }
  const valid = (list: unknown): ColumnPair[] => (Array.isArray(list) ? list : []).flatMap((item) => {
    const pair = item as Partial<ColumnPair> | null
    return pair && typeof pair.expected === 'string' && typeof pair.actual === 'string' ? [{ expected: pair.expected, actual: pair.actual }] : []
  })
  return [...valid(params.keys), ...valid(params.fields)]
}

/**
 * A compared value without the engine's type tag: the backend records
 * `DOUBLE:250.0` so exact comparison stays type-aware, but people read `250.0`.
 */
export function untagged(value: FindingRow['expected'], type?: string): FindingRow['expected'] {
  if (typeof value !== 'string' || !type) return value
  return value.startsWith(`${type}:`) ? value.slice(type.length + 1) : value
}

/**
 * What a findings-table cell shows for one side. A missing record is present
 * in legacy and absent in the replacement (and the reverse for unexpected); a
 * duplicate key reports how many rows share it on each side.
 */
export function findingCell(row: FindingRow, side: 'expected' | 'actual'): string {
  if (row.category === 'missing') return side === 'expected' ? 'Present' : 'Absent'
  if (row.category === 'unexpected') return side === 'expected' ? 'Absent' : 'Present'
  // A match row says the key matched; it carries no field values.
  if (row.category === 'match') return 'Present'
  if (row.category === 'duplicate_key') {
    const count = (side === 'expected' ? row.expectedRowIds : row.actualRowIds)?.length ?? 0
    if (count === 0) return 'None'
    return `${count >= 50 ? '50+' : count.toLocaleString()} ${count === 1 ? 'row' : 'rows'}`
  }
  const value = side === 'expected' ? untagged(row.expected, row.expectedType) : untagged(row.actual, row.actualType)
  return value == null ? 'Absent' : String(value)
}

/**
 * A delta or tolerance as people read it: a dash when there is none, and
 * DECIMAL(38,18) values without their padding (`25.000000000000000000` → `25`).
 */
export function findingMeasure(value: FindingRow['delta']): string {
  if (value == null || value === '') return '\u2014'
  const text = String(value)
  return /^-?\d+\.\d+$/.test(text) ? text.replace(/\.?0+$/, '') : text
}

/** One line of a paired source record: the legacy and replacement columns shown side by side. */
export interface SourcePairRow {
  label: string
  expectedColumn?: string
  actualColumn?: string
  /** A mapped pair present in both source records, so a difference is meaningful. */
  compared: boolean
}

/**
 * Lines up two source records by the compare step's mapping, so `customer_id`
 * sits beside `external_id` instead of each showing as absent from the other.
 * Order: the finding's own field, mapped pairs, same-named columns, then
 * columns only one side has.
 */
export function pairSourceColumns(expected: Record<string, unknown> | undefined, actual: Record<string, unknown> | undefined, pairs: ColumnPair[] = [], focus?: ColumnPair): SourcePairRow[] {
  const has = (record: Record<string, unknown> | undefined, column: string) => Boolean(record && column && Object.prototype.hasOwnProperty.call(record, column))
  const inExpected = (column: string) => has(expected, column)
  const inActual = (column: string) => has(actual, column)
  const usedExpected = new Set<string>()
  const usedActual = new Set<string>()
  const out: SourcePairRow[] = []
  const add = (pair: ColumnPair, mapped: boolean) => {
    const e = inExpected(pair.expected) && !usedExpected.has(pair.expected) ? pair.expected : undefined
    const a = inActual(pair.actual) && !usedActual.has(pair.actual) ? pair.actual : undefined
    if (!e && !a) return
    if (e) usedExpected.add(e)
    if (a) usedActual.add(a)
    const label = e && a && e !== a ? `${e} \u2194 ${a}` : (e ?? a ?? '')
    out.push({ label, expectedColumn: e, actualColumn: a, compared: mapped && Boolean(e && a) })
  }
  if (focus) add(focus, true)
  for (const pair of pairs) add(pair, true)
  // Without a known mapping, same-named columns are the best available pairing.
  for (const column of Object.keys(expected ?? {})) if (inActual(column)) add({ expected: column, actual: column }, pairs.length === 0)
  for (const column of Object.keys(expected ?? {})) add({ expected: column, actual: '' }, false)
  for (const column of Object.keys(actual ?? {})) add({ expected: '', actual: column }, false)
  return out
}

export function alignSourceColumns(expected: Record<string, unknown> | undefined, actual: Record<string, unknown> | undefined, mapped: string[] = []): string[] {
  const names = new Set([...Object.keys(expected ?? {}), ...Object.keys(actual ?? {})])
  return [...new Set([...mapped, ...names])]
}
