import { comparePairs } from '../views/workflow/compareFindings'

const TYPE_WORDS: [RegExp, string][] = [
  [/^(?:u?(?:tiny|small|big|huge)int|u?integer|int\d*|float\d*|double|real|decimal.*)$/i, 'a number'],
  [/^(?:varchar.*|text|string)$/i, 'text'],
  [/^date$/i, 'a date'],
  [/^timestamp.*$/i, 'a date and time'],
  [/^bool(?:ean)?$/i, 'true/false'],
]
const typeWord = (type: string) => TYPE_WORDS.find(([pattern]) => pattern.test(type))?.[1] ?? 'an unknown type'

/**
 * A run error about a compared field in plain words, with the legacy field to
 * open. Null when the error is not recognised.
 */
export function compareRunError(raw: string, config: Record<string, unknown> | undefined): { message: string; field?: string } | null {
  const types = raw.match(/field "((?:[^"\\]|\\.)*)" has incompatible types (.+?) and (.+?)\s*$/)
  if (types) {
    const field = types[1].replace(/\\(["\\])/g, '$1')
    return { field, message: `“${field}” can’t be compared: it is ${typeWord(types[2])} in Legacy and ${typeWord(types[3])} in Replacement. Edit the compare step to read them the same way, or remove the field.` }
  }
  const kind = /Could not convert string .* to DECIMAL\(38,18\)/s.test(raw) ? 'number' : /Could not parse string .* according to format specifier|Date out of range/s.test(raw) ? 'date' : null
  if (!kind) return null
  // The engine does not name the column, so name every field read this way.
  const pattern = kind === 'number' ? /not an exact number/ : /\bstrptime\(/i
  const params = (config?.params ?? {}) as { fields?: Array<Record<string, unknown>> }
  const mapped = new Set(comparePairs(config).map((pair) => pair.expected))
  const read = (params.fields ?? []).flatMap((field) => {
    const expected = String(field.expected ?? '')
    if (!mapped.has(expected)) return []
    if (pattern.test(String(field.expected_expression ?? ''))) return [{ field: expected, column: expected }]
    return pattern.test(String(field.actual_expression ?? '')) ? [{ field: expected, column: String(field.actual) }] : []
  })
  if (read.length === 0) return null
  return { field: read[0].field, message: `Some values in ${read.map((item) => `“${item.column}”`).join(' or ')} can’t be read as ${kind === 'number' ? 'a number' : 'a date'}. Fix the file or change how the column is read.` }
}
