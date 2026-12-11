import { useState } from 'react'
import { Plus, Trash2 } from 'lucide-react'
import type { ColumnContract, ColumnType, InputContract } from '../types'

const TYPES: ColumnType[] = ['string', 'integer', 'float', 'boolean', 'date', 'json', 'unknown']

interface Props {
  contract: InputContract
  onSave: (schema: ColumnContract[]) => Promise<void>
}

interface Draft {
  name: string
  type: ColumnType
  required: boolean
  aliases: string
}

function toDraft(c: ColumnContract): Draft {
  return { name: c.name, type: c.type || 'unknown', required: c.required, aliases: (c.aliases ?? []).join(', ') }
}

export function draftToSchema(rows: Draft[]): ColumnContract[] {
  return rows.map((r) => ({
    name: r.name.trim(),
    type: r.type,
    required: r.required,
    aliases: r.aliases.split(',').map((a) => a.trim()).filter(Boolean),
  }))
}

/** Edits the columns a workflow expects from each new input file: names,
 *  types, whether they are required, and alternative names (aliases) that
 *  bind automatically. The server validates the result. */
export function ContractEditor({ contract, onSave }: Props) {
  const [rows, setRows] = useState<Draft[]>(() => contract.schema.map(toDraft))
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const update = (i: number, patch: Partial<Draft>) => setRows((prev) => prev.map((r, j) => (j === i ? { ...r, ...patch } : r)))

  async function save() {
    setSaving(true)
    setError(null)
    try {
      await onSave(draftToSchema(rows))
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="flex flex-col gap-2 p-4 text-xs">
      <p className="text-gray-500">
        Columns expected from every input of <span className="font-mono text-gray-300">{contract.name || contract.id}</span>.
        Aliases are other header names that bind to the column automatically (comma-separated).
      </p>
      <table className="w-full">
        <thead className="text-2xs uppercase tracking-wider text-gray-600">
          <tr>
            <th className="py-1 text-left font-semibold">Column</th>
            <th className="py-1 text-left font-semibold">Type</th>
            <th className="py-1 text-center font-semibold">Required</th>
            <th className="py-1 text-left font-semibold">Aliases</th>
            <th />
          </tr>
        </thead>
        <tbody>
          {rows.map((row, i) => (
            <tr key={i} className="border-t border-surface-border/60">
              <td className="py-1 pr-2">
                <input className="field-input-mono w-full" value={row.name} aria-label={`Column ${i + 1} name`}
                  onChange={(e) => update(i, { name: e.target.value })} />
              </td>
              <td className="py-1 pr-2">
                <select className="field-input w-full" value={row.type} aria-label={`Column ${i + 1} type`}
                  onChange={(e) => update(i, { type: e.target.value as ColumnType })}>
                  {TYPES.map((t) => <option key={t} value={t}>{t}</option>)}
                </select>
              </td>
              <td className="py-1 text-center">
                <input type="checkbox" checked={row.required} aria-label={`Column ${i + 1} required`}
                  onChange={(e) => update(i, { required: e.target.checked })} />
              </td>
              <td className="py-1 pr-2">
                <input className="field-input-mono w-full" value={row.aliases} placeholder="e.g. customer_name, Customer"
                  aria-label={`Column ${i + 1} aliases`} onChange={(e) => update(i, { aliases: e.target.value })} />
              </td>
              <td className="py-1 text-right">
                <button type="button" className="icon-btn h-6 w-6" aria-label={`Remove column ${row.name || i + 1}`}
                  onClick={() => setRows((prev) => prev.filter((_, j) => j !== i))}>
                  <Trash2 size={12} aria-hidden />
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <div className="flex items-center gap-2">
        <button type="button" className="btn-ghost px-2 py-1 text-xs"
          onClick={() => setRows((prev) => [...prev, { name: '', type: 'string', required: false, aliases: '' }])}>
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
