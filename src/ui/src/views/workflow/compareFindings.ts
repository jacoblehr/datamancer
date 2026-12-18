import type { CompareSummary, FindingRow } from '../../types'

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
  return ({ value_discrepancy: 'Different', tolerated: 'Tolerated', missing: 'Missing', unexpected: 'Unexpected', duplicate_key: 'Duplicate key' } as Record<string, string>)[category ?? ''] ?? category ?? 'Finding'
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

export function alignSourceColumns(expected: Record<string, unknown> | undefined, actual: Record<string, unknown> | undefined, mapped: string[] = []): string[] {
  const names = new Set([...Object.keys(expected ?? {}), ...Object.keys(actual ?? {})])
  return [...new Set([...mapped, ...names])]
}
