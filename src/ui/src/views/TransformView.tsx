import { useEffect, useMemo, useRef, useState } from 'react'
import { AlertTriangle, CheckCircle2, Eye, Loader2, Search, Settings2, X } from 'lucide-react'
import { OP_LABELS, describeConfig } from './workflow/stepText'
import { useDatasetStore } from '../store/datasetStore'
import type { WorkflowStep, TransformSpec, TransformOp } from '../types'
import { errorMessage } from '../lib/errors'
import { TextOptions } from './transform/TextOptions'
import { ExpressionOptions } from './transform/ExpressionOptions'
import { RowOptions } from './transform/RowOptions'
import { ColumnOptions } from './transform/ColumnOptions'
import { AggregateOptions } from './transform/AggregateOptions'
import { MappingOptions } from './transform/MappingOptions'
import { Field } from './transform/Field'
import { TransformPreview } from './transform/TransformPreview'
import { useTransformPreview } from './transform/useTransformPreview'
import { aggregationsFromParams, isRowOp, makeSpec, pairsFromParams, picksColumns, savedColumns, stringifyParams, type Aggregation, type EnumPair } from './transform/spec'

interface Props {
  /** The data as it arrives at this step (output of every earlier enabled step). */
  datasetId: string
  step: WorkflowStep
  onUpdateStep?: (patch: Partial<WorkflowStep>) => Promise<void>
  onSpecChange?: (spec: TransformSpec) => void
  /** Reports whether the form has edits that are not saved to the step. */
  onDirtyChange?: (dirty: boolean) => void
}

// ─── Op groups ───────────────────────────────────────────────────────────────

type OpGroup = { label: string; ops: TransformOp[] }

const OP_GROUPS: OpGroup[] = [
  { label: 'Text',     ops: ['trim', 'lowercase', 'uppercase', 'titlecase', 'replace', 'split', 'fill_null'] },
  { label: 'Parse',    ops: ['parse_date', 'parse_number', 'parse_currency', 'parse_boolean', 'parse_json'] },
  { label: 'Extract',  ops: ['extract_domain', 'extract_regex'] },
  { label: 'Validate', ops: ['validate_email', 'validate_url', 'validate_regex'] },
  { label: 'Rows',     ops: ['filter_rows', 'dedup_rows', 'sort_rows', 'slice_rows'] },
  { label: 'Columns',  ops: ['select_columns', 'rename_columns', 'cast'] },
  { label: 'Summarise', ops: ['aggregate'] },
  { label: 'Checks',   ops: ['assert'] },
  { label: 'Combine', ops: ['join', 'union'] },
  { label: 'Advanced', ops: ['map_enum', 'derived', 'sql'] },
]

function groupForOp(op: TransformOp): string {
  return OP_GROUPS.find((g) => g.ops.includes(op))?.label ?? 'Text'
}

/**
 * Transform editor — column picker (multi-select + search), grouped op picker,
 * params form (including map_enum table and parse_json key path),
 * live preview with warnings and per-column diff stats, commit.
 */
export function TransformView({ datasetId, step, onUpdateStep, onSpecChange, onDirtyChange }: Props) {
  const { datasets } = useDatasetStore()
  const [columns, setColumns] = useState<string[]>(() => savedColumns(step.config))
  const [aggregations, setAggregations] = useState<Aggregation[]>(() => aggregationsFromParams(step.config?.params))
  const [op, setOp] = useState<TransformOp>((step.config?.op as TransformOp) ?? 'trim')
  const [activeGroup, setActiveGroup] = useState<string>(() => groupForOp((step.config?.op as TransformOp) ?? 'trim'))
  const [params, setParams] = useState<Record<string, string>>(() => stringifyParams(step.config?.params))
  // Separate state for map_enum key→value pairs (serialised to params.mapping on build)
  const [enumPairs, setEnumPairs] = useState<EnumPair[]>(() => pairsFromParams(step.config?.params))
  const [outputColumn, setOutputColumn] = useState((step.config?.outputColumn as string) ?? '')
  const [colSearch, setColSearch] = useState('')
  const [committing, setCommitting] = useState(false)
  // committed: the form matches what was last saved; edited: the user changed it since.
  const [committed, setCommitted] = useState(false)
  const [edited, setEdited] = useState(false)
  useEffect(() => { onDirtyChange?.(edited) }, [edited, onDirtyChange])
  useEffect(() => () => onDirtyChange?.(false), [onDirtyChange])
  const [opSearch, setOpSearch] = useState('')
  const errorRef = useRef<HTMLDivElement>(null)

  const dataset = datasets[datasetId]

  const spec = useMemo(() => makeSpec({ op, columns, params, enumPairs, outputColumn, aggregations }), [op, columns, params, enumPairs, outputColumn, aggregations])

  useEffect(() => {
    onSpecChange?.(spec)
  }, [spec, onSpecChange])

  const usesNamedInput = (op === 'join' || op === 'union') && Boolean(params.input)

  const canPreview = op === 'sql'
    ? Boolean(params.query?.trim())
    : op === 'join'
    ? Boolean(params.dataset && params.on)
    : op === 'union'
    ? Boolean(params.dataset)
    : op === 'derived'
    ? Boolean(params.expression?.trim() && outputColumn.trim())
    : op === 'select_columns'
    ? columns.length > 0
    : op === 'rename_columns'
    ? enumPairs.some((p) => p.from && p.to.trim())
    : op === 'aggregate'
    ? aggregations.length > 0 && aggregations.every((a) => (a.fn === 'count' || a.column) && (!params.pivotBy || a.as.trim()))
    : op === 'cast'
    ? columns.length > 0 && Boolean(params.type)
    : op === 'assert'
    ? (params.check === 'unique' ? Boolean(params.columns)
      : params.check === 'not_null' ? Boolean(params.column)
      : params.check === 'row_count' ? Boolean(params.min || params.max)
      : false)
    : isRowOp(op)
    ? true  // row ops are always previewable (expression is optional for filter_rows)
    : columns.length > 0
  const { preview, setPreview, previewLoading, error, setError, handlePreview } = useTransformPreview(spec, datasetId, canPreview, step.id)

  useEffect(() => {
    if (error) errorRef.current?.scrollIntoView({ behavior: 'smooth', block: 'nearest' })
  }, [error])
  // A named reference input can be saved without a preview dataset.
  const canSave = usesNamedInput
    ? (op === 'union' || Boolean(params.on))
    : canPreview && Boolean(preview)

  function markEdited() {
    setCommitted(false)
    setEdited(true)
  }

  // Reset transient UI state when step changes.
  useEffect(() => {
    setCommitted(false)
    setEdited(false)
  }, [step.id])

  // Sync form fields when step config changes.
  useEffect(() => {
    const savedOp = (step.config?.op as TransformOp) ?? 'trim'
    setColumns(savedColumns(step.config))
    setAggregations(aggregationsFromParams(step.config?.params))
    setOp(savedOp)
    setActiveGroup(groupForOp(savedOp))
    setParams(stringifyParams(step.config?.params))
    setEnumPairs(pairsFromParams(step.config?.params))
    setOutputColumn((step.config?.outputColumn as string) ?? '')
  }, [step.id, step.config])

  function selectOp(next: TransformOp) {
    setOp(next)
    setPreview(null)
    markEdited()
  }

  function toggleColumn(name: string, checked: boolean) {
    setColumns((prev) => checked ? [...prev, name] : prev.filter((c) => c !== name))
    setPreview(null)
    markEdited()
  }

  function toggleAllFiltered() {
    const filtered = filteredCols.map((c) => c.name)
    const allFilteredSelected = filtered.every((n) => columns.includes(n))
    if (allFilteredSelected) {
      setColumns((prev) => prev.filter((n) => !filtered.includes(n)))
    } else {
      setColumns((prev) => [...new Set([...prev, ...filtered])])
    }
    setPreview(null)
    markEdited()
  }

  function updateParam(key: string, value: string) {
    setParams((p) => ({ ...p, [key]: value }))
    setPreview(null)
    markEdited()
  }

  function updateEnumPair(index: number, field: 'from' | 'to', value: string) {
    setEnumPairs((prev) => prev.map((p, i) => i === index ? { ...p, [field]: value } : p))
    setPreview(null)
    markEdited()
  }

  function updateAggregation(index: number, patch: Partial<Aggregation>) {
    setAggregations((prev) => prev.map((a, i) => i === index ? { ...a, ...patch } : a))
    setPreview(null)
    markEdited()
  }

  function addEnumPair() {
    setEnumPairs((prev) => [...prev, { from: '', to: '' }])
  }

  function removeEnumPair(index: number) {
    setEnumPairs((prev) => prev.length > 1 ? prev.filter((_, i) => i !== index) : [{ from: '', to: '' }])
    setPreview(null)
    markEdited()
  }

  function stepConfig(): Record<string, unknown> {
    if (usesNamedInput) return { ...spec }
    return {
      columns: (op === 'derived' || (isRowOp(op) && op !== 'dedup_rows')) ? [] : columns,
      column: (op === 'derived' || isRowOp(op)) ? '' : (columns[0] ?? ''),
      op: spec.op,
      ...(spec.params ? { params: spec.params } : {}),
      ...((columns.length === 1 || op === 'derived') && spec.outputColumn ? { outputColumn: spec.outputColumn } : {}),
    }
  }

  // Saving stores the step definition only. Runs and the data view replay it;
  // nothing is written to the input dataset.
  async function handleCommit() {
    if (!canSave || !onUpdateStep) return
    setCommitting(true)
    setError(null)
    try {
      const config = stepConfig()
      const keepName = step.name && step.name !== 'New step' && !step.name.startsWith('Fix: ') && step.name !== autoName(step.config)
      await onUpdateStep({ ...(keepName ? {} : { name: describeConfig(config) }), config })
      setCommitted(true)
      setEdited(false)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setCommitting(false)
    }
  }

  // Keyboard shortcut: Ctrl/Cmd+Enter → apply if ready, else preview.
  const latestAction = useRef({ canPreview, canSave, committing, committed, previewLoading, handlePreview, handleCommit })
  useEffect(() => {
    latestAction.current = { canPreview, canSave, committing, committed, previewLoading, handlePreview, handleCommit }
  })
  useEffect(() => {
    function onKeyDown(e: KeyboardEvent) {
      if ((e.ctrlKey || e.metaKey) && !e.shiftKey && e.key === 'Enter') {
        e.preventDefault()
        const a = latestAction.current
        const canCommit = a.canSave && !a.committing && !a.committed
        if (canCommit) a.handleCommit()
        else if (a.canPreview && !a.previewLoading) a.handlePreview()
      }
    }
    document.addEventListener('keydown', onKeyDown)
    return () => document.removeEventListener('keydown', onKeyDown)
  }, [])

  const allCols = useMemo(() => dataset?.columns ?? [], [dataset?.columns])
  const filteredCols = useMemo(() => {
    const q = colSearch.trim().toLowerCase()
    return q ? allCols.filter((c) => c.name.toLowerCase().includes(q)) : allCols
  }, [allCols, colSearch])
  const allFilteredSelected = filteredCols.length > 0 && filteredCols.every((c) => columns.includes(c.name))

  const groupOps = useMemo(() => OP_GROUPS.find((g) => g.label === activeGroup)?.ops ?? [], [activeGroup])

  // Op search: when query is set, show matching ops across all groups; otherwise show active-group ops.
  const displayedOps = useMemo(() => {
    const q = opSearch.trim().toLowerCase()
    if (!q) return groupOps.map((o) => ({ op: o, group: activeGroup }))
    return OP_GROUPS.flatMap((g) =>
      g.ops
        .filter((o) => o.toLowerCase().includes(q) || o.replace(/_/g, ' ').includes(q) || OP_LABELS[o].toLowerCase().includes(q))
        .map((o) => ({ op: o, group: g.label }))
    )
  }, [opSearch, groupOps, activeGroup])

  return (
    <div className="@container h-full">
    <div className="flex h-full flex-col overflow-y-auto @xl:flex-row @xl:overflow-hidden">
      {/* ── Config panel ─────────────────────────────────────────── */}
      <div className="flex-shrink-0 border-b border-surface-border bg-surface-raised/35 p-4 space-y-4 @xl:w-80 @xl:overflow-y-auto @xl:border-b-0 @xl:border-r">

        {/* Header */}
        <div className="flex items-center gap-2">
          <span className="flex h-8 w-8 items-center justify-center rounded-lg border border-surface-border bg-surface text-brand">
            <Settings2 size={16} aria-hidden />
          </span>
          <div>
            <h2 className="text-sm font-semibold text-gray-100">Edit step</h2>
            <p className="text-xs text-gray-400">Previews run on the data as it arrives at this step.</p>
          </div>
        </div>

        {/* ── Column selector ───────────────────────────────────── */}
        {op !== 'derived' && picksColumns(op) && (
          <Field label={`${op === 'aggregate' ? 'Group by' : op === 'select_columns' ? (params.mode === 'drop' ? 'Columns to drop' : 'Columns to keep, in order') : 'Columns'}${columns.length > 0 ? ` (${columns.length} selected)` : ''}`}>
            {/* Search box — visible when ≥ 6 columns */}
            {allCols.length >= 6 && (
              <div className="relative mb-1.5">
                <Search size={11} className="absolute left-2 top-1/2 -translate-y-1/2 text-gray-500 pointer-events-none" aria-hidden />
                <input
                  className="field-input pl-6 py-1 text-2xs"
                  placeholder="Filter columns…"
                  aria-label="Filter columns"
                  value={colSearch}
                  onChange={(e) => setColSearch(e.target.value)}
                />
              </div>
            )}
            <div className="max-h-40 overflow-y-auto space-y-0.5 rounded border border-surface-border/50 bg-surface/50 p-1.5">
              {allCols.length === 0 && (
                <p className="text-2xs text-gray-500 px-1 py-0.5">Loading columns…</p>
              )}
              {filteredCols.length === 0 && allCols.length > 0 && (
                <p className="text-2xs text-gray-500 px-1 py-0.5">No columns match.</p>
              )}
              {filteredCols.map((col) => (
                <label
                  key={col.name}
                  className="flex items-center gap-2 cursor-pointer hover:bg-surface-raised/60 px-1.5 py-1 rounded select-none"
                >
                  <input
                    type="checkbox"
                    className="accent-brand"
                    checked={columns.includes(col.name)}
                    onChange={(e) => toggleColumn(col.name, e.target.checked)}
                  />
                  <span className="text-2xs text-gray-500 w-3 text-center flex-shrink-0" aria-hidden>{typeGlyph(col.type)}</span>
                  <span className="font-mono text-xs text-gray-200 truncate">{col.name}</span>
                </label>
              ))}
            </div>
            {filteredCols.length > 1 && (
              <button
                className="text-2xs text-brand/70 hover:text-brand mt-1"
                onClick={toggleAllFiltered}
              >
                {allFilteredSelected ? 'Deselect all' : 'Select all'}
              </button>
            )}
          </Field>
        )}

        {/* ── Op group tabs ─────────────────────────────────────── */}
        <Field label="Operation">
          {/* Group tab bar — hidden while searching */}
          {!opSearch && (
            <div className="flex flex-wrap gap-1 mb-2">
              {OP_GROUPS.map((g) => (
                <button
                  key={g.label}
                  aria-pressed={activeGroup === g.label}
                  className={`text-2xs px-2 py-0.5 rounded-full border transition-colors ${
                    activeGroup === g.label
                      ? 'bg-brand/20 border-brand/50 text-brand'
                      : 'border-surface-border/50 text-gray-500 hover:text-gray-300 hover:border-surface-border'
                  }`}
                  onClick={() => {
                    setActiveGroup(g.label)
                    // Auto-select first op in group if current op not in group
                    if (!g.ops.includes(op)) {
                      selectOp(g.ops[0])
                    }
                  }}
                >
                  {g.label}
                </button>
              ))}
            </div>
          )}
          {/* Op search */}
          <div className="relative mb-2">
            <Search size={11} className="absolute left-2 top-1/2 -translate-y-1/2 text-gray-500 pointer-events-none" aria-hidden />
            <input
              className="field-input pl-6 py-1 text-2xs"
              placeholder="Search operations…"
              aria-label="Search operations"
              value={opSearch}
              onChange={(e) => setOpSearch(e.target.value)}
            />
            {opSearch && (
              <button
                className="absolute right-2 top-1/2 -translate-y-1/2 text-gray-500 hover:text-gray-300"
                onClick={() => setOpSearch('')}
                aria-label="Clear search"
              >
                <X size={11} aria-hidden />
              </button>
            )}
          </div>
          {/* Op pills */}
          <div className="flex flex-wrap gap-1">
            {displayedOps.map(({ op: o, group }) => (
              <button
                key={o}
                aria-pressed={op === o}
                className={`text-2xs px-2.5 py-1 rounded-md border transition-colors ${
                  op === o
                    ? 'bg-brand text-gray-950 border-brand font-medium'
                    : 'border-surface-border/60 text-gray-400 hover:text-gray-100 hover:border-surface-border bg-surface/60'
                }`}
                onClick={() => { selectOp(o); setOpSearch('') }}
                title={opSearch ? group : undefined}
              >
                {formatOpLabel(o)}
              </button>
            ))}
            {displayedOps.length === 0 && (
              <p className="text-2xs text-gray-500">No matching operations.</p>
            )}
          </div>
          <p className="mt-2 text-2xs text-gray-500 leading-snug">{operationHint(op)}</p>
        </Field>

        <TextOptions op={op} params={params} updateParam={updateParam} />
        <ExpressionOptions op={op} params={params} updateParam={updateParam} />
        <RowOptions op={op} params={params} updateParam={updateParam} allCols={allCols} datasets={datasets} datasetId={datasetId} />
        <ColumnOptions op={op} params={params} updateParam={updateParam} allCols={allCols} enumPairs={enumPairs}
          updateEnumPair={updateEnumPair} addEnumPair={addEnumPair} removeEnumPair={removeEnumPair} />
        {op === 'aggregate' && <AggregateOptions allCols={allCols} params={params} updateParam={updateParam}
          aggregations={aggregations} updateAggregation={updateAggregation}
          addAggregation={() => { setAggregations((prev) => [...prev, { fn: 'sum', column: '', as: '' }]); markEdited() }}
          removeAggregation={(i) => { setAggregations((prev) => prev.length > 1 ? prev.filter((_, j) => j !== i) : prev); setPreview(null); markEdited() }} />}
        {op === 'map_enum' && <MappingOptions datasetId={datasetId} columns={columns} enumPairs={enumPairs}
          onSuggest={(pairs) => { setEnumPairs(pairs); setPreview(null); markEdited() }}
          updateEnumPair={updateEnumPair} addEnumPair={addEnumPair} removeEnumPair={removeEnumPair} />}

        {/* Output column — meaningful for single-column and derived */}
        {!isRowOp(op) && (op === 'derived' || columns.length <= 1) && (
          <Field label={op === 'derived' ? 'Output column' : 'Output column (optional)'}>
            <input
              className="field-input-mono"
              value={outputColumn}
              onChange={(e) => { setOutputColumn(e.target.value); setPreview(null); markEdited() }}
              placeholder={op === 'derived' ? 'new column name' : 'leave blank to replace in-place'}
            />
          </Field>
        )}

        {error && (
          <div ref={errorRef} className="border-l-2 border-danger rounded bg-danger/10 px-3 py-2 text-xs text-danger">
            <div className="flex items-start gap-2">
              <AlertTriangle size={15} className="flex-none mt-0.5 text-danger" aria-hidden />
              <span className="break-all">{error}</span>
            </div>
          </div>
        )}
        {committed && (
          <div className="bg-success/10 border border-success/30 rounded px-2.5 py-1.5 text-xs text-success">
            ✓ Step saved. The data view and runs now include it.
          </div>
        )}

        <div className="flex gap-2 pt-1">
          <button
            className="btn-ghost text-xs flex-1 disabled:opacity-40"
            disabled={!canPreview || previewLoading}
            onClick={handlePreview}
            title="Ctrl+Enter"
          >
            {previewLoading ? <Loader2 size={14} className="animate-spin" aria-hidden /> : <Eye size={14} aria-hidden />}
            {previewLoading ? 'Loading…' : 'Preview'}
          </button>
          <button
            className="btn-primary text-xs flex-1 disabled:opacity-40"
            disabled={!canSave || committing || committed || !onUpdateStep}
            onClick={handleCommit}
            title={usesNamedInput ? 'Save this step; runs use the selected reference input' : 'Save step (Ctrl+Enter)'}
          >
            {committing ? <Loader2 size={14} className="animate-spin" aria-hidden /> : <CheckCircle2 size={14} aria-hidden />}
            {committing ? 'Saving…' : committed ? 'Saved' : 'Save step'}
          </button>
        </div>
        <p className="text-xs text-gray-500 text-center">Ctrl+Enter previews, then saves</p>
      </div>

      {/* ── Preview pane ─────────────────────────────────────────── */}
      <TransformPreview {...{ preview, previewLoading, error, op, columns, outputColumn, canPreview }} />
    </div>
    </div>
  )
}


function formatOpLabel(op: TransformOp) {
  return OP_LABELS[op] ?? op.replace(/_/g, ' ')
}

/** The name a step gets automatically, so a renamed step keeps its name. */
function autoName(config: Record<string, unknown> | undefined) {
  return describeConfig(config)
}


function typeGlyph(type: string): string {
  const map: Record<string, string> = {
    string: 'T', integer: '#', float: '~', boolean: '⊞', date: 'D', json: '{}',
  }
  return map[type] ?? '?'
}

function operationHint(op: TransformOp) {
  const hints: Record<TransformOp, string> = {
    trim: 'Remove leading and trailing whitespace.',
    lowercase: 'Convert text to lowercase.',
    uppercase: 'Convert text to uppercase.',
    titlecase: 'Capitalize each word.',
    parse_date: 'Parse strings into dates using an optional format.',
    parse_number: 'Parse numeric text into numbers.',
    parse_currency: 'Remove currency symbols and parse a number.',
    parse_json: 'Parse JSON strings. Optionally extract a single key.',
    parse_boolean: 'Normalize boolean-like values (true/false, yes/no, 1/0).',
    extract_domain: 'Extract the domain from an email or URL.',
    extract_regex: 'Extract text using a regular expression capture.',
    split: 'Split text on a separator and keep the selected index.',
    replace: 'Replace matching text (case-sensitive).',
    map_enum: 'Map specific values to new values using a lookup table.',
    fill_null: 'Replace missing/empty values with a constant.',
    validate_email: 'Null-out values that are not valid email addresses.',
    validate_url: 'Null-out values that are not valid http/https URLs.',
    validate_regex: 'Null-out values that do not match a pattern.',
    derived: 'Compute a new column from an expression across all columns.',
    filter_rows: 'Keep or remove rows where a DSL expression is truthy.',
    dedup_rows: 'Remove duplicate rows, keeping the first or last occurrence.',
    sort_rows: 'Sort all rows by a column value (ascending or descending).',
    slice_rows: 'Keep a contiguous range of rows by position.',
    sql: 'Run a SQL SELECT over the current table (named input).',
    join: 'Add columns from another dataset by matching a key column.',
    union: 'Append the rows of another dataset.',
    select_columns: 'Keep only some columns (in the order you pick them), or drop some.',
    rename_columns: 'Give columns new names; the column order stays the same.',
    cast: 'Convert columns to another type.',
    aggregate: 'Group rows and compute counts, sums, averages, minimums or maximums.',
    assert: 'Leave the data unchanged, but stop the run (exit 3 headless) when a check is not met.',
  }
  return hints[op]
}
