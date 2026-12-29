import { useState } from 'react'
import { open } from '@tauri-apps/plugin-dialog'
import { Dialog } from '../components/Dialog'
import { errorMessage } from '../lib/errors'
import type { Column, Dataset } from '../types'

import type { FieldPair } from '../lib/createComparison'
import { comparableTypes, parseExpression } from '../lib/compareParse'
import { CompareFieldCheck, type FieldParse } from './CompareFieldCheck'
export type CompareDraft = { legacy: Dataset; replacement: Dataset; cancel: () => Promise<void>; save: (keys: FieldPair[], fields: FieldPair[]) => Promise<void> }

function keyQuality(column: Column, rows: number): number {
  return rows ? (column.uniqueCount - column.nullCount) / rows : 0
}

/**
 * The key to start from: a legacy column that identifies every row (no
 * nulls, no repeats) and that the replacement has under the same name, also
 * unique there. Ties prefer an ID-like name. Null when nothing is that clear.
 */
export function suggestKey(legacy: Dataset, replacement: Dataset): FieldPair | null {
  const identifies = (column: Column, rows: number) => rows > 0 && column.nullCount === 0 && column.uniqueCount === rows
  const candidates = legacy.columns.filter((column) => identifies(column, legacy.rowCount)).flatMap((column) => {
    const other = replacement.columns.find((candidate) => candidate.name.toLowerCase() === column.name.toLowerCase())
    return other && identifies(other, replacement.rowCount) ? [{ expected: column.name, actual: other.name }] : []
  })
  const idLike = (name: string) => /(^|_)(id|key|code|number|no)$/i.test(name)
  return candidates.find((pair) => idLike(pair.expected)) ?? candidates[0] ?? null
}

// Common spellings of the same field, folded to one word before matching.
const ALIASES: Record<string, string> = {
  qty: 'quantity', amt: 'amount', num: 'number', no: 'number', nbr: 'number', cust: 'customer', desc: 'description',
  descr: 'description', addr: 'address', tel: 'phone', telephone: 'phone', mobile: 'phone', mail: 'email',
  postcode: 'zip', postal: 'zip', zipcode: 'zip', dob: 'birthdate', qnty: 'quantity', ref: 'reference',
}

/** A column name reduced for matching: lower case, words split, aliases folded, separators gone. */
export function fieldStem(name: string): string {
  const words = name.replace(/([a-z0-9])([A-Z])/g, '$1 $2').toLowerCase().split(/[^a-z0-9]+/).filter(Boolean)
  const joined = words.join('')
  if (joined === 'email') return 'email'
  return words.map((word) => ALIASES[word] ?? word).join('')
}

/**
 * Proposes a replacement column for each legacy column: the same name first,
 * then the same name in another case or spelling (e_mail, E-Mail, qty and
 * quantity). Types need not agree; the setup flags pairs whose types differ.
 */
export function suggestFields(legacy: Dataset, replacement: Dataset): Record<string, string> {
  const out: Record<string, string> = {}
  const taken = new Set<string>()
  const passes: ((column: Column) => string)[] = [(column) => column.name, (column) => column.name.toLowerCase(), (column) => fieldStem(column.name)]
  for (const stem of passes) {
    for (const column of legacy.columns) {
      if (out[column.name]) continue
      const match = replacement.columns.find((other) => !taken.has(other.name) && stem(other) === stem(column))
      if (match) {
        out[column.name] = match.name
        taken.add(match.name)
      }
    }
  }
  return out
}

function ColumnChoice({ dataset, value, onChange, label, unavailable = [], rankKeys = false, describedBy }: {
  dataset: Dataset; value: string; onChange: (value: string) => void; label: string; unavailable?: string[]; rankKeys?: boolean; describedBy?: string
}) {
  const columns = [...dataset.columns]
  if (rankKeys) columns.sort((a, b) => keyQuality(b, dataset.rowCount) - keyQuality(a, dataset.rowCount))
  return <select aria-label={label} aria-describedby={describedBy} className="field-input w-full" value={value} onChange={(event) => onChange(event.target.value)}>
    <option value="">{rankKeys ? 'Select key column' : 'Not compared'}</option>
    {columns.map((column) => <option key={column.name} value={column.name} disabled={unavailable.includes(column.name) && column.name !== value}>
      {column.name}{rankKeys && (column.uniqueCount > 0 || column.nullCount > 0) ? ` · ${column.uniqueCount} distinct, ${column.nullCount} null` : ''}
    </option>)}
  </select>
}

export function CompareSetup({ onClose, onPrepare, existing }: {
  onClose: () => void
  onPrepare: (legacy: string, replacement: string) => Promise<CompareDraft>
  /** standalone: opened from the dataset explorer, where there is no workflow to mention. */
  existing?: { legacy: Dataset; standalone?: boolean; choices: Dataset[]; useDataset: (id: string) => Promise<CompareDraft> }
}) {
  const [paths, setPaths] = useState<[string, string]>(['', ''])
  const [chosenId, setChosenId] = useState('')
  const canPrepare = existing ? Boolean(chosenId || paths[1]) : Boolean(paths[0] && paths[1] && paths[0] !== paths[1])
  const [draft, setDraft] = useState<CompareDraft | null>(null)
  const [keys, setKeys] = useState<FieldPair[]>([{ expected: '', actual: '' }])
  const [mappings, setMappings] = useState<Record<string, string>>({})
  const [parses, setParses] = useState<Record<string, FieldParse>>({})
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const expectedKeys = keys.map((pair) => pair.expected)
  const actualKeys = keys.map((pair) => pair.actual)
  const fields = Object.entries(mappings).filter(([expected, actual]) => actual && !expectedKeys.includes(expected) && !actualKeys.includes(actual))
    .map(([expected, actual]) => ({ expected, actual }))
  const ready = keys.every(({ expected, actual }) => expected && actual) && fields.length > 0

  // Fields that cannot be compared as they are, or whose chosen reading fails.
  const failing = draft ? fields.filter(({ expected, actual }) => {
    const column = draft.legacy.columns.find((candidate) => candidate.name === expected)
    const other = draft.replacement.columns.find((candidate) => candidate.name === actual)
    return column && other && !comparableTypes(column, other) && (!parses[expected] || parses[expected].failed)
  }).length : 0

  function setParse(column: string, parse?: FieldParse) {
    setParses((current) => {
      const { [column]: _removed, ...rest } = current
      return parse ? { ...rest, [column]: parse } : rest
    })
  }

  async function pick(side: number) {
    setError(null)
    try {
      const path = await open({ title: side === 0 ? 'Choose legacy export' : 'Choose replacement export', multiple: false,
        filters: [{ name: 'Data exports', extensions: ['csv', 'tsv', 'xlsx', 'json', 'parquet'] }] })
      if (typeof path === 'string') setPaths((current) => side === 0 ? [path, current[1]] : [current[0], path])
    } catch (err) { setError(errorMessage(err)) }
  }

  async function next() {
    setBusy(true)
    setError(null)
    try {
      if (draft) {
        await draft.save(keys, fields.map((field) => {
          const parse = parses[field.expected]
          return parse ? { ...field, [`${parse.side}_expression`]: parseExpression(parse.kind, parse.column, parse.format) } : field
        }))
        onClose()
      } else {
        const loaded = existing && chosenId ? await existing.useDataset(chosenId) : await onPrepare(...paths)
        setDraft(loaded)
        const key = suggestKey(loaded.legacy, loaded.replacement)
        if (key) setKeys([key])
        setMappings(suggestFields(loaded.legacy, loaded.replacement))
      }
    } catch (err) { setError(errorMessage(err)) }
    finally { setBusy(false) }
  }

  async function cancel() {
    if (busy) return
    setBusy(true)
    try { await draft?.cancel(); onClose() }
    catch (err) { setError(errorMessage(err)); setBusy(false) }
  }

  return <Dialog open title="Compare two exports" onClose={() => void cancel()} className="w-full max-w-2xl p-5">
    <div className="max-h-[65vh] space-y-4 overflow-auto py-2">
      {existing && <p role="note" className="text-sm text-warning">This compares {existing.legacy.name} as imported. {!existing.standalone && 'Cleaning and other steps in the current workflow are not applied to the new comparison.'}</p>}
      {!draft ? <>
        <p className="text-sm text-gray-400">Choose both files from the same rehearsal. Datamancer imports local snapshots and does not edit your source files.</p>
        {existing && <div className="space-y-2 text-sm">
          <p>Legacy: <strong>{existing.legacy.name}</strong></p>
          {existing.choices.length > 0 && <label className="block">Replacement dataset
            <select className="field-input ml-2" value={chosenId} disabled={busy} onChange={(event) => setChosenId(event.target.value)}>
              <option value="">Choose from this project</option>
              {existing.choices.map((dataset) => <option key={dataset.id} value={dataset.id}>{dataset.name}</option>)}
            </select>
          </label>}
        </div>}
        {['Legacy export', 'Replacement export'].map((label, side) => (!existing || (side === 1 && !chosenId)) && <div key={label} className="flex items-center gap-3">
          <button className="btn-ghost border border-surface-border" type="button" disabled={busy} onClick={() => void pick(side)}>Choose {label.toLowerCase()}</button>
          <span className="min-w-0 truncate text-sm text-gray-300" title={paths[side]}>{paths[side].split(/[\\/]/).pop() || 'No file selected'}</span>
        </div>)}
        {paths[0] && paths[0] === paths[1] && <p className="text-warning">Choose two different files.</p>}
      </> : <>
        <section aria-label="Record identity" className="space-y-2">
          <h3 className="font-semibold">Which columns identify the same record?</h3>
          <p className="text-xs text-gray-400">Column statistics are shown when available. Datamancer checks overlap and duplicate keys when you run.</p>
          <div className="grid grid-cols-[1fr_1fr_auto] gap-2 text-xs font-medium text-gray-400" aria-hidden>
            <span>Legacy</span><span>Replacement</span><span className="w-16" />
          </div>
          {keys.map((key, index) => <div className="grid grid-cols-[1fr_1fr_auto] gap-2" key={index}>
            <ColumnChoice dataset={draft.legacy} label={`Legacy key ${index + 1}`} value={key.expected} unavailable={expectedKeys} rankKeys
              onChange={(expected) => setKeys(keys.map((item, i) => i === index ? { ...item, expected } : item))} />
            <ColumnChoice dataset={draft.replacement} label={`Replacement key ${index + 1}`} value={key.actual} unavailable={actualKeys} rankKeys
              onChange={(actual) => setKeys(keys.map((item, i) => i === index ? { ...item, actual } : item))} />
            <button type="button" className="btn-ghost" disabled={keys.length === 1} onClick={() => setKeys(keys.filter((_, i) => i !== index))}>Remove</button>
          </div>)}
          <button type="button" className="btn-ghost" onClick={() => setKeys([...keys, { expected: '', actual: '' }])}>Add key column</button>
        </section>
        <section aria-label="Field coverage" className="space-y-2">
          <h3 className="font-semibold">Which values should agree exactly?</h3>
          <p className="text-xs text-gray-400">{fields.length} mapped fields. "Not compared" fields are excluded. Add transforms or tolerances in the workflow editor if needed.</p>
          {fields.length === 0 && <p role="status" className="text-xs text-warning">No fields are mapped yet. Differently worded column names are not matched automatically; choose the replacement column for each value to compare.</p>}
          <div className="grid grid-cols-2 gap-2 border-b border-surface-border pb-1 text-xs font-medium text-gray-400" aria-hidden>
            <span>Legacy: {draft.legacy.name}</span><span>Replacement: {draft.replacement.name}</span>
          </div>
          {draft.legacy.columns.filter((column) => !expectedKeys.includes(column.name)).map((column) => {
            const actual = fields.find((field) => field.expected === column.name)?.actual ?? ''
            const other = draft.replacement.columns.find((candidate) => candidate.name === actual)
            const warningId = other && !comparableTypes(column, other) ? `compare-type-${draft.legacy.columns.indexOf(column)}` : undefined
            return <div className="grid grid-cols-2 items-center gap-2" key={column.name}>
              <span className="break-all text-sm">{column.name}</span>
              <div className="min-w-0">
                <ColumnChoice dataset={draft.replacement} label={`Replacement for ${column.name}`} value={actual} describedBy={warningId}
                  unavailable={[...actualKeys, ...fields.map((field) => field.actual)]} onChange={(next) => { setParse(column.name); setMappings({ ...mappings, [column.name]: next }) }} />
              </div>
              {warningId && other && <CompareFieldCheck key={actual} id={warningId} legacy={draft.legacy} replacement={draft.replacement} column={column} other={other}
                parse={parses[column.name]} onParse={(parse) => setParse(column.name, parse)} />}
            </div>
          })}
          <p className="break-words text-xs text-gray-400">Replacement fields not compared: {draft.replacement.columns.filter((column) => !actualKeys.includes(column.name) && !fields.some((field) => field.actual === column.name)).map((column) => column.name).join(', ') || 'None'}</p>
        </section>
      </>}
      {error && <p role="alert" className="text-sm text-danger">{error}</p>}
    </div>
    {failing > 0 && <p id="compare-will-fail" className="compare-warning mt-2 text-xs">{failing === 1 ? '1 field will make this comparison fail. Fix it or set it to Not compared.' : `${failing} fields will make this comparison fail. Fix them or set them to Not compared.`}</p>}
    <footer className="mt-3 flex justify-end gap-2">
      <button className="btn-ghost" type="button" disabled={busy} onClick={() => void cancel()}>Cancel</button>
      <button className="btn-primary" type="button" aria-describedby={failing > 0 ? 'compare-will-fail' : undefined} disabled={busy || (draft ? !ready : !canPrepare)} onClick={() => void next()}>
        {busy ? 'Working…' : draft ? 'Open comparison' : 'Review keys and fields'}
      </button>
    </footer>
  </Dialog>
}
