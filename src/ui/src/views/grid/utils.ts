import { NULL_KEY, type ColumnFilterState } from './model'

export function isActiveColumnFilter(filter: ColumnFilterState | undefined) {
  return !!filter && (filter.selected !== null || filter.condition.trim() !== '')
}

const ESCAPE = '\u0001'

/**
 * Filter keys are strings, with NULL_KEY standing for blank. A real value that
 * could be mistaken for the marker (or for an escaped value) gets an escape
 * prefix, so the mapping from value to key stays one-to-one.
 */
export function valueKey(value: unknown) {
  if (value == null || value === '') return NULL_KEY
  const text = String(value)
  return text === NULL_KEY || text.startsWith(ESCAPE) ? ESCAPE + text : text
}

/** The cell text a non-blank key stands for. */
export function keyValue(key: string) {
  return key.startsWith(ESCAPE) ? key.slice(ESCAPE.length) : key
}

export function valueLabel(key: string) {
  return key === NULL_KEY ? '(Blanks)' : keyValue(key)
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
