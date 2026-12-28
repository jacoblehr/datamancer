import { useEffect, useMemo, useState } from 'react'
import { CheckCircle2, Loader2, Minus, Plus } from 'lucide-react'
import { errorMessage } from '../../lib/errors'
import { useDatasetStore } from '../../store/datasetStore'
import type { WorkflowStep } from '../../types'
import { ExpressionField } from './ExpressionNotes'
import { quoteColumn } from '../../lib/compareParse'
import { Field } from './Field'

type CompareKey = Record<string, unknown> & { expected: string; actual: string }
type CompareField = Record<string, unknown> & { expected: string; actual: string }

export interface CompareParams {
  input?: string
  keys?: CompareKey[]
  fields?: CompareField[]
  ignore?: string[]
  include_matches?: boolean
  fail_on?: string[]
  reference_steps?: Record<string, unknown>[]
  [key: string]: unknown
}

export function compareParamsPatch(original: CompareParams, state: {
  input: string; keys: CompareKey[]; fields: CompareField[]; ignore: string[]; includeMatches: boolean; failOn: string[]
}): CompareParams {
  return {
    ...original,
    input: state.input.trim(),
    keys: state.keys.map((row) => {
      const { __automatic: _automatic, expected: _expected, actual: _actual, normalization: _normalization, cast: _cast, ...unknown } = row
      return { ...unknown, expected: row.expected, actual: row.actual, ...normalizationPatch(row) }
    }),
    fields: state.fields.map((row) => {
      const { __automatic: _automatic, expected: _expected, actual: _actual, absolute: _absolute, relative: _relative, expected_expression: _expectedExpression, actual_expression: _actualExpression, ...unknown } = row
      return { ...unknown, expected: row.expected, actual: row.actual, ...fieldPatch(row) }
    }),
    ignore: state.ignore,
    include_matches: state.includeMatches,
    fail_on: state.failOn,
  }
}

function normalizationPatch(row: CompareKey): Record<string, unknown> {
  return {
    ...(row.normalization ? { normalization: row.normalization } : {}),
    ...(row.cast ? { cast: row.cast } : {}),
  }
}

const TOLERANCE_RULE = 'must be a number of zero or more, such as 0.05 (use a dot for decimals).'

/** Whether typed text is a tolerance the engine accepts; blank means none. */
function validTolerance(value: unknown): boolean {
  const text = String(value ?? '').trim()
  return text === '' || (/^(\d+(\.\d*)?|\.\d+)(e[+-]?\d+)?$/i.test(text) && Number.isFinite(Number(text)))
}

function ToleranceField({ label, value, onChange }: { label: string; value: unknown; onChange: (value: string) => void }) {
  const invalid = !validTolerance(value)
  return <div>
    <Field label={label}><input className="field-input" inputMode="decimal" aria-invalid={invalid} value={String(value ?? '')} onChange={(e) => onChange(e.target.value)} placeholder="0" /></Field>
    {invalid && <p role="alert" className="mt-0.5 text-danger">{label} {TOLERANCE_RULE}</p>}
  </div>
}

function fieldPatch(row: CompareField): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  // The inputs hold what was typed; the recipe needs numbers.
  for (const key of ['absolute', 'relative'] as const) {
    const text = String(row[key] ?? '').trim()
    if (text === '') continue
    if (!validTolerance(text)) throw new Error(`Field "${row.expected}": ${key} tolerance ${TOLERANCE_RULE}`)
    out[key] = Number(text)
  }
  for (const key of ['expected_expression', 'actual_expression']) {
    const value = row[key]
    if (value !== undefined && value !== '') out[key] = value
  }
  return out
}

function rows<T extends Record<string, unknown>>(value: unknown): T[] {
  return Array.isArray(value) ? value.filter((row): row is T => Boolean(row && typeof row === 'object')) : []
}

function stringList(value: unknown): string[] {
  return Array.isArray(value) ? value.map(String) : []
}

function failurePolicy(value: unknown): string[] {
  return value === undefined ? ['value_discrepancy', 'missing', 'unexpected', 'duplicate_key'] : stringList(value)
}

interface Props {
  datasetId: string
  step: WorkflowStep
  onUpdateStep?: (patch: Partial<WorkflowStep>) => Promise<void>
  onDirtyChange?: (dirty: boolean) => void
}

export function CompareOptions({ datasetId, step, onUpdateStep, onDirtyChange }: Props) {
  const { datasets } = useDatasetStore()
  const original = (step.config.params ?? {}) as CompareParams
  const expected = datasets[datasetId]
  const reference = original.input ? Object.values(datasets).find((d) => d.id === original.input || d.name === original.input) : undefined
  const [input, setInput] = useState(String(original.input ?? ''))
  const [keys, setKeys] = useState<CompareKey[]>(() => rows<CompareKey>(original.keys))
  const [fields, setFields] = useState<CompareField[]>(() => rows<CompareField>(original.fields))
  const [ignore, setIgnore] = useState<string[]>(() => stringList(original.ignore))
  const [includeMatches, setIncludeMatches] = useState(Boolean(original.include_matches))
  const [failOn, setFailOn] = useState<string[]>(() => failurePolicy(original.fail_on))
  const [busy, setBusy] = useState(false)
  const [saved, setSaved] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    const params = (step.config.params ?? {}) as CompareParams
    setInput(String(params.input ?? ''))
    setKeys(rows<CompareKey>(params.keys))
    setFields(rows<CompareField>(params.fields))
    setIgnore(stringList(params.ignore))
    setIncludeMatches(Boolean(params.include_matches))
    setFailOn(failurePolicy(params.fail_on))
    setSaved(false)
    setError(null)
  }, [step.id, step.config])

  const expectedNames = useMemo(() => expected?.columns.map((column) => column.name) ?? [], [expected])
  // Without the selected reference dataset, only render explicit mappings; assuming
  // expected columns exist on the actual side would serialize invalid automatic fields.
  const actualNames = useMemo(() => reference?.columns.map((column) => column.name) ?? [], [reference])
  const keyNames = new Set(keys.map((key) => key.expected))
  const automaticFields = fields.length === 0 ? expectedNames.filter((name) => actualNames.includes(name) && !keyNames.has(name) && !ignore.includes(name)) : []
  const displayedFields: CompareField[] = [...fields, ...automaticFields.map((name) => ({ expected: name, actual: name, __automatic: true } as CompareField))]
  const ready = Boolean(input.trim() && keys.length > 0 && keys.every((row) => row.expected.trim() && row.actual.trim())
    && fields.every((row) => validTolerance(row.absolute) && validTolerance(row.relative)))

  function dirty() {
    setSaved(false)
    setError(null)
    onDirtyChange?.(true)
  }
  function updateKey(index: number, patch: Partial<CompareKey>) { setKeys((current) => current.map((row, i) => i === index ? { ...row, ...patch } : row)); dirty() }
  function updateField(index: number, patch: Partial<CompareField>) { setFields((current) => current.map((row, i) => i === index ? { ...row, ...patch } : row)); dirty() }
  function toggleFail(category: string) { setFailOn((current) => current.includes(category) ? current.filter((item) => item !== category) : [...current, category]); dirty() }
  function moveKey(index: number, delta: number) {
    const next = index + delta
    if (next < 0 || next >= keys.length) return
    setKeys((current) => { const copy = [...current]; [copy[index], copy[next]] = [copy[next], copy[index]]; return copy })
    dirty()
  }
  function moveField(index: number, delta: number) {
    const next = index + delta
    if (next < 0 || next >= fields.length) return
    setFields((current) => { const copy = [...current]; [copy[index], copy[next]] = [copy[next], copy[index]]; return copy })
    dirty()
  }

  async function save() {
    if (!ready || !onUpdateStep) return
    setBusy(true); setError(null)
    try {
      const params = compareParamsPatch(original, { input, keys, fields, ignore, includeMatches, failOn })
      await onUpdateStep({ config: { ...step.config, op: 'compare', column: '', columns: [], params } })
      setSaved(true); onDirtyChange?.(false)
    } catch (err) { setError(errorMessage(err))
    } finally { setBusy(false) }
  }

  return <div className="space-y-4 overflow-y-auto p-4 text-xs">
    <div className="flex items-center justify-between gap-2"><div><h2 className="text-sm font-semibold text-gray-100">Compare inputs</h2><p className="text-xs text-gray-400">Configure the reference without editing historical values.</p></div>{busy && <span role="status" className="flex items-center gap-1 text-info"><Loader2 size={13} className="animate-spin" /> Saving…</span>}</div>
    {error && <p role="alert" className="break-words rounded border border-danger/40 bg-danger/10 px-3 py-2 text-danger">{error}</p>}
    <Field label="Named actual input"><input className="field-input-mono" list="compare-inputs" value={input} onChange={(e) => { setInput(e.target.value); dirty() }} placeholder="actual" /><datalist id="compare-inputs">{Object.values(datasets).filter((d) => d.id !== datasetId).map((d) => <option key={d.id} value={d.name}>{d.rowCount.toLocaleString()} rows</option>)}</datalist></Field>
    {reference && <p role="status" className="text-info">Reference columns loaded from {reference.name}.</p>}
    {!reference && input && <p role="status" className="text-gray-500">Reference columns will load when this named input is selected for a run.</p>}

    <section className="space-y-2"><h3 className="section-label">Key pairs</h3>{keys.length === 0 && <p className="text-gray-500">No key pairs yet.</p>}{keys.map((row, index) => <div key={index} className="rounded border border-surface-border/60 p-2 space-y-2"><div className="grid gap-2 sm:grid-cols-2"><Field label={`Expected key ${index + 1}`}><input className="field-input-mono" value={row.expected} onChange={(e) => updateKey(index, { expected: e.target.value })} /></Field><Field label={`Actual key ${index + 1}`}><input className="field-input-mono" value={row.actual} onChange={(e) => updateKey(index, { actual: e.target.value })} /></Field></div><div className="grid gap-2 sm:grid-cols-3"><Field label="Normalization"><select className="field-input" value={String(row.normalization ?? '')} onChange={(e) => updateKey(index, { normalization: e.target.value })}><option value="">None</option><option value="trim">Trim</option><option value="lowercase">Lowercase</option><option value="uppercase">Uppercase</option></select></Field><Field label="Cast"><input className="field-input-mono" value={String(row.cast ?? '')} onChange={(e) => updateKey(index, { cast: e.target.value })} placeholder="VARCHAR" /></Field><div className="flex self-end gap-1"><button type="button" className="icon-btn" aria-label={`Move key ${index + 1} up`} disabled={index === 0} onClick={() => moveKey(index, -1)}>↑</button><button type="button" className="icon-btn" aria-label={`Move key ${index + 1} down`} disabled={index === keys.length - 1} onClick={() => moveKey(index, 1)}>↓</button><button type="button" className="icon-btn" aria-label={`Remove key ${index + 1}`} onClick={() => { setKeys((current) => current.filter((_, i) => i !== index)); dirty() }}><Minus size={13} /></button></div></div></div>)}<button type="button" className="flex items-center gap-1 text-brand" onClick={() => { setKeys((current) => [...current, { expected: '', actual: '' }]); dirty() }}><Plus size={12} /> Add key</button></section>

    <section className="space-y-2"><h3 className="section-label">Compared fields</h3><p className="text-gray-500">Values differ only in spacing or case? Set an expression on both sides of the field.</p>{displayedFields.length === 0 && <p className="text-gray-500">No mapped fields yet.</p>}{displayedFields.map((row, index) => { const automatic = Boolean(row.__automatic); return <div key={`${row.expected}-${index}`} className="rounded border border-surface-border/60 p-2 space-y-2"><div className="grid gap-2 sm:grid-cols-2"><Field label={`Expected field ${index + 1}`}><input className="field-input-mono" disabled={automatic} value={row.expected} onChange={(e) => updateField(index, { expected: e.target.value })} /></Field><Field label={`Actual field ${index + 1}`}><input className="field-input-mono" disabled={automatic} value={row.actual} onChange={(e) => updateField(index, { actual: e.target.value })} /></Field></div>{!automatic && <><div className="flex flex-wrap gap-3"><div className="flex gap-1"><button type="button" className="icon-btn" aria-label={`Move mapping ${index + 1} up`} disabled={index === 0} onClick={() => moveField(index, -1)}>↑</button><button type="button" className="icon-btn" aria-label={`Move mapping ${index + 1} down`} disabled={index === fields.length - 1} onClick={() => moveField(index, 1)}>↓</button><button type="button" className="icon-btn" aria-label={`Remove mapping ${index + 1}`} onClick={() => { setFields((current) => current.filter((_, i) => i !== index)); dirty() }}><Minus size={13} /></button></div></div><div className="grid gap-2 sm:grid-cols-2"><ToleranceField label="Absolute tolerance" value={row.absolute} onChange={(absolute) => updateField(index, { absolute })} /><ToleranceField label="Relative tolerance" value={row.relative} onChange={(relative) => updateField(index, { relative })} /></div><ExpressionField strict label="Expected expression" params={{ expression: String(row.expected_expression ?? '') }} onChange={(value) => updateField(index, { expected_expression: value })} column={row.expected} placeholder={row.expected ? quoteColumn(row.expected) : 'column expression'} /><ExpressionField strict label="Actual expression" params={{ expression: String(row.actual_expression ?? '') }} onChange={(value) => updateField(index, { actual_expression: value })} column={row.actual} placeholder={row.actual ? quoteColumn(row.actual) : 'column expression'} /></>}</div> })}<button type="button" className="flex items-center gap-1 text-brand" onClick={() => { setFields((current) => [...current, { expected: '', actual: '' }]); dirty() }}><Plus size={12} /> Add mapping</button></section>

    {fields.length === 0 && <Field label="Exclude from automatic field mapping"><input className="field-input-mono" value={ignore.join(', ')} onChange={(e) => { setIgnore(e.target.value.split(',').map((v) => v.trim()).filter(Boolean)); dirty() }} placeholder="notes, metadata" /></Field>}
    <label className="flex items-center gap-2"><input type="checkbox" checked={includeMatches} onChange={(e) => { setIncludeMatches(e.target.checked); dirty() }} /> Include matching records</label>
    <fieldset className="space-y-1"><legend className="section-label">Fail on</legend>{['value_discrepancy', 'missing', 'unexpected', 'duplicate_key', 'tolerated', 'match'].map((category) => <label key={category} className="mr-3 inline-flex items-center gap-1"><input type="checkbox" checked={failOn.includes(category)} onChange={() => toggleFail(category)} /> {category}</label>)}</fieldset>
    {original.reference_steps && <section className="rounded border border-surface-border/60 p-2"><h3 className="section-label">Reference steps (read-only)</h3><ul className="mt-1 list-disc pl-5 text-gray-400">{rows<Record<string, unknown>>(original.reference_steps).map((item, index) => <li key={index}><code>{String(item.op ?? 'transform')}</code></li>)}</ul><p className="mt-2 text-gray-500">Edit these transforms in the recipe, then run comparison again.</p></section>}
    <div className="flex items-center gap-2 border-t border-surface-border pt-3"><button type="button" className="btn-primary text-xs disabled:opacity-40" disabled={!ready || busy || saved || !onUpdateStep} onClick={() => void save()}>{busy ? <Loader2 size={13} className="animate-spin" /> : saved ? <CheckCircle2 size={13} /> : null}{busy ? 'Saving…' : saved ? 'Saved' : 'Save step'}</button>{saved && <span role="status" className="text-success">Compare step saved.</span>}</div>
  </div>
}
