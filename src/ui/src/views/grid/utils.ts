import { NULL_KEY, type ColumnFilterState } from './model'

export function isActiveColumnFilter(filter: ColumnFilterState | undefined) {
  return !!filter && (filter.selected !== null || filter.condition.trim() !== '')
}

export function valueKey(value: unknown) {
  return value == null || value === '' ? NULL_KEY : String(value)
}

export function valueLabel(key: string) {
  return key === NULL_KEY ? '(Blanks)' : key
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
