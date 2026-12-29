import { useId, useState } from 'react'
import { Plus, Trash2 } from 'lucide-react'
import type { ColumnContract, ColumnType, DriftPolicy, InputContract } from '../types'
import { errorMessage } from '../lib/errors'

const TYPES: ColumnType[] = ['string', 'integer', 'float', 'boolean', 'date', 'json', 'unknown']

const DRIFT_OPTIONS: ReadonlyArray<readonly [DriftPolicy, string]> = [
  ['', 'Track values and statistics'],
  ['stats', 'Statistics only (free text)'],
  ['ignore', "Don't check for drift"],
]

interface Props {
  contract: InputContract
  /** How the workflow names this input, e.g. "Primary" or "Reference prices". */
  label?: string
  onSave: (schema: ColumnContract[]) => Promise<void>
}

interface Draft {
  name: string
  type: ColumnType
  required: boolean
  aliases: string
  drift?: DriftPolicy
  /** Fail-run limit for values emptied by steps; '' = no limit. */
  maxEmptied: string
}

function toDraft(c: ColumnContract): Draft {
  return { name: c.name, type: c.type || 'unknown', required: c.required, aliases: (c.aliases ?? []).join(', '), drift: c.drift ?? '', maxEmptied: c.maxEmptied == null ? '' : String(c.maxEmptied) }
}

export function draftToSchema(rows: Draft[]): ColumnContract[] {
  return rows.map((r) => ({
    name: r.name.trim(),
    type: r.type,
    required: r.required,
    aliases: r.aliases.split(',').map((a) => a.trim()).filter(Boolean),
    ...(r.drift ? { drift: r.drift } : {}),
    ...(r.maxEmptied.trim() !== '' && Number.isFinite(Number(r.maxEmptied)) ? { maxEmptied: Math.max(0, Math.floor(Number(r.maxEmptied))) } : {}),
  }))
}

/** Edits the columns a workflow expects from each new input file: names,
 *  types, whether they are required, alternative names (aliases) that bind
 *  automatically, how drift is checked, and how many values steps may empty. The server validates the result. */
export function ContractEditor({ contract, label, onSave }: Props) {
  const requiredNoteId = useId()
  const [rows, setRows] = useState<Draft[]>(() => (contract.schema ?? []).map(toDraft))
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const update = (i: number, patch: Partial<Draft>) => setRows((prev) => prev.map((r, j) => (j === i ? { ...r, ...patch } : r)))

  async function save() {
    setSaving(true)
    setError(null)
    try {
      await onSave(draftToSchema(rows))
    } catch (e) {
      setError(errorMessage(e))
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="flex flex-col gap-2 text-xs">
      <p className="text-gray-400">
        Expected columns for the <span className="text-gray-200">{label ?? (contract.name || contract.id)}</span> input.
        Use aliases for alternate column names Datamancer should match automatically.
      </p>
      <p id={requiredNoteId} className="text-gray-400">Required: untick to let a run continue without a column your steps use; it is filled with empty values. An unticked column that no step uses also stays in the output, empty.</p>
      <ul className="space-y-2">
        {rows.map((row, i) => (
          <li key={i} className="space-y-1.5 rounded-lg border border-surface-border bg-surface/50 p-2">
            <div className="flex items-center gap-1.5">
              <input className="field-input-mono min-w-0 flex-1" value={row.name} aria-label={`Column ${i + 1} name`}
                onChange={(e) => update(i, { name: e.target.value })} />
              <select className="field-input w-24 flex-none" value={row.type} aria-label={`Column ${i + 1} type`}
                onChange={(e) => update(i, { type: e.target.value as ColumnType })}>
                {TYPES.map((t) => <option key={t} value={t}>{t}</option>)}
              </select>
              <button type="button" className="icon-btn h-6 w-6 flex-none hover:text-danger" aria-label={`Remove column ${row.name || i + 1}`}
                onClick={() => setRows((prev) => prev.filter((_, j) => j !== i))}>
                <Trash2 size={12} aria-hidden />
              </button>
            </div>
            <input className="field-input-mono" value={row.aliases} placeholder="Aliases, e.g. customer_name, Customer"
              aria-label={`Column ${i + 1} aliases`} onChange={(e) => update(i, { aliases: e.target.value })} />
            <div className="flex items-center gap-3">
              <label className="flex items-center gap-1.5 text-gray-300">
                <input type="checkbox" checked={row.required} aria-label={`Column ${i + 1} required`} aria-describedby={requiredNoteId}
                  onChange={(e) => update(i, { required: e.target.checked })} />
                Required
              </label>
              <select className="field-input ml-auto w-auto py-0.5" value={row.drift ?? ''} aria-label={`Column ${i + 1} drift checks`}
                title="How changes in this column are reported between runs"
                onChange={(e) => update(i, { drift: e.target.value as DriftPolicy })}>
                {DRIFT_OPTIONS.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
              </select>
            </div>
            <label className="flex items-center gap-1.5 text-gray-300" title="Stop the run (exit 3 headless, nothing written) when steps blank more values than this">
              Fail if more than
              <input type="number" min={0} className="field-input-mono w-16 py-0.5" value={row.maxEmptied} placeholder="–"
                aria-label={`Column ${i + 1} emptied values limit`} onChange={(e) => update(i, { maxEmptied: e.target.value })} />
              values are emptied
            </label>
          </li>
        ))}
      </ul>
      <div className="flex items-center gap-2">
        <button type="button" className="btn-ghost px-2 py-1 text-xs"
          onClick={() => setRows((prev) => [...prev, { name: '', type: 'string', required: false, aliases: '', drift: '', maxEmptied: '' }])}>
          <Plus size={12} aria-hidden /> Add column
        </button>
        <button type="button" className="btn-primary ml-auto px-3 py-1 text-xs disabled:opacity-50" disabled={saving} onClick={save}>
          {saving ? 'Saving…' : 'Save contract'}
        </button>
      </div>
      {error && <p className="text-danger" role="alert">{error}</p>}
    </div>
  )
}
