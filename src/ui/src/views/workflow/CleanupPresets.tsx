import { useState } from 'react'
import { transformApi } from '../../api/transform'
import { Dialog } from '../../components/Dialog'
import type { Column, DiffResult, TransformOp } from '../../types'

const presets: Record<string, { role: string; name: string; op: TransformOp }[]> = {
  'Contact cleanup': [{ role: 'Display name', name: 'Trim names', op: 'trim' }, { role: 'Email address', name: 'Validate email addresses', op: 'validate_email' }],
  'Reconciliation': [{ role: 'Reference', name: 'Trim references', op: 'trim' }, { role: 'Amount', name: 'Parse amounts', op: 'parse_currency' }],
  'Inventory normalization': [{ role: 'Item code', name: 'Trim item codes', op: 'trim' }, { role: 'Quantity', name: 'Parse quantities', op: 'parse_number' }],
}

type Draft = { name: string; config: Record<string, unknown> }

export function CleanupPresets({ datasetId, columns, onAdd }: { datasetId: string; columns: Column[]; onAdd: (steps: Draft[]) => Promise<void> }) {
  const [preset, setPreset] = useState('')
  const [mapping, setMapping] = useState<Record<string, string>>({})
  const [excluded, setExcluded] = useState<string[]>([])
  const [results, setResults] = useState<DiffResult[] | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const suggestions = presets[preset] ?? []
  const steps = suggestions.filter(({ role }) => !excluded.includes(role))
  const chosen = steps.map(({ role }) => mapping[role])
  const mapped = steps.length > 0 && chosen.every(Boolean) && new Set(chosen).size === chosen.length

  function select(name: string) {
    setPreset(name)
    setMapping({})
    setExcluded([])
    setResults(null)
    setError('')
  }
  async function review() {
    setResults(null)
    setError('')
    setBusy(true)
    try {
      setResults(await Promise.all(steps.map(({ role, op }) => transformApi.preview(datasetId, { column: mapping[role], op }, 20))))
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }
  async function accept() {
    setBusy(true)
    setError('')
    try {
      await onAdd(steps.map(({ role, name, op }) => ({ name, config: { column: mapping[role], op } })))
      select('')
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
      setResults(null)
    } finally {
      setBusy(false)
    }
  }

  return <>
    <button type="button" className="btn-ghost text-xs" onClick={() => select('Contact cleanup')}>Cleanup presets</button>
    {preset && <Dialog open onClose={() => { if (!busy) select('') }} title="Cleanup preset"
      description="Choose the suggestions to add, then map their columns. You can preview and add just one; the other suggestions are not applied.">
      <div className="mt-3 space-y-2 text-xs">
        <label>Preset <select className="field-input" disabled={busy} value={preset} onChange={(event) => select(event.target.value)}>
          {Object.keys(presets).map((name) => <option key={name}>{name}</option>)}
        </select></label>
        {suggestions.map(({ role, name }) => {
          const index = steps.findIndex((step) => step.role === role)
          return <div key={role} className="space-y-1">
            <label className="flex items-center gap-2">
              <input type="checkbox" checked={index >= 0} disabled={busy} onChange={(event) => {
                setExcluded(event.target.checked ? excluded.filter((r) => r !== role) : [...excluded, role])
                setResults(null)
              }} />
              {name}
            </label>
            {index >= 0 && <label className="block">{role}
              <select className="field-input" value={mapping[role] ?? ''} disabled={busy} onChange={(event) => {
                setMapping({ ...mapping, [role]: event.target.value })
                setResults(null)
              }}>
                <option value="">Choose column…</option>
                {columns.map(({ name: column }) => <option key={column}>{column}</option>)}
              </select>
              {results && <span className="text-gray-400">{results[index].summary.changedRows} changed rows in the first 20 rows</span>}
            </label>}
          </div>
        })}
        {error && <p role="alert" className="text-danger">{error}</p>}
        <div className="flex gap-2">
          <button type="button" className="btn-ghost" disabled={!mapped || busy} onClick={() => void review()}>Preview mapped steps</button>
          <button type="button" className="btn-primary" disabled={!results || busy} onClick={() => void accept()}>Add selected {steps.length === 1 ? 'step' : 'steps'}</button>
        </div>
      </div>
    </Dialog>}
  </>
}
