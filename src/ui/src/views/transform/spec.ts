import type { TransformOp, TransformSpec } from '../../types'

export function isRowOp(op: TransformOp): boolean {
  // Whole-table operations: no column picker or output column.
  return ['filter_rows', 'dedup_rows', 'sort_rows', 'slice_rows', 'sql', 'join', 'union', 'compare', 'select_columns', 'rename_columns', 'aggregate', 'assert'].includes(op)
}

/** Whole-table operations that still use the column picker (for keys, the kept columns, or groups). */
export function picksColumns(op: TransformOp): boolean {
  return !isRowOp(op) || op === 'dedup_rows' || op === 'select_columns' || op === 'aggregate'
}

export interface Aggregation { fn: string; column: string; as: string; equals?: string }
function aggregationsFromParams(params: unknown): Aggregation[] {
  const list = params && typeof params === 'object' ? (params as Record<string, unknown>).aggregations : undefined
  if (!Array.isArray(list) || list.length === 0) return [{ fn: 'count', column: '', as: '' }]
  return list.map((item) => {
    const a = (item ?? {}) as Record<string, unknown>
    return { fn: String(a.fn ?? 'count'), column: String(a.column ?? ''), as: String(a.as ?? ''), equals: typeof a.equals === 'string' ? a.equals : undefined }
  })
}

/** Columns a saved step picked: dedup keys, kept columns, group keys or target columns. */
export function savedColumns(config: Record<string, unknown> | undefined): string[] {
  const params = (config?.params ?? {}) as Record<string, unknown>
  const pick = (value: unknown) => Array.isArray(value) ? value.map(String).filter(Boolean) : []
  if (config?.op === 'select_columns') return pick(params.columns)
  if (config?.op === 'aggregate') return pick(params.groupBy)
  if (Array.isArray(config?.columns) && (config.columns as string[]).length > 0) return config.columns as string[]
  return config?.column ? [String(config.column)] : []
}

// ─── Enum pair type ───────────────────────────────────────────────────────────

export interface EnumPair { from: string; to: string }

export function pairsFromParams(params: unknown): EnumPair[] {
  if (!params || typeof params !== 'object') return [{ from: '', to: '' }]
  const mapping = (params as Record<string, unknown>).mapping
  if (!mapping || typeof mapping !== 'object') return [{ from: '', to: '' }]
  const pairs = Object.entries(mapping as Record<string, unknown>).map(([from, to]) => ({
    from,
    to: String(to ?? ''),
  }))
  return pairs.length > 0 ? pairs : [{ from: '', to: '' }]
}

/**
 * The params each operation reads: the step catalog's params (checked by a Go
 * contract test) plus `dataset`, the fixed-dataset form of join and union.
 */
export const OP_PARAMS: Record<TransformOp, readonly string[]> = {
  trim: [],
  lowercase: [],
  uppercase: [],
  titlecase: [],
  replace: ['from', 'to', 'mode'],
  fill_null: ['value'],
  map_enum: ['mapping'],
  parse_date: ['format', 'outputType', 'outputFormat'],
  parse_number: ['scale'],
  parse_currency: ['scale'],
  parse_boolean: [],
  parse_json: ['key'],
  extract_domain: [],
  extract_regex: ['pattern'],
  split: ['sep', 'index'],
  validate_email: [],
  validate_url: [],
  validate_regex: ['pattern'],
  derived: ['expression'],
  cast: ['type'],
  filter_rows: ['expression', 'mode'],
  dedup_rows: ['columns', 'keep'],
  sort_rows: ['column', 'direction'],
  slice_rows: ['start', 'end', 'count'],
  select_columns: ['columns', 'mode'],
  rename_columns: ['mapping'],
  aggregate: ['groupBy', 'aggregations', 'pivotBy'],
  join: ['input', 'on', 'how', 'matches', 'dataset'],
  union: ['input', 'dataset'],
  compare: ['input', 'keys', 'fields', 'ignore', 'reference_steps', 'include_matches', 'fail_on'],
  replace_from_input: ['input', 'key', 'value'],
  assert: ['check', 'columns', 'column', 'minPercent', 'min', 'max'],
  sql: ['query'],
}

/**
 * Keeps only the form params that `op` reads, so switching operation doesn't
 * carry values whose meaning differs (select_columns `mode: drop` is not a
 * replace mode) or that the new operation ignores.
 */
export function paramsFor(op: TransformOp, params: Record<string, string>): Record<string, string> {
  const known = OP_PARAMS[op]
  return Object.fromEntries(Object.entries(params).filter(([key]) => known.includes(key)))
}

export function needsParam(op: TransformOp, param: string): boolean {
  const paramMap: Record<string, string[]> = {
    extract_regex: ['pattern'],
    validate_regex: ['pattern'],
    parse_date: ['format'],
  }
  return paramMap[op]?.includes(param) ?? false
}

function buildParams(op: TransformOp, params: Record<string, string>, enumPairs: EnumPair[]): Record<string, unknown> | undefined {
  const out: Record<string, unknown> = {}
  for (const [key, value] of Object.entries(params)) {
    if (value !== '') out[key] = value
  }
  if (op === 'assert' && typeof out.columns === 'string') {
    out.columns = out.columns.split(',').filter(Boolean)
  }
  if (op === 'split' && typeof out.index === 'string') {
    const parsed = Number(out.index)
    if (Number.isFinite(parsed)) out.index = parsed
  }
  if (op === 'slice_rows') {
    for (const k of ['start', 'count', 'end'] as const) {
      if (typeof out[k] === 'string') {
        const n = Number(out[k])
        if (Number.isFinite(n)) out[k] = n
      }
    }
  }
  if (op === 'map_enum' || op === 'rename_columns') {
    const mapping: Record<string, string> = {}
    for (const { from, to } of enumPairs) {
      if (from.trim() !== '') mapping[from] = to
    }
    if (Object.keys(mapping).length > 0) out.mapping = mapping
    delete out.mapping_raw // clean up any stale key
  }
  return Object.keys(out).length ? out : undefined
}

function stringifyParams(value: unknown): Record<string, string> {
  if (!value || typeof value !== 'object') return {}
  return Object.fromEntries(
    Object.entries(value as Record<string, unknown>)
      .filter(([key]) => key !== 'mapping')
      .map(([key, val]) => [key, String(val ?? '')]),
  )
}


export function makeSpec({ op, columns, params, enumPairs, outputColumn, aggregations }: FormState): TransformSpec {
  if (op === 'sql') {
    return { column: '', op, params: buildParams(op, params, enumPairs) }
  }
  if (op === 'derived') {
    return { column: '', op, params: buildParams(op, params, enumPairs), outputColumn: outputColumn || undefined }
  }
  if (op === 'select_columns') {
    return { column: '', op, params: { ...buildParams(op, params, enumPairs), columns } }
  }
  if (op === 'aggregate') {
    return {
      column: '',
      op,
      params: {
        groupBy: columns,
        ...(params.pivotBy ? { pivotBy: params.pivotBy } : {}),
        aggregations: aggregations.map((a) => ({
          fn: a.fn,
          ...(a.column ? { column: a.column } : {}),
          ...(a.as.trim() ? { as: a.as.trim() } : {}),
          ...(params.pivotBy ? { equals: a.equals ?? '' } : {}),
        })),
      },
    }
  }
  if (isRowOp(op)) {
    if (op === 'dedup_rows' && columns.length > 0) {
      return { column: '', op, params: { ...buildParams(op, params, enumPairs), columns } }
    }
    return { column: '', op, params: buildParams(op, params, enumPairs) }
  }
  return {
    column: columns[0] ?? '',
    columns: columns.length > 0 ? columns : undefined,
    op,
    params: buildParams(op, params, enumPairs),
    outputColumn: columns.length === 1 ? (outputColumn || undefined) : undefined,
  }
}

interface FormState {
  op: TransformOp
  columns: string[]
  params: Record<string, string>
  enumPairs: EnumPair[]
  outputColumn: string
  aggregations: Aggregation[]
}

export function readForm(config: Record<string, unknown> | undefined): FormState {
  return {
    op: (config?.op as TransformOp) ?? 'trim',
    columns: savedColumns(config),
    params: stringifyParams(config?.params),
    enumPairs: pairsFromParams(config?.params),
    outputColumn: (config?.outputColumn as string) ?? '',
    aggregations: aggregationsFromParams(config?.params),
  }
}

/**
 * A join being added must say what happens to unmatched rows. A step already
 * saved as a join keeps the recipe default (inner) when it omits `how`.
 */
export function needsJoinChoice(op: TransformOp, how: unknown, savedConfig: Record<string, unknown> | undefined, draft = false): boolean {
  return op === 'join' && !how && (draft || savedConfig?.op !== 'join')
}

/** Whether the form holds enough to preview: each op names what it cannot run without. */
export function canPreviewForm({ op, columns, params, enumPairs, outputColumn, aggregations }: FormState): boolean {
  switch (op) {
    case 'sql': return Boolean(params.query?.trim())
    case 'join': return Boolean(params.dataset && params.on)
    case 'union': return Boolean(params.dataset)
    case 'derived': return Boolean(params.expression?.trim() && outputColumn.trim())
    case 'select_columns': return columns.length > 0
    case 'rename_columns': return enumPairs.some((p) => p.from && p.to.trim())
    case 'aggregate':
      return aggregations.length > 0 && aggregations.every((a) => (a.fn === 'count' || a.column) && (!params.pivotBy || a.as.trim()))
    case 'cast': return columns.length > 0 && Boolean(params.type)
    case 'assert':
      if (params.check === 'unique') return Boolean(params.columns)
      if (params.check === 'not_null' || params.check === 'nonblank') return Boolean(params.column)
      if (params.check === 'row_count') return Boolean(params.min || params.max)
      return false
    default:
      // Other row ops are always previewable (filter_rows' expression is optional).
      return isRowOp(op) ? true : columns.length > 0
  }
}

/** The step config saved for a form: whole-table ops carry no column list. */
export function stepConfigFromSpec(spec: TransformSpec, columns: string[]): Record<string, unknown> {
  const op = spec.op
  return {
    columns: (op === 'derived' || (isRowOp(op) && op !== 'dedup_rows')) ? [] : columns,
    column: (op === 'derived' || isRowOp(op)) ? '' : (columns[0] ?? ''),
    op,
    ...(spec.params ? { params: spec.params } : {}),
    ...((columns.length === 1 || op === 'derived') && spec.outputColumn ? { outputColumn: spec.outputColumn } : {}),
  }
}
