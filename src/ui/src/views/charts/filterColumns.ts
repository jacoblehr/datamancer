import type { ColumnProfile } from '../../types'

export function filterColumns(allCols: ColumnProfile[], searchQuery: string, typeFilter: string, sortBy: 'name' | 'nullRate' | 'uniqueRate') {
  let result = [...allCols]
  if (searchQuery.trim()) {
    const q = searchQuery.toLowerCase()
    result = result.filter((c) => c.name.toLowerCase().includes(q))
  }
  if (typeFilter !== 'all') {
    result = result.filter((c) => {
      if (typeFilter === 'numeric') return c.inferredType === 'integer' || c.inferredType === 'float'
      return c.inferredType === typeFilter
    })
  }
  if (sortBy === 'nullRate') result.sort((a, b) => b.nullRate - a.nullRate)
  else if (sortBy === 'uniqueRate') result.sort((a, b) => b.uniqueRate - a.uniqueRate)
  else result.sort((a, b) => a.name.localeCompare(b.name))
  return result
}
