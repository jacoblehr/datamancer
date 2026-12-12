import { NULL_KEY, type ColumnFilterState, type SortDir } from './model'
import { keyValue } from './utils'

export interface StepDraft {
  name: string
  config: Record<string, unknown>
}

const ident = (name: string) => `"${name.replace(/"/g, '""')}"`
const literal = (value: string) => `'${value.replace(/'/g, "''")}'`
// These mirror the backend grid query (duckdb/grid_query.go), so a saved step
// keeps exactly the rows the grid showed.
const text = (column: string) => `coalesce(CAST(${ident(column)} AS VARCHAR), '')`
const blank = (column: string) => `(${text(column)} = '')`

/** SQL for one grid condition: numeric when both sides are numbers, else text. */
function conditionSQL(column: string, raw: string): string | null {
  const condition = raw.trim()
  if (!condition) return null
  const lower = condition.toLowerCase()
  if (lower === 'blank' || lower === '=blank') return blank(column)
  if (lower === '!=blank' || lower === '<>blank') return `NOT ${blank(column)}`
  const match = condition.match(/^(>=|<=|!=|<>|=|>|<)(.*)$/)
  if (!match) return `contains(lower(${text(column)}), ${literal(lower)})`
  const op = match[1] === '<>' ? '!=' : match[1]
  const rhs = match[2].trim()
  if (rhs !== '' && !Number.isNaN(Number(rhs))) {
    const num = `TRY_CAST(NULLIF(${text(column)}, '') AS DOUBLE)`
    return `CASE WHEN ${num} IS NOT NULL THEN ${num} ${op} ${Number(rhs)} ELSE ${text(column)} ${op} ${literal(rhs)} END`
  }
  return `${text(column)} ${op} ${literal(rhs)}`
}

function describeFilter(column: string, filter: ColumnFilterState): string {
  const parts: string[] = []
  if (filter.selected) {
    const shown = filter.selected.map((v) => (v === NULL_KEY ? 'blank' : keyValue(v)))
    parts.push(`${column} is ${shown.length > 3 ? `${shown.slice(0, 3).join(', ')} +${shown.length - 3}` : shown.join(' or ')}`)
  }
  if (filter.condition.trim()) parts.push(`${column} ${filter.condition.trim()}`)
  return parts.join(' and ')
}

/**
 * Turns the grid's column filters and sort into workflow steps, so a view the
 * user built by exploring becomes part of every run: one SQL step keeping the
 * matching rows (compared as text, like the grid), then a sort step.
 */
export function gridToSteps(filters: Record<string, ColumnFilterState>, sortCol: string | null, sortDir: SortDir): StepDraft[] {
  const clauses: string[] = []
  const labels: string[] = []
  for (const [column, filter] of Object.entries(filters)) {
    const parts: string[] = []
    if (filter.selected) {
      const values = filter.selected.filter((v) => v !== NULL_KEY).map(keyValue)
      const options: string[] = []
      if (values.length > 0) options.push(`${text(column)} IN (${values.map(literal).join(', ')})`)
      if (filter.selected.includes(NULL_KEY)) options.push(blank(column))
      parts.push(options.length > 0 ? `(${options.join(' OR ')})` : 'false')
    }
    const condition = conditionSQL(column, filter.condition)
    if (condition) parts.push(`(${condition})`)
    if (parts.length === 0) continue
    clauses.push(parts.join(' AND '))
    labels.push(describeFilter(column, filter))
  }
  const steps: StepDraft[] = []
  if (clauses.length > 0) {
    steps.push({
      name: `Keep rows where ${labels.join('; ')}`,
      config: { op: 'sql', column: '', columns: [], params: { query: `SELECT * FROM input\nWHERE ${clauses.join('\n  AND ')}` } },
    })
  }
  if (sortCol) {
    steps.push({
      name: `Sort by ${sortCol}${sortDir === 'desc' ? ' (descending)' : ''}`,
      config: { op: 'sort_rows', column: '', columns: [], params: { column: sortCol, direction: sortDir } },
    })
  }
  return steps
}
