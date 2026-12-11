import { useEffect, useMemo, useRef, useState } from 'react'
import { AlertTriangle, CheckCircle2, Eye, Filter, Loader2, Minus, Plus, Search, Settings2, Sparkles, X } from 'lucide-react'
import { transformApi } from '../api/transform'
import { OP_LABELS, describeConfig } from './workflow/stepText'
import { suggestMapping } from './workflow/valueClusters'
import { createRequestTracker } from '../components/requestTracking'
import { useDatasetStore } from '../store/datasetStore'
import type { ColumnDiff, WorkflowStep, TransformSpec, TransformOp, DiffResult } from '../types'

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

function isRowOp(op: TransformOp): boolean {
  // Whole-table operations: no column picker or output column.
  return ['filter_rows', 'dedup_rows', 'sort_rows', 'slice_rows', 'sql', 'join', 'union', 'select_columns', 'rename_columns', 'aggregate', 'assert'].includes(op)
}

/** Whole-table operations that still use the column picker (for keys, the kept columns, or groups). */
function picksColumns(op: TransformOp): boolean {
  return !isRowOp(op) || op === 'dedup_rows' || op === 'select_columns' || op === 'aggregate'
}

interface Aggregation { fn: string; column: string; as: string; equals?: string }

const AGGREGATE_FUNCTIONS: ReadonlyArray<readonly [string, string]> = [
  ['count', 'Count rows'],
  ['count_distinct', 'Count distinct'],
  ['sum', 'Sum'],
  ['avg', 'Average'],
  ['min', 'Minimum'],
  ['max', 'Maximum'],
]

function aggregationsFromParams(params: unknown): Aggregation[] {
  const list = params && typeof params === 'object' ? (params as Record<string, unknown>).aggregations : undefined
  if (!Array.isArray(list) || list.length === 0) return [{ fn: 'count', column: '', as: '' }]
  return list.map((item) => {
    const a = (item ?? {}) as Record<string, unknown>
    return { fn: String(a.fn ?? 'count'), column: String(a.column ?? ''), as: String(a.as ?? ''), equals: typeof a.equals === 'string' ? a.equals : undefined }
  })
}

/** Columns a saved step picked: dedup keys, kept columns, group keys or target columns. */
function savedColumns(config: Record<string, unknown> | undefined): string[] {
  const params = (config?.params ?? {}) as Record<string, unknown>
  const pick = (value: unknown) => Array.isArray(value) ? value.map(String).filter(Boolean) : []
  if (config?.op === 'select_columns') return pick(params.columns)
  if (config?.op === 'aggregate') return pick(params.groupBy)
  if (Array.isArray(config?.columns) && (config.columns as string[]).length > 0) return config.columns as string[]
  return config?.column ? [String(config.column)] : []
}

// ─── Enum pair type ───────────────────────────────────────────────────────────

interface EnumPair { from: string; to: string }

function pairsFromParams(params: unknown): EnumPair[] {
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
 * Transform editor — column picker (multi-select + search), grouped op picker,
 * params form (including map_enum table and parse_json key path),
 * live preview with warnings and per-column diff stats, commit.
 */
export function TransformView({ datasetId, step, onUpdateStep, onSpecChange, onDirtyChange }: Props) {
  const { datasets, profiles, profileDataset } = useDatasetStore()
  const [suggesting, setSuggesting] = useState(false)
  const [suggestNote, setSuggestNote] = useState<string | null>(null)

  const [columns, setColumns] = useState<string[]>(() => savedColumns(step.config))
  const [aggregations, setAggregations] = useState<Aggregation[]>(() => aggregationsFromParams(step.config?.params))
  const [op, setOp] = useState<TransformOp>((step.config?.op as TransformOp) ?? 'trim')
  const [activeGroup, setActiveGroup] = useState<string>(() => groupForOp((step.config?.op as TransformOp) ?? 'trim'))
  const [params, setParams] = useState<Record<string, string>>(() => stringifyParams(step.config?.params))
  // Separate state for map_enum key→value pairs (serialised to params.mapping on build)
  const [enumPairs, setEnumPairs] = useState<EnumPair[]>(() => pairsFromParams(step.config?.params))
  const [outputColumn, setOutputColumn] = useState((step.config?.outputColumn as string) ?? '')
  const [colSearch, setColSearch] = useState('')
  const [preview, setPreview] = useState<DiffResult | null>(null)
  const [previewLoading, setPreviewLoading] = useState(false)
  const [committing, setCommitting] = useState(false)
  const [error, setError] = useState<string | null>(null)
  // committed: the form matches what was last saved; edited: the user changed it since.
  const [committed, setCommitted] = useState(false)
  const [edited, setEdited] = useState(false)
  const previewTrackerRef = useRef(createRequestTracker())

  // Cleanup transient async work on unmount
  useEffect(() => () => {
    previewTrackerRef.current.invalidate()
  }, [])

  useEffect(() => { onDirtyChange?.(edited) }, [edited, onDirtyChange])
  useEffect(() => () => onDirtyChange?.(false), [onDirtyChange])
  const [opSearch, setOpSearch] = useState('')
  const [showChangedOnly, setShowChangedOnly] = useState(true)
  const errorRef = useRef<HTMLDivElement>(null)

  // Scroll prominent error into view when it appears
  useEffect(() => {
    if (error) errorRef.current?.scrollIntoView({ behavior: 'smooth', block: 'nearest' })
  }, [error])

  const dataset = datasets[datasetId]

  function makeSpec(): TransformSpec {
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

  const spec = useMemo(makeSpec, [op, columns, params, enumPairs, outputColumn, aggregations]) // eslint-disable-line react-hooks/exhaustive-deps
  const specSnapshot = JSON.stringify(spec)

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
    setPreview(null)
    setError(null)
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

  async function suggestValues() {
    if (columns.length !== 1) return
    setSuggesting(true)
    setSuggestNote(null)
    try {
      const profile = profiles[datasetId] ?? await profileDataset(datasetId)
      const column = profile.columnProfiles.find((c) => c.name === columns[0])
      const values = (column?.distribution?.length ? column.distribution.map((b) => ({ value: b.label, count: b.count }))
        : (column?.topValues ?? []).map((t) => ({ value: t.value, count: t.count })))
      const mapping = suggestMapping(values)
      const pairs = Object.entries(mapping).map(([from, to]) => ({ from, to }))
      if (pairs.length === 0) {
        setSuggestNote('No variant spellings found among the most common values.')
        return
      }
      setEnumPairs(pairs)
      setSuggestNote(`Suggested ${pairs.length} mapping${pairs.length === 1 ? '' : 's'} from the ${values.length} most common values. Review before saving.`)
      setPreview(null)
      markEdited()
    } catch (err) {
      setSuggestNote(err instanceof Error ? err.message : String(err))
    } finally {
      setSuggesting(false)
    }
  }

  function addEnumPair() {
    setEnumPairs((prev) => [...prev, { from: '', to: '' }])
  }

  function removeEnumPair(index: number) {
    setEnumPairs((prev) => prev.length > 1 ? prev.filter((_, i) => i !== index) : [{ from: '', to: '' }])
    setPreview(null)
    markEdited()
  }

  async function runPreview(specToUse: TransformSpec, datasetIdToUse: string) {
    const requestToken = previewTrackerRef.current.begin()
    setPreviewLoading(true)
    setError(null)
    try {
      const result = await transformApi.preview(datasetIdToUse, specToUse, 50)
      if (!previewTrackerRef.current.isCurrent(requestToken)) return
      setPreview(result)
    } catch (err) {
      if (!previewTrackerRef.current.isCurrent(requestToken)) return
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      if (previewTrackerRef.current.isCurrent(requestToken)) {
        setPreviewLoading(false)
      }
    }
  }

  async function handlePreview() {
    if (!canPreview) return
    await runPreview(spec, datasetId)
  }

  // Auto-preview: debounce-triggered whenever the spec or canPreview changes.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => {
    if (!canPreview) {
      previewTrackerRef.current.invalidate()
      setPreviewLoading(false)
      return
    }
    const capturedSpec = spec
    const capturedId = datasetId
    const timer = setTimeout(() => { runPreview(capturedSpec, capturedId) }, 700)
    return () => {
      clearTimeout(timer)
      previewTrackerRef.current.invalidate()
    }
  }, [specSnapshot, canPreview, datasetId]) // eslint-disable-line react-hooks/exhaustive-deps

  /** The step configuration saved for this form (normalised for row and expression ops). */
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
      setError(err instanceof Error ? err.message : String(err))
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

  const allCols = dataset?.columns ?? []
  const filteredCols = useMemo(() => {
    const q = colSearch.trim().toLowerCase()
    return q ? allCols.filter((c) => c.name.toLowerCase().includes(q)) : allCols
  }, [allCols, colSearch])
  const allFilteredSelected = filteredCols.length > 0 && filteredCols.every((c) => columns.includes(c.name))

  const groupOps = OP_GROUPS.find((g) => g.label === activeGroup)?.ops ?? []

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
    <div className="flex h-full overflow-hidden">
      {/* ── Config panel ─────────────────────────────────────────── */}
      <div className="w-80 flex-shrink-0 border-r border-surface-border bg-surface-raised/35 overflow-y-auto p-4 space-y-4">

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
                  <span className="text-2xs text-gray-500 w-3 text-center flex-shrink-0">{typeGlyph(col.type)}</span>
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

        {/* ── Op-specific params ───────────────────────────────── */}

        {needsParam(op, 'pattern') && (
          <Field label="Pattern (regex)">
            <input
              className="field-input-mono"
              value={params.pattern ?? ''}
              onChange={(e) => updateParam('pattern', e.target.value)}
              placeholder="e.g. \d+"
            />
          </Field>
        )}

        {needsParam(op, 'format') && (
          <Field label="Date format">
            <input
              className="field-input-mono"
              value={params.format ?? ''}
              onChange={(e) => updateParam('format', e.target.value)}
              placeholder="e.g. 2006-01-02"
            />
            <p className="mt-1 text-2xs text-gray-500">Leave blank to auto-detect.</p>
          </Field>
        )}

        {op === 'replace' && (
          <>
            <Field label="Find">
              <input className="field-input" value={params.from ?? ''} onChange={(e) => updateParam('from', e.target.value)} />
            </Field>
            <Field label="Replace with">
              <input className="field-input" value={params.to ?? ''} onChange={(e) => updateParam('to', e.target.value)} />
            </Field>
          </>
        )}

        {op === 'split' && (
          <>
            <Field label="Separator">
              <input
                className="field-input"
                value={params.sep ?? ''}
                onChange={(e) => updateParam('sep', e.target.value)}
                placeholder=","
              />
            </Field>
            <Field label="Index (0-based)">
              <input
                className="field-input"
                value={params.index ?? ''}
                onChange={(e) => updateParam('index', e.target.value)}
                placeholder="0"
                inputMode="numeric"
              />
            </Field>
          </>
        )}

        {op === 'fill_null' && (
          <Field label="Fill value">
            <input className="field-input" value={params.value ?? ''} onChange={(e) => updateParam('value', e.target.value)} />
          </Field>
        )}

        {op === 'parse_json' && (
          <Field label="Key path (optional)">
            <input
              className="field-input-mono"
              value={params.key ?? ''}
              onChange={(e) => updateParam('key', e.target.value)}
              placeholder="e.g. name"
            />
            <p className="mt-1 text-2xs text-gray-500">Extract a top-level key from each JSON object.</p>
          </Field>
        )}

        {op === 'sql' && (
          <Field label="SQL query">
            <textarea
              className="field-input-mono min-h-28"
              value={params.query ?? ''}
              onChange={(e) => updateParam('query', e.target.value)}
              placeholder={'SELECT name, lower(email) AS email\nFROM input\nWHERE email IS NOT NULL'}
              spellCheck={false}
            />
            <p className="mt-1 text-2xs text-gray-500">One SELECT over the table <code>input</code>. Runs in an isolated sandbox with no file or network access.</p>
          </Field>
        )}

        {op === 'derived' && (
          <Field label="Expression">
            <input
              className="field-input-mono"
              value={params.expression ?? ''}
              onChange={(e) => updateParam('expression', e.target.value)}
              placeholder="lower(email)"
            />
          </Field>
        )}

        {/* ── Row op params ─────────────────────────────────────── */}

        {op === 'filter_rows' && (
          <>
            <Field label="Filter expression">
              <input
                className="field-input-mono"
                value={params.expression ?? ''}
                onChange={(e) => updateParam('expression', e.target.value)}
                placeholder='status == "active"'
              />
              <p className="mt-1 text-2xs text-gray-500">DSL expression — rows where this is truthy are kept.</p>
            </Field>
            <Field label="Mode">
              <select
                className="field-input text-xs"
                value={params.mode ?? 'keep'}
                onChange={(e) => updateParam('mode', e.target.value)}
              >
                <option value="keep">Keep matching rows</option>
                <option value="remove">Remove matching rows</option>
              </select>
            </Field>
          </>
        )}

        {op === 'dedup_rows' && (
          <Field label="Keep">
            <select
              className="field-input text-xs"
              value={params.keep ?? 'first'}
              onChange={(e) => updateParam('keep', e.target.value)}
            >
              <option value="first">First occurrence</option>
              <option value="last">Last occurrence</option>
            </select>
            <p className="mt-1 text-2xs text-gray-500">Deduplicates across all columns by default. Select specific columns above to scope deduplication.</p>
          </Field>
        )}

        {op === 'sort_rows' && (
          <>
            <Field label="Sort by column">
              <select
                className="field-input text-xs"
                value={params.column ?? ''}
                onChange={(e) => updateParam('column', e.target.value)}
              >
                <option value="">Select column…</option>
                {allCols.map((c) => (
                  <option key={c.name} value={c.name}>{c.name}</option>
                ))}
              </select>
            </Field>
            <Field label="Direction">
              <select
                className="field-input text-xs"
                value={params.direction ?? 'asc'}
                onChange={(e) => updateParam('direction', e.target.value)}
              >
                <option value="asc">Ascending (A → Z, 0 → 9)</option>
                <option value="desc">Descending (Z → A, 9 → 0)</option>
              </select>
            </Field>
          </>
        )}

        {(op === 'join' || op === 'union') && (
          <>
            <Field label={op === 'join' ? 'Join with dataset' : 'Append rows from dataset'}>
              <select
                className="field-input text-xs"
                value={params.dataset ?? ''}
                onChange={(e) => updateParam('dataset', e.target.value)}
              >
                <option value="">Select dataset…</option>
                {Object.values(datasets).filter((d) => d.id !== datasetId).map((d) => (
                  <option key={d.id} value={d.id}>{d.name}</option>
                ))}
              </select>
            </Field>
            <Field label="Or: a new file on every run">
              <input
                className="field-input-mono"
                value={params.input ?? ''}
                onChange={(e) => updateParam('input', e.target.value.trim())}
                placeholder="input name, e.g. prices"
              />
              <p className="mt-1 text-2xs text-gray-500">
                Save a named step, then select a file under Reference inputs before each run.
                The dataset above is optional and used for preview only when a name is set.
              </p>
            </Field>
            {op === 'join' && (
              <>
                <Field label="Key column">
                  <select
                    className="field-input text-xs"
                    value={params.on ?? ''}
                    onChange={(e) => updateParam('on', e.target.value)}
                  >
                    <option value="">Select column…</option>
                    {allCols.filter((c) => datasets[params.dataset ?? '']?.columns.some((r) => r.name === c.name)).map((c) => (
                      <option key={c.name} value={c.name}>{c.name}</option>
                    ))}
                  </select>
                  <p className="mt-1 text-2xs text-gray-500">Columns present in both datasets. Null keys never match.</p>
                </Field>
                <Field label="Rows without a match">
                  <select
                    className="field-input text-xs"
                    value={params.how ?? 'inner'}
                    onChange={(e) => updateParam('how', e.target.value)}
                  >
                    <option value="inner">Drop them (inner join)</option>
                    <option value="left">Keep them with empty values (left join)</option>
                  </select>
                </Field>
              </>
            )}
            {op === 'union' && (
              <p className="text-2xs text-gray-500">Columns are matched by name; a column missing on one side is empty there.</p>
            )}
          </>
        )}

        {op === 'slice_rows' && (
          <>
            <Field label="Start row (0-based)">
              <input
                className="field-input"
                inputMode="numeric"
                value={params.start ?? ''}
                onChange={(e) => updateParam('start', e.target.value)}
                placeholder="0"
              />
            </Field>
            <Field label="Count (rows to keep)">
              <input
                className="field-input"
                inputMode="numeric"
                value={params.count ?? ''}
                onChange={(e) => updateParam('count', e.target.value)}
                placeholder="e.g. 1000"
              />
              <p className="mt-1 text-2xs text-gray-500">Leave blank to keep all rows from start.</p>
            </Field>
          </>
        )}

        {op === 'select_columns' && (
          <Field label="Mode">
            <select className="field-input text-xs" value={params.mode ?? 'keep'} onChange={(e) => updateParam('mode', e.target.value)}>
              <option value="keep">Keep only the selected columns</option>
              <option value="drop">Drop the selected columns</option>
            </select>
          </Field>
        )}

        {op === 'assert' && (
          <>
            <Field label="Check">
              <select className="field-input text-xs" value={params.check ?? ''} onChange={(e) => updateParam('check', e.target.value)}>
                <option value="">Choose a check…</option>
                <option value="unique">Values are unique (no duplicate keys)</option>
                <option value="not_null">A column is filled in</option>
                <option value="row_count">Row count is within a range</option>
              </select>
            </Field>
            {params.check === 'unique' && (
              <Field label="Key columns">
                <div className="max-h-40 space-y-0.5 overflow-y-auto rounded border border-surface-border p-1.5">
                  {allCols.map((c) => {
                    const keys = (params.columns ?? '').split(',').filter(Boolean)
                    return (
                      <label key={c.name} className="flex items-center gap-2 text-xs text-gray-200">
                        <input
                          type="checkbox"
                          checked={keys.includes(c.name)}
                          onChange={(e) => updateParam('columns', (e.target.checked ? [...keys, c.name] : keys.filter((k) => k !== c.name)).join(','))}
                        />
                        <span className="font-mono">{c.name}</span>
                      </label>
                    )
                  })}
                </div>
              </Field>
            )}
            {params.check === 'not_null' && (
              <>
                <Field label="Column">
                  <select className="field-input text-xs" value={params.column ?? ''} onChange={(e) => updateParam('column', e.target.value)}>
                    <option value="">Select column…</option>
                    {allCols.map((c) => <option key={c.name} value={c.name}>{c.name}</option>)}
                  </select>
                </Field>
                <Field label="Filled in at least (%)">
                  <input className="field-input" inputMode="decimal" placeholder="100" value={params.minPercent ?? ''} onChange={(e) => updateParam('minPercent', e.target.value)} />
                </Field>
              </>
            )}
            {params.check === 'row_count' && (
              <div className="grid grid-cols-2 gap-2">
                <Field label="At least">
                  <input className="field-input" inputMode="numeric" value={params.min ?? ''} onChange={(e) => updateParam('min', e.target.value)} />
                </Field>
                <Field label="At most">
                  <input className="field-input" inputMode="numeric" value={params.max ?? ''} onChange={(e) => updateParam('max', e.target.value)} />
                </Field>
              </div>
            )}
            <p className="text-xs text-gray-400">The preview fails with the check's message when the data does not pass.</p>
          </>
        )}

        {op === 'cast' && (
          <Field label="New type">
            <select className="field-input text-xs" value={params.type ?? ''} onChange={(e) => updateParam('type', e.target.value)}>
              <option value="">Select a type…</option>
              <option value="integer">Integer (whole numbers)</option>
              <option value="float">Decimal number</option>
              <option value="boolean">True / false</option>
              <option value="date">Date (YYYY-MM-DD)</option>
              <option value="string">Text</option>
            </select>
            <p className="mt-1 text-xs text-gray-400">Values that can't be converted become empty, and runs report how many. Use Parse dates for other date formats.</p>
          </Field>
        )}

        {op === 'rename_columns' && (
          <Field label="Renames">
            <div className="space-y-1.5">
              {enumPairs.map((pair, i) => (
                <div key={i} className="grid grid-cols-[1fr_auto_1fr_auto] items-center gap-1">
                  <select className="field-input py-1 text-xs" value={pair.from} aria-label={`Column to rename ${i + 1}`} onChange={(e) => updateEnumPair(i, 'from', e.target.value)}>
                    <option value="">Column…</option>
                    {allCols.map((c) => <option key={c.name} value={c.name}>{c.name}</option>)}
                  </select>
                  <span className="text-gray-500" aria-hidden>→</span>
                  <input className="field-input-mono py-1 text-xs" placeholder="new name" aria-label={`New name ${i + 1}`} value={pair.to} onChange={(e) => updateEnumPair(i, 'to', e.target.value)} />
                  <button className="icon-btn h-6 w-6 text-gray-500 hover:text-danger" onClick={() => removeEnumPair(i)} aria-label="Remove rename">
                    <Minus size={12} />
                  </button>
                </div>
              ))}
              <button className="flex items-center gap-1 text-xs text-brand/80 hover:text-brand" onClick={addEnumPair}>
                <Plus size={11} aria-hidden /> Add rename
              </button>
            </div>
          </Field>
        )}

        {op === 'aggregate' && (
          <Field label="Values">
            <div className="space-y-1.5">
              <label className="block space-y-1 text-gray-300">
                Pivot by
                <select className="field-input text-xs" value={params.pivotBy ?? ''} onChange={(e) => updateParam('pivotBy', e.target.value)}>
                  <option value="">No pivot</option>
                  {allCols.map((c) => <option key={c.name} value={c.name}>{c.name}</option>)}
                </select>
              </label>
              {params.pivotBy && <p className="text-xs text-gray-400">Add one value for each category to turn into a column. Give each output a name.</p>}
              {aggregations.map((agg, i) => (
                <div key={i} className="space-y-1 rounded border border-surface-border p-1.5">
                  <div className="grid grid-cols-[1fr_1fr_auto] gap-1">
                    <select className="field-input py-1 text-xs" value={agg.fn} aria-label={`Function ${i + 1}`} onChange={(e) => updateAggregation(i, { fn: e.target.value })}>
                      {AGGREGATE_FUNCTIONS.map(([fn, label]) => <option key={fn} value={fn}>{label}</option>)}
                    </select>
                    <select className="field-input py-1 text-xs" value={agg.column} aria-label={`Column ${i + 1}`} onChange={(e) => updateAggregation(i, { column: e.target.value })}>
                      <option value="">{agg.fn === 'count' ? 'All rows' : 'Column…'}</option>
                      {allCols.map((c) => <option key={c.name} value={c.name}>{c.name}</option>)}
                    </select>
                    <button
                      className="icon-btn h-6 w-6 text-gray-500 hover:text-danger"
                      onClick={() => { setAggregations((prev) => prev.length > 1 ? prev.filter((_, j) => j !== i) : prev); setPreview(null); markEdited() }}
                      aria-label="Remove value"
                    >
                      <Minus size={12} />
                    </button>
                  </div>
                  {params.pivotBy && <input className="field-input-mono py-1 text-xs" placeholder="Exact category to match"
                    aria-label={`Pivot value ${i + 1}`} value={agg.equals ?? ''} onChange={(e) => updateAggregation(i, { equals: e.target.value })} />}
                  <input className="field-input-mono py-1 text-xs" placeholder={params.pivotBy ? 'Output name (required)' : `name (default ${agg.column ? `${agg.fn}_${agg.column}` : agg.fn})`} aria-label={`Output name ${i + 1}`} value={agg.as} onChange={(e) => updateAggregation(i, { as: e.target.value })} />
                </div>
              ))}
              <button className="flex items-center gap-1 text-xs text-brand/80 hover:text-brand" onClick={() => { setAggregations((prev) => [...prev, { fn: 'sum', column: '', as: '' }]); markEdited() }}>
                <Plus size={11} aria-hidden /> Add value
              </button>
              <p className="text-xs text-gray-400">One row per group, ordered by the group columns. With no group columns, one row for the whole table.</p>
            </div>
          </Field>
        )}

        {/* map_enum — key→value table */}
        {op === 'map_enum' && (
          <Field label="Value mapping">
            <div className="space-y-1.5">
              <button
                type="button"
                className="btn-ghost w-full border border-surface-border py-1 text-xs disabled:opacity-50"
                disabled={columns.length !== 1 || suggesting}
                onClick={() => void suggestValues()}
                title={columns.length !== 1 ? 'Select one column first' : 'Group spellings like N, north and NORTH into one value'}
              >
                {suggesting ? <Loader2 size={12} className="animate-spin" aria-hidden /> : <Sparkles size={12} className="text-brand" aria-hidden />}
                Suggest from the data
              </button>
              {suggestNote && <p className="text-xs text-gray-400">{suggestNote}</p>}
              <div className="grid grid-cols-[1fr_1fr_auto] gap-1 text-2xs text-gray-500 px-1">
                <span>From</span><span>To</span><span />
              </div>
              {enumPairs.map((pair, i) => (
                <div key={i} className="grid grid-cols-[1fr_1fr_auto] gap-1 items-center">
                  <input
                    className="field-input py-1 text-xs"
                    placeholder="old value"
                    value={pair.from}
                    onChange={(e) => updateEnumPair(i, 'from', e.target.value)}
                  />
                  <input
                    className="field-input py-1 text-xs"
                    placeholder="new value"
                    value={pair.to}
                    onChange={(e) => updateEnumPair(i, 'to', e.target.value)}
                  />
                  <button
                    className="icon-btn h-6 w-6 text-gray-500 hover:text-danger"
                    onClick={() => removeEnumPair(i)}
                    aria-label="Remove row"
                  >
                    <Minus size={12} />
                  </button>
                </div>
              ))}
              <button
                className="flex items-center gap-1 text-2xs text-brand/70 hover:text-brand mt-0.5"
                onClick={addEnumPair}
              >
                <Plus size={11} aria-hidden /> Add row
              </button>
            </div>
          </Field>
        )}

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
      <div className="flex-1 overflow-y-auto p-4">
        {preview ? (
          <>
            {/* Summary stats + changed-only toggle */}
            <div className="mb-3 grid grid-cols-[repeat(auto-fill,minmax(6.5rem,1fr))] gap-2 text-xs">
              <PreviewStat label="Total rows" value={preview.summary.totalRows.toLocaleString()} />
              <PreviewStat label="Changed" value={preview.summary.changedRows.toLocaleString()} tone={preview.summary.changedRows > 0 ? 'warning' : undefined} />
              <PreviewStat label="New rows" value={preview.summary.addedRows.toLocaleString()} tone={preview.summary.addedRows > 0 ? 'success' : undefined} />
              <PreviewStat label="Removed" value={preview.summary.removedRows.toLocaleString()} tone={preview.summary.removedRows > 0 ? 'danger' : undefined} />
            </div>
            <div className="mb-4 flex justify-end">
              <button
                className={`flex items-center gap-1 text-2xs px-2 py-0.5 rounded border transition-colors ${
                  showChangedOnly
                    ? 'bg-brand/20 border-brand/50 text-brand'
                    : 'border-surface-border/50 text-gray-500 hover:text-gray-300 hover:border-surface-border'
                }`}
                onClick={() => setShowChangedOnly((v) => !v)}
                aria-pressed={showChangedOnly}
              >
                <Filter size={10} aria-hidden />
                {showChangedOnly ? 'Changed rows only' : 'All rows'}
              </button>
            </div>

            {/* Warnings */}
            {preview.summary.warnings && preview.summary.warnings.length > 0 && (
              <div className="mb-4 space-y-1.5">
                {preview.summary.warnings.map((w, i) => (
                  <div key={i} className="flex items-start gap-2 rounded border border-warning/30 bg-warning/5 px-2.5 py-1.5 text-xs text-warning">
                    <AlertTriangle size={13} className="flex-shrink-0 mt-0.5" aria-hidden />
                    {w}
                  </div>
                ))}
              </div>
            )}

            {/* Zero-changes callout */}
            {preview.summary.changedRows === 0 && (
              <div className="mb-4 flex items-center gap-2 rounded border border-surface-border/50 bg-surface-raised/40 px-3 py-2 text-xs text-gray-500">
                <CheckCircle2 size={13} className="text-gray-500" aria-hidden />
                No rows would be changed by this transform.
              </div>
            )}

            {/* Per-column diff tables */}
            {(op === 'derived' ? ['derived'] : columns).map((col) => {
              const srcCol = col === 'derived' ? '' : col
              const outCol = (columns.length === 1 && outputColumn) ? outputColumn : (col === 'derived' ? outputColumn : col)
              const colDiff = preview.summary.columnDiffs?.find(
                (d) => d.name === outCol || d.name === srcCol,
              )
              return (
                <div key={col} className={columns.length > 1 ? 'mb-6' : ''}>
                  {columns.length > 1 && (
                    <p className="text-xs text-gray-500 font-mono mb-1.5">{col}</p>
                  )}
                  <DiffTable diff={preview} srcCol={srcCol} outCol={outCol} showChangedOnly={showChangedOnly} />
                  {colDiff && <ColumnDiffStats diff={colDiff} />}
                </div>
              )
            })}
          </>
        ) : previewLoading ? (
          <div className="flex items-center justify-center h-full gap-2 text-gray-500">
            <Loader2 size={20} className="animate-spin" aria-hidden />
            <span className="text-sm">Generating preview…</span>
          </div>
        ) : error ? (
          <div className="flex flex-col items-center justify-center h-full gap-3 px-6 text-center">
            <AlertTriangle size={28} className="text-danger" aria-hidden />
            <p className="text-sm font-medium text-danger">Preview failed</p>
            <p className="text-xs text-gray-500 break-words max-w-sm">{error}</p>
          </div>
        ) : (
          <div className="flex flex-col items-center justify-center h-full gap-2 text-gray-500">
            <Sparkles size={30} aria-hidden />
            <p className="text-sm font-medium text-gray-500">
              {op === 'derived'
                ? 'Enter an expression and output column name'
                : canPreview
                ? 'Preview will appear here…'
                : 'Select at least one column to get started'}
            </p>
            <p className="text-xs text-gray-500">
              {canPreview
                ? 'Or press ⌘/Ctrl+Enter to preview immediately.'
                : 'Changes will be shown as a before/after diff.'}
            </p>
          </div>
        )}
      </div>
    </div>
  )
}

// ─── Sub-components ───────────────────────────────────────────────────────────

function DiffTable({ diff, srcCol, outCol, showChangedOnly }: { diff: DiffResult; srcCol: string; outCol: string; showChangedOnly: boolean }) {
  const beforeRows = diff.before.rows ?? []
  const afterRows = diff.after.rows ?? []

  const allPairs = beforeRows.map((beforeRow, i) => {
    const afterRow = afterRows[i] ?? {}
    const before = String(beforeRow[srcCol || outCol] ?? '')
    const after = String(afterRow[outCol] ?? '')
    return { before, after, changed: before !== after, idx: i }
  })
  const shownPairs = showChangedOnly ? allPairs.filter((p) => p.changed) : allPairs
  const changedCount = allPairs.filter((p) => p.changed).length

  return (
    <>
      {showChangedOnly && changedCount < allPairs.length && (
        <p className="text-2xs text-gray-500 mb-1.5">
          {changedCount} of {allPairs.length} preview rows changed
        </p>
      )}
      <table className="w-full overflow-hidden rounded-lg border border-surface-border text-xs font-mono">
        <thead className="bg-surface-raised">
          <tr className="border-b border-surface-border text-gray-400">
            <th className="text-left px-3 py-2">{srcCol || outCol} (before)</th>
            <th className="text-left px-3 py-2">{outCol} (after)</th>
          </tr>
        </thead>
        <tbody>
          {shownPairs.length === 0 && (
            <tr>
              <td colSpan={2} className="px-3 py-4 text-center text-2xs text-gray-500">
                No changed rows in this preview sample.
              </td>
            </tr>
          )}
          {shownPairs.map((pair) => (
            <tr key={pair.idx} className={`border-b border-surface-border/25 last:border-b-0 ${pair.changed ? 'bg-warning/5' : ''}`}>
              <td className="px-3 py-2 text-gray-400">{pair.before || <em className="text-gray-500">null</em>}</td>
              <td className={`px-3 py-2 ${pair.changed ? 'text-success' : 'text-gray-300'}`}>
                {pair.after || <em className="text-gray-500">null</em>}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  )
}

function ColumnDiffStats({ diff }: { diff: ColumnDiff }) {
  const typeChanged = diff.typeBefore !== diff.typeAfter
  const nullDelta = diff.nullsAfter - diff.nullsBefore
  const uniqueDelta = diff.uniquesAfter - diff.uniquesBefore

  const items: { label: string; value: string; tone?: 'warning' | 'success' | 'danger' }[] = []
  if (typeChanged) items.push({ label: 'Type', value: `${diff.typeBefore} → ${diff.typeAfter}`, tone: 'warning' })
  items.push({ label: 'Nulls', value: nullDelta === 0 ? String(diff.nullsAfter) : `${diff.nullsBefore} → ${diff.nullsAfter}`, tone: nullDelta > 0 ? 'danger' : nullDelta < 0 ? 'success' : undefined })
  items.push({ label: 'Unique', value: uniqueDelta === 0 ? String(diff.uniquesAfter) : `${diff.uniquesBefore} → ${diff.uniquesAfter}` })
  if (diff.parseFailures != null && diff.parseFailures > 0) {
    items.push({ label: 'Parse failures', value: String(diff.parseFailures), tone: 'danger' })
  }

  return (
    <div className="mt-2 flex flex-wrap gap-2">
      {items.map((item) => (
        <span
          key={item.label}
          className={`text-2xs px-2 py-0.5 rounded border ${
            item.tone === 'danger' ? 'border-danger/30 bg-danger/5 text-danger'
            : item.tone === 'warning' ? 'border-warning/30 bg-warning/5 text-warning'
            : item.tone === 'success' ? 'border-success/30 bg-success/5 text-success'
            : 'border-surface-border/50 bg-surface/50 text-gray-500'
          }`}
        >
          <span className="text-gray-500">{item.label}: </span>{item.value}
        </span>
      ))}
    </div>
  )
}

function PreviewStat({ label, value, tone }: { label: string; value: string; tone?: 'warning' | 'success' | 'danger' }) {
  return (
    <div className="panel-soft px-3 py-2">
      <p className="truncate text-xs text-gray-400" title={label}>{label}</p>
      <p className={`mt-1 text-sm font-semibold ${
        tone === 'warning' ? 'text-warning'
        : tone === 'success' ? 'text-success'
        : tone === 'danger' ? 'text-danger'
        : 'text-gray-100'
      }`}>
        {value}
      </p>
    </div>
  )
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <label className="text-2xs text-gray-500 uppercase tracking-wide block mb-1">{label}</label>
      {children}
    </div>
  )
}

// ─── Pure helpers ─────────────────────────────────────────────────────────────

function needsParam(op: TransformOp, param: string): boolean {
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
