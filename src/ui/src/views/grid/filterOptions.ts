import type { ColumnProfile } from '../../types'
import { NULL_KEY } from './model'
import { valueKey, valueLabel } from './utils'

export interface FilterOption {
  key: string
  label: string
  count: number
  scope: 'dataset' | 'page'
}

/** The popup is a shortlist, not a scan of every distinct value. */
export function filterOptions(values: unknown[], profile?: ColumnProfile, rowCount?: number): FilterOption[] {
  const options = new Map<string, FilterOption>()
  const add = (key: string, count: number, scope: FilterOption['scope']) => {
    options.set(key, { key, label: valueLabel(key), count, scope })
  }
  for (const top of profile?.topValues ?? []) add(valueKey(top.value), top.count, 'dataset')
  const nullCount = Math.round((profile?.nullRate ?? 0) * (rowCount ?? 0))
  // The blank key also matches empty strings. A null count alone is not a
  // whole-dataset count of blanks, so show only its page count.
  if (nullCount > 0) add(NULL_KEY, 0, 'page')
  for (const value of values) {
    const key = valueKey(value)
    const existing = options.get(key)
    if (existing?.scope !== 'dataset') add(key, (existing?.count ?? 0) + 1, 'page')
  }
  return [...options.values()].sort((a, b) => {
    if (a.key === NULL_KEY) return -1
    if (b.key === NULL_KEY) return 1
    return b.count - a.count || a.label.localeCompare(b.label)
  })
}

export function selectedFilterValues(selected: Set<string>, options: FilterOption[], previous: string[] | null): string[] | null {
  // Opening and reapplying a value filter must not silently broaden it just
  // because every offered value on this (already filtered) page is selected.
  if (previous && previous.length === selected.size && previous.every((key) => selected.has(key))) return previous
  return options.every(({ key }) => selected.has(key)) ? null : [...selected]
}
