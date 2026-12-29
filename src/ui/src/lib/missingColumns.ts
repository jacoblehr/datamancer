import type { ColumnMapping, Run } from '../types'

/**
 * The columns a run's files lacked and it went on without stopping: left out
 * because nothing reads them, or filled with empty values. A reference input's
 * columns read "input.column".
 */
export function missingColumns(run: Run): { leftOut: string[]; filledEmpty: string[] } {
  const bindings = [
    ['', run.binding] as const,
    ...Object.entries(run.referenceInputs ?? {}).sort(([a], [b]) => a.localeCompare(b)).map(([name, ref]) => [`${name}.`, ref.binding] as const),
  ]
  const names = (keep: (mapping: ColumnMapping) => boolean | undefined) => bindings.flatMap(([prefix, binding]) =>
    (binding?.columnMappings ?? []).filter((m) => m.missing && keep(m)).map((m) => prefix + m.expectedName))
  return { leftOut: names((m) => m.unused), filledEmpty: names((m) => m.filledEmpty) }
}
