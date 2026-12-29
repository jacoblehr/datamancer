import type { Run } from '../types'

const NAMED_MAX = 5

/**
 * How many of the expected columns a run's files had, naming those they lacked.
 * The run summary and the history row both use it, so they cannot disagree.
 * `missing` is empty when every column was found.
 */
export function columnMatch(run: Run): { total: number; missing: string[]; label: string } {
  const refs = Object.values(run.referenceInputs ?? {})
  const mappings = [run.binding, ...refs.map((ref) => ref.binding)].flatMap((b) => b?.columnMappings ?? [])
  const missing = mappings.filter((m) => m.missing).map((m) => m.expectedName)
  if (mappings.length === 0) return { total: 0, missing, label: '' }
  const matched = `Matched ${mappings.length - missing.length}/${mappings.length} columns`
  if (missing.length === 0) return { total: mappings.length, missing, label: matched }
  const more = missing.length > NAMED_MAX ? ` and ${missing.length - NAMED_MAX} more` : ''
  return { total: mappings.length, missing, label: `${matched} · not in this file: ${missing.slice(0, NAMED_MAX).join(', ')}${more}` }
}
