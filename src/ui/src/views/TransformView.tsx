import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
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
import { CompareOptions } from './transform/CompareOptions'
import { columnTypeMeta } from '../components/ColumnType'
import { TransformPreview } from './transform/TransformPreview'
import { useTransformPreview } from './transform/useTransformPreview'
import { checkPreviewText } from './transform/checkPreview'
import { canPreviewForm, isRowOp, needsJoinChoice, stepConfigFromSpec, makeSpec, paramsFor, picksColumns, readForm, type Aggregation } from './transform/spec'

interface Props {
  /** The data as it arrives at this step (output of every earlier enabled step). */
  datasetId: string
  step: WorkflowStep
  draft?: boolean
  /** Closes a draft without saving it. */
  onCancel?: () => void
  onUpdateStep?: (patch: Partial<WorkflowStep>) => Promise<void>
  onSpecChange?: (spec: TransformSpec) => void
  renderReplaceFromInput?: () => ReactNode
  /** Reports whether the form has edits that are not saved to the step. */
  onDirtyChange?: (dirty: boolean) => void
}

// ─── Op groups ───────────────────────────────────────────────────────────────

type OpGroup = { label: string; ops: TransformOp[] }

const OP_GROUPS: OpGroup[] = [
  { label: 'Cleanup',  ops: ['replace', 'replace_from_input', 'fill_null', 'map_enum', 'trim', 'lowercase', 'uppercase', 'titlecase'] },
  { label: 'Parse',    ops: ['parse_date', 'parse_number', 'parse_currency', 'parse_boolean', 'parse_json'] },
  { label: 'Extract',  ops: ['extract_domain', 'extract_regex', 'split'] },
  { label: 'Validate', ops: ['validate_email', 'validate_url', 'validate_regex'] },
  { label: 'Rows',     ops: ['filter_rows', 'dedup_rows', 'sort_rows', 'slice_rows'] },
  { label: 'Columns',  ops: ['select_columns', 'rename_columns', 'cast'] },
  { label: 'Summarise', ops: ['aggregate'] },
  { label: 'Checks',   ops: ['assert'] },
  { label: 'Combine', ops: ['join', 'union', 'compare'] },
  { label: 'Advanced', ops: ['derived', 'sql'] },
]

function groupForOp(op: TransformOp): string {
  return OP_GROUPS.find((g) => g.ops.includes(op))?.label ?? OP_GROUPS[0].label
}

/**
 * Transform editor — column picker (multi-select + search), grouped op picker,
 * params form (including map_enum table and parse_json key path),
 * live preview with warnings and per-column diff stats, commit.
 */
export function TransformView({ datasetId, step, draft, onCancel, onUpdateStep, onSpecChange, onDirtyChange, renderReplaceFromInput }: Props) {
  const { datasets } = useDatasetStore()
  const [form, setForm] = useState(() => readForm(step.config))
  const { op, columns, params, enumPairs, outputColumn, aggregations } = form
  const [activeGroup, setActiveGroup] = useState(() => groupForOp(op))
  const [colSearch, setColSearch] = useState('')
  const [committing, setCommitting] = useState(false)
  // committed: the form matches what was last saved; edited: the user changed it since.
  const [committed, setCommitted] = useState(false)
  const [edited, setEdited] = useState(false)
  useEffect(() => { onDirtyChange?.(edited) }, [edited, onDirtyChange])
  useEffect(() => () => onDirtyChange?.(false), [onDirtyChange])
  const [opSearch, setOpSearch] = useState('')
  // A saved step edits its own settings; the full operation picker is offered on request.
  const savedOp = typeof step.config?.op === 'string' && step.config.op !== '' ? step.config.op as TransformOp : null
  const [choosingOp, setChoosingOp] = useState(!savedOp)
  const errorRef = useRef<HTMLDivElement>(null)

  const dataset = datasets[datasetId]

  const spec = useMemo(() => makeSpec(form), [form])

  useEffect(() => {
    if (spec.op !== 'replace_from_input') onSpecChange?.(spec)
  }, [spec, onSpecChange])

  const usesNamedInput = (op === 'join' || op === 'union') && Boolean(params.input)

  const newJoin = needsJoinChoice(op, undefined, step.config, draft)
  const needsHow = needsJoinChoice(op, params.how, step.config, draft)
  const canPreview = op !== 'replace_from_input' && !needsHow && canPreviewForm(form)
  const { preview, previewLoading, previewError, handlePreview: runPreview } = useTransformPreview(spec, datasetId, canPreview, step.id)
  // What a join still needs; the column picker's wording does not apply to it.
  const joinHint = op !== 'join' || canPreview ? undefined
    : needsHow ? 'Choose what happens to rows without a match, then preview.'
    : 'Choose a dataset and key column to preview the join.'
  const [saveError, setSaveError] = useState<string | null>(null)
  const error = saveError ?? previewError

  function handlePreview() {
    setSaveError(null)
    void runPreview()
  }

  useEffect(() => {
    if (error) errorRef.current?.scrollIntoView({ behavior: 'smooth', block: 'nearest' })
  }, [error])
  // A named reference input can be saved without a preview dataset.
  const ready = usesNamedInput
    ? (op === 'union' || Boolean(params.on) && !needsHow)
    : canPreview && Boolean(preview)
  // Nothing to save until the saved step is changed.
  const canSave = ready && (draft || edited || !savedOp)
  const saveLabel = draft ? (op === 'assert' ? 'Add rule' : 'Confirm step') : 'Save step'

  function editForm(update: (current: typeof form) => Partial<typeof form>) {
    setForm((current) => ({ ...current, ...update(current) }))
    setCommitted(false)
    setEdited(true)
    setSaveError(null)
  }

  useEffect(() => {
    setCommitted(false)
    setEdited(false)
    setSaveError(null)
  }, [step.id])
  // Another step, or a saved change of operation, shows the step's own settings again.
  useEffect(() => { setChoosingOp(!savedOp) }, [step.id, savedOp])

  useEffect(() => {
    const saved = readForm(step.config)
    setForm(saved)
    setActiveGroup(groupForOp(saved.op))
  }, [step.id, step.config])

  function selectOp(next: TransformOp) {
    if (next === 'replace_from_input') {
      setEdited(false)
      setForm(readForm({ op: next }))
      return
    }
    editForm(({ params }) => ({ op: next, params: paramsFor(next, params) }))
  }

  function toggleColumn(name: string, checked: boolean) {
    editForm(({ columns }) => ({ columns: checked ? [...columns, name] : columns.filter((c) => c !== name) }))
  }

  function toggleAllFiltered() {
    const filtered = filteredCols.map((c) => c.name)
    editForm(({ columns }) => ({
      columns: filtered.every((name) => columns.includes(name))
        ? columns.filter((name) => !filtered.includes(name))
        : [...new Set([...columns, ...filtered])],
    }))
  }

  function updateParam(key: string, value: string) {
    editForm(({ params }) => ({ params: { ...params, [key]: value } }))
  }

  function updateEnumPair(index: number, field: 'from' | 'to', value: string) {
    editForm(({ enumPairs }) => ({ enumPairs: enumPairs.map((p, i) => i === index ? { ...p, [field]: value } : p) }))
  }

  function updateAggregation(index: number, patch: Partial<Aggregation>) {
    editForm(({ aggregations }) => ({ aggregations: aggregations.map((a, i) => i === index ? { ...a, ...patch } : a) }))
  }

  function addEnumPair() {
    // A blank mapping row is UI-only until the user fills it in.
    setForm((current) => ({ ...current, enumPairs: [...current.enumPairs, { from: '', to: '' }] }))
  }

  function removeEnumPair(index: number) {
    editForm(({ enumPairs }) => ({ enumPairs: enumPairs.length > 1 ? enumPairs.filter((_, i) => i !== index) : [{ from: '', to: '' }] }))
  }

  // Saving stores the step definition only. Runs and the data view replay it;
  // nothing is written to the input dataset.
  async function handleCommit() {
    if (!canSave || !onUpdateStep) return
    setCommitting(true)
    setSaveError(null)
    try {
      const config = usesNamedInput ? { ...spec } : stepConfigFromSpec(spec, columns)
      const keepName = step.name && step.name !== 'New step' && !step.name.startsWith('Fix: ') && step.name !== describeConfig(step.config)
      await onUpdateStep({ ...(keepName ? {} : { name: describeConfig(config) }), config })
      setCommitted(true)
      setEdited(false)
    } catch (err) {
      setSaveError(errorMessage(err))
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
      if (draft && (e.defaultPrevented || (e.target instanceof Element && e.target.closest('[aria-modal="true"]')))) return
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
  }, [draft])

  const allCols = useMemo(() => dataset?.columns ?? [], [dataset?.columns])
  const filteredCols = useMemo(() => {
    const q = colSearch.trim().toLowerCase()
    return q ? allCols.filter((c) => c.name.toLowerCase().includes(q)) : allCols
  }, [allCols, colSearch])
  const allFilteredSelected = filteredCols.length > 0 && filteredCols.every((c) => columns.includes(c.name))

  const groupOps = useMemo(() => OP_GROUPS.find((g) => g.label === activeGroup)?.ops ?? [], [activeGroup])

  // Op search: when query is set, show matching ops across all groups; otherwise show active-group ops.
  const canChooseReplacementInput = Boolean(renderReplaceFromInput)
  const displayedOps = useMemo(() => {
    const q = opSearch.trim().toLowerCase()
    const choices = q ? OP_GROUPS : [{ label: activeGroup, ops: groupOps }]
    return choices.flatMap((g) => g.ops
      .filter((o) => o !== 'replace_from_input' || canChooseReplacementInput)
      .filter((o) => !q || o.toLowerCase().includes(q) || o.replace(/_/g, ' ').includes(q) || OP_LABELS[o].toLowerCase().includes(q))
      .map((o) => ({ op: o, group: g.label })))
  }, [opSearch, groupOps, activeGroup, canChooseReplacementInput])

  if (op === 'replace_from_input' && renderReplaceFromInput) return renderReplaceFromInput()

  if (op === 'compare') {
    return <CompareOptions datasetId={datasetId} step={step} onUpdateStep={onUpdateStep} onDirtyChange={onDirtyChange} />
  }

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
            {!isRowOp(op) && <p className="mb-1.5 text-2xs text-gray-400">Select multiple columns to apply the same settings to each.</p>}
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
                className="text-2xs text-brand hover:underline mt-1"
                onClick={toggleAllFiltered}
              >
                {allFilteredSelected ? 'Deselect all' : 'Select all'}
              </button>
            )}
          </Field>
        )}

        {/* ── Operation: the step's own, or the picker ─────────────── */}
        {!choosingOp ? (
          <Field label="Operation">
            <div className="flex items-center gap-2">
              <span className="rounded-md border border-brand/50 bg-brand/15 px-2.5 py-1 text-2xs font-medium text-brand-hover">{formatOpLabel(op)}</span>
              <button type="button" className="text-2xs text-gray-400 hover:text-gray-200 hover:underline" onClick={() => setChoosingOp(true)}>
                Change operation…
              </button>
            </div>
            <p className="mt-2 text-2xs text-gray-500 leading-snug">{operationHint(op)}</p>
          </Field>
        ) : (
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
                      ? 'bg-brand/20 border-brand/50 text-brand-hover'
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
          {savedOp && (
            <button type="button" className="mt-1 text-2xs text-gray-400 hover:text-gray-200 hover:underline"
              onClick={() => {
                if (op !== savedOp) selectOp(savedOp)
                setOpSearch('')
                setChoosingOp(false)
              }}>
              Keep {formatOpLabel(savedOp)}
            </button>
          )}
        </Field>
        )}

        <TextOptions op={op} params={params} updateParam={updateParam} />
        <ExpressionOptions op={op} params={params} updateParam={updateParam} />
        <RowOptions op={op} params={params} updateParam={updateParam} allCols={allCols} datasets={datasets} datasetId={datasetId} newJoin={newJoin} />
        <ColumnOptions op={op} params={params} updateParam={updateParam} allCols={allCols} enumPairs={enumPairs}
          updateEnumPair={updateEnumPair} addEnumPair={addEnumPair} removeEnumPair={removeEnumPair} />
        {op === 'aggregate' && <AggregateOptions allCols={allCols} params={params} updateParam={updateParam}
          aggregations={aggregations} updateAggregation={updateAggregation}
          addAggregation={() => editForm(({ aggregations }) => ({ aggregations: [...aggregations, { fn: 'sum', column: '', as: '' }] }))}
          removeAggregation={(i) => editForm(({ aggregations }) => ({ aggregations: aggregations.length > 1 ? aggregations.filter((_, j) => j !== i) : aggregations }))} />}
        {op === 'map_enum' && <MappingOptions datasetId={datasetId} columns={columns} enumPairs={enumPairs}
          onSuggest={(pairs) => editForm(() => ({ enumPairs: pairs }))}
          updateEnumPair={updateEnumPair} addEnumPair={addEnumPair} removeEnumPair={removeEnumPair} />}

        {/* Output column — meaningful for single-column and derived */}
        {!isRowOp(op) && (op === 'derived' || columns.length <= 1) && (
          <Field label={op === 'derived' ? 'Output column' : 'Output column (optional)'}>
            <input
              className="field-input-mono"
              value={outputColumn}
              onChange={(e) => { const outputColumn = e.target.value; editForm(() => ({ outputColumn })) }}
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

        <div className="flex items-center gap-2 pt-1">
          {/* The preview follows the form; a failed one can be retried. */}
          {previewError ? (
            <button className="btn-ghost text-xs flex-1" disabled={!canPreview || previewLoading} onClick={handlePreview}>
              <Eye size={14} aria-hidden /> Retry preview
            </button>
          ) : (
            <span role="status" className="flex flex-1 items-center justify-center gap-1.5 text-xs text-gray-400">
              {previewLoading ? <><Loader2 size={14} className="animate-spin" aria-hidden /> Previewing…</>
                : preview?.check ? checkPreviewText(preview.check).text
                : preview ? <><Eye size={14} aria-hidden /> Preview up to date</> : null}
            </span>
          )}
          <button
            className="btn-primary text-xs flex-1"
            disabled={!canSave || committing || committed || !onUpdateStep}
            onClick={handleCommit}
            title={usesNamedInput ? 'Save this step; runs use the selected reference input' : `${saveLabel} (Ctrl+Enter)`}
          >
            {committing ? <Loader2 size={14} className="animate-spin" aria-hidden /> : <CheckCircle2 size={14} aria-hidden />}
            {committing ? 'Saving…' : committed ? 'Saved' : saveLabel}
          </button>
          {onCancel && <button type="button" className="btn-ghost border border-surface-border text-xs" onClick={onCancel} disabled={committing}>Cancel</button>}
        </div>
        <p className="text-xs text-gray-400 text-center">
          {joinHint && !canSave ? joinHint : !canPreview && op !== 'join'
            ? op === 'derived' ? 'Enter an expression and an output column to save.' : op === 'rename_columns' ? 'Choose a column to rename.' : op === 'assert' ? 'Choose what the rule checks.' : 'Choose at least one column to save.'
            : savedOp && !draft && !edited ? 'Change a setting to save the step' : 'The preview updates as you edit; Ctrl+Enter saves'}
        </p>
      </div>

      {/* ── Preview pane ─────────────────────────────────────────── */}
      <TransformPreview {...{ preview, previewLoading, error, op, columns, outputColumn, canPreview }} inputDatasetId={datasetId} pendingHint={joinHint} />
    </div>
    </div>
  )
}


function formatOpLabel(op: TransformOp) {
  return OP_LABELS[op] ?? op.replace(/_/g, ' ')
}

/** The name a step gets automatically, so a renamed step keeps its name. */

function typeGlyph(type: string): string {
  return columnTypeMeta(type).glyph
}

function operationHint(op: TransformOp) {
  const hints: Record<TransformOp, string> = {
    trim: 'Remove leading and trailing whitespace.',
    lowercase: 'Convert text to lowercase.',
    uppercase: 'Convert text to uppercase.',
    titlecase: 'Capitalize each word.',
    parse_date: 'Parse dates. Set a format such as %d/%m/%Y for day/month dates; without one only year-first or written-month dates are read.',
    parse_number: 'Parse numeric text into numbers.',
    parse_currency: 'Remove currency symbols and parse a number.',
    parse_json: 'Parse JSON strings. Optionally extract a single key.',
    parse_boolean: 'Normalize boolean-like values (true/false, yes/no, 1/0).',
    extract_domain: 'Extract the domain from an email or URL.',
    extract_regex: 'Extract text using a regular expression capture.',
    split: 'Split text on a separator and keep the selected index.',
    replace: 'Replace literal text or whole-cell matches (case-sensitive).',
    map_enum: 'Map specific values to new values using a lookup table.',
    fill_null: 'Replace missing/empty values with a constant.',
    validate_email: 'Null-out values that are not valid email addresses.',
    validate_url: 'Null-out values that are not valid http/https URLs.',
    validate_regex: 'Null-out values that do not match a pattern.',
    derived: 'Compute a new column from an expression, such as round(price * quantity, 2).',
    filter_rows: 'Keep or remove rows where an expression is true.',
    dedup_rows: 'Remove duplicate rows, keeping the first or last occurrence.',
    sort_rows: 'Sort all rows by a column value (ascending or descending).',
    slice_rows: 'Keep a contiguous range of rows by position.',
    sql: 'Run a SQL SELECT over the current table (named input).',
    join: 'Add columns from another dataset by matching a key column.',
    union: 'Append the rows of another dataset.',
    compare: 'Compare the current data with another input.',
    replace_from_input: 'Replace values by key from a replacement input.',
    select_columns: 'Keep only some columns (in the order you pick them), or drop some.',
    rename_columns: 'Give columns new names; the column order stays the same.',
    cast: 'Convert columns to another type.',
    aggregate: 'Group rows and compute counts, sums, averages, minimums or maximums.',
    assert: 'Leave the data unchanged, but stop the run (exit 3 headless) when a check is not met.',
  }
  return hints[op]
}
