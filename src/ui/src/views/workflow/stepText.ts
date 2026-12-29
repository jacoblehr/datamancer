import type { TransformOp, WorkflowStep } from '../../types'

/**
 * Operation names that say what happens to the data, including whether
 * values are changed, blanked, or rows are removed.
 */
export const OP_LABELS: Record<TransformOp, string> = {
  trim: 'Trim whitespace',
  lowercase: 'Lowercase',
  uppercase: 'Uppercase',
  titlecase: 'Title Case',
  parse_date: 'Parse dates (blank if unreadable)',
  parse_number: 'Parse numbers (blank if unreadable)',
  parse_currency: 'Parse currency (blank if unreadable)',
  parse_json: 'Parse JSON',
  parse_boolean: 'Parse yes/no values',
  extract_domain: 'Extract domain',
  extract_regex: 'Extract with pattern',
  split: 'Split text',
  replace: 'Find and replace',
  map_enum: 'Map values',
  fill_null: 'Fill empty values',
  validate_email: 'Validate email (blank invalid)',
  validate_url: 'Validate URL (blank invalid)',
  validate_regex: 'Validate pattern (blank non-matching)',
  derived: 'New column from expression',
  filter_rows: 'Keep or remove rows',
  dedup_rows: 'Remove duplicate rows',
  sort_rows: 'Sort rows',
  slice_rows: 'Keep a range of rows',
  sql: 'SQL query',
  join: 'Join another input',
  union: 'Append another input',
  compare: 'Compare another input',
  replace_from_input: 'Replace from input',
  select_columns: 'Keep or drop columns',
  rename_columns: 'Rename columns',
  cast: 'Change type (blank if unconvertible)',
  aggregate: 'Group and summarise',
  assert: 'Check (fail the run if not met)',
}

export function opLabel(op: string): string {
  return OP_LABELS[op as TransformOp] ?? op.replace(/_/g, ' ')
}

type Config = Record<string, unknown>

function str(value: unknown): string {
  return typeof value === 'string' ? value : value == null ? '' : String(value)
}

function list(value: unknown): string[] {
  return Array.isArray(value) ? value.map(str).filter(Boolean) : []
}

function columnsOf(config: Config): string[] {
  const columns = list(config.columns)
  if (columns.length > 0) return columns
  const column = str(config.column)
  return column ? [column] : []
}

function names(columns: string[]): string {
  if (columns.length <= 2) return columns.join(', ')
  return `${columns.slice(0, 2).join(', ')} +${columns.length - 2}`
}

function quoted(value: unknown): string {
  return `"${str(value)}"`
}

/**
 * One-line plain-language summary of a step's configuration, e.g.
 * "Map 9 values in region" or "Remove rows where status == "test"".
 */
export function describeConfig(config: Config | undefined): string {
  if (!config || !config.op) return 'Not configured yet'
  const op = str(config.op) as TransformOp
  const params = (config.params ?? {}) as Config
  const cols = names(columnsOf(config))
  const target = str(config.outputColumn)
  const into = target ? ` → ${target}` : ''
  switch (op) {
    case 'trim': return `Trim whitespace in ${cols || '…'}`
    case 'lowercase': return `Lowercase ${cols || '…'}`
    case 'uppercase': return `Uppercase ${cols || '…'}`
    case 'titlecase': return `Title-case ${cols || '…'}`
    case 'parse_date': return `Parse dates in ${cols || '…'}${params.format ? ` as ${str(params.format)}` : ''}${into}`
    case 'parse_number': return `Parse numbers in ${cols || '…'}${into}`
    case 'parse_currency': return `Parse currency in ${cols || '…'}${into}`
    case 'parse_boolean': return `Parse yes/no in ${cols || '…'}${into}`
    case 'parse_json': return `Parse JSON in ${cols || '…'}${params.key ? `, key ${str(params.key)}` : ''}${into}`
    case 'extract_domain': return `Extract domain from ${cols || '…'}${into}`
    case 'extract_regex': return `Extract /${str(params.pattern)}/ from ${cols || '…'}${into}`
    case 'split': return `Split ${cols || '…'} on ${quoted(params.sep)}${into}`
    case 'replace': return `Replace ${params.mode === 'exact' ? 'whole-cell ' : ''}${quoted(params.from)} with ${quoted(params.to)} in ${cols || '…'}`
    case 'map_enum': {
      const mapping = (params.mapping ?? {}) as Config
      const n = Object.keys(mapping).length
      return `Map ${n} value${n === 1 ? '' : 's'} in ${cols || '…'}`
    }
    case 'fill_null': return `Fill empty ${cols || '…'} with ${quoted(params.value)}`
    case 'validate_email': return `Blank invalid emails in ${cols || '…'}`
    case 'validate_url': return `Blank invalid URLs in ${cols || '…'}`
    case 'validate_regex': return `Blank ${cols || '…'} not matching /${str(params.pattern)}/`
    case 'derived': return `${target || 'New column'} = ${str(params.expression) || '…'}`
    case 'filter_rows':
      return `${params.mode === 'remove' ? 'Remove' : 'Keep'} rows where ${str(params.expression) || '…'}`
    case 'dedup_rows': {
      const by = list(params.columns)
      return `Remove duplicate rows${by.length ? ` by ${names(by)}` : ''}${params.keep === 'last' ? ', keep last' : ''}`
    }
    case 'sort_rows': return `Sort by ${str(params.column) || '…'}${params.direction === 'desc' ? ' (descending)' : ''}`
    case 'slice_rows': {
      const start = Number(params.start ?? 0)
      return params.count != null ? `Keep ${str(params.count)} rows from row ${start}` : `Keep rows from row ${start}`
    }
    case 'sql': return 'SQL query over the data'
    case 'join': {
      const on = list(params.on).length ? list(params.on) : [str(params.on)].filter(Boolean)
      const other = str(params.input) || 'a dataset'
      return `${params.how === 'inner' ? 'Inner' : 'Left'} join ${other} on ${names(on) || '…'}`
    }
    case 'union': return `Append rows from ${str(params.input) || 'a dataset'}`
    case 'compare': return `Compare with ${str(params.input) || 'another input'}`
    case 'select_columns': {
      const listed = list(params.columns)
      return `${params.mode === 'drop' ? 'Drop' : 'Keep only'} ${names(listed) || '…'}`
    }
    case 'rename_columns': {
      const pairs = Object.entries((params.mapping ?? {}) as Config)
      if (pairs.length === 1) return `Rename ${pairs[0][0]} → ${str(pairs[0][1])}`
      return `Rename ${pairs.length} columns`
    }
    case 'replace_from_input': return `Replace ${cols || '…'} from ${str(params.input) || '…'} by ${str(params.key) || '…'}`
    case 'cast': return `Convert ${cols || '…'} to ${str(params.type) || '…'}${into}`
    case 'assert': {
      if (params.check === 'unique') return `Check ${names(list(params.columns)) || '…'} ${list(params.columns).length > 1 ? 'are' : 'is'} unique`
      if (params.check === 'nonblank') return `Check ${str(params.column) || '…'} has no blank values`
      if (params.check === 'not_null') return `Check ${str(params.column) || '…'} is ${str(params.minPercent) || '100'}% filled in`
      if (params.check === 'row_count') {
        const min = str(params.min), max = str(params.max)
        if (min && max) return `Check ${min}–${max} rows`
        return min ? `Check at least ${min} rows` : max ? `Check at most ${max} rows` : 'Check row count'
      }
      return 'Check the data'
    }
    case 'aggregate': {
      const by = list(params.groupBy)
      const aggs = Array.isArray(params.aggregations) ? params.aggregations.length : 0
      return `Summarise ${aggs} value${aggs === 1 ? '' : 's'}${by.length ? ` by ${names(by)}` : ''}`
    }
    default: return opLabel(op)
  }
}

function describeStep(step: WorkflowStep): string {
  return describeConfig(step.config as Config)
}

/** Words, lower-cased and without a plural s, for comparing a name with a summary. */
function gist(text: string): string {
  return text.toLowerCase().split(/[^a-z0-9]+/).filter(Boolean).map((w) => w.replace(/s$/, '')).join(' ')
}

/**
 * The line shown under a step's name: its summary, or nothing when the
 * summary only repeats the name ("Lowercase emails" / "Lowercase email").
 */
export function stepSubtitle(step: WorkflowStep): string | null {
  const summary = describeStep(step)
  return gist(summary) === gist(step.name) ? null : summary
}
