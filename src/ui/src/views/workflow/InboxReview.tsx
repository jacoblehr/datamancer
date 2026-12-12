import { useEffect, useState } from 'react'
import { importApi } from '../../api/import'
import { workflowApi } from '../../api/workflow'
import { Dialog } from '../../components/Dialog'
import type { AutomationJob, ColumnMapping, InboxApproval, InputBinding } from '../../types'
import { errorMessage } from '../../lib/errors'

interface Item { binding: InputBinding; columns: string[] }

export function InboxReview({ job, onClose, onApprove }: {
  job: AutomationJob
  onClose: () => void
  onApprove: (approval: InboxApproval) => Promise<void>
}) {
  const [items, setItems] = useState<Item[]>([])
  const [edits, setEdits] = useState<Record<string, ColumnMapping[]>>({})
  const [saveAliases, setSaveAliases] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const runId = job.event.runId ?? ''

  useEffect(() => {
    let active = true
    async function load() {
      const run = await workflowApi.getRun(runId)
      const bindings = [run.binding, ...Object.values(run.referenceInputs ?? {}).map((ref) => ref.binding)]
        .filter((b): b is InputBinding => b != null && b.status !== 'ready')
      if (!bindings.length) throw new Error('No unresolved input mappings were recorded.')
      const proposed = await Promise.all(bindings.map(async (binding) => ({ binding,
        columns: (await importApi.getDataset(binding.datasetId)).columns.map(({ name }) => name) })))
      if (active) {
        setItems(proposed)
        setEdits(Object.fromEntries(proposed.map(({ binding }) => [binding.contractId, binding.columnMappings])))
      }
    }
    load().catch((err: unknown) => { if (active) setError(String(err)) })
    return () => { active = false }
  }, [runId])

  async function approve() {
    setBusy(true)
    setError('')
    try {
      await onApprove({ runId, mappings: edits, saveAliases })
      onClose()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  return <Dialog open title="Review inbox mapping" description={job.event.file} onClose={() => { if (!busy) onClose() }} className="w-full max-w-xl p-4">
    <div className="my-2 max-h-[55vh] space-y-3 overflow-auto text-xs">
      {!items.length && !error && <p role="status">Loading captured input columns…</p>}
      {items.map(({ binding, columns }) => <section key={binding.contractId}>
        <h3 className="font-semibold">{binding.contractId}</h3>
        {binding.problems?.map((problem) => <p key={problem} className="text-warning">{problem}</p>)}
        <table className="w-full text-left"><thead><tr><th>Expected</th><th>Source column</th><th>Original match</th></tr></thead>
          <tbody>{edits[binding.contractId]?.map((mapping, index) => {
            const original = binding.columnMappings[index]
            return <tr key={mapping.expectedName}>
              <td>{mapping.expectedName}</td>
              <td><select className="field-input" aria-label={`Source for ${binding.contractId}.${mapping.expectedName}`} value={mapping.actualName} disabled={busy}
                onChange={(event) => setEdits({ ...edits, [binding.contractId]: edits[binding.contractId].map((current) => current.expectedName === mapping.expectedName ? { ...current, actualName: event.target.value } : current) })}>
                <option value="">Unmapped</option>{columns.map((column) => <option key={column}>{column}</option>)}
              </select></td>
              <td>{original.actualName ? `${original.actualName} (${Math.round(original.confidence * 100)}%)` : 'No match'}</td>
            </tr>
          })}</tbody>
        </table>
      </section>)}
      {error && <p role="alert" className="text-danger">{error}</p>}
    </div>
    <div className="flex items-center justify-between gap-2 text-xs">
      <label><input type="checkbox" checked={saveAliases} disabled={busy} onChange={(event) => setSaveAliases(event.target.checked)} /> Save approved names as aliases</label>
      <button type="button" className="btn-primary" disabled={!items.length || busy} onClick={() => void approve()}>Approve &amp; retry</button>
    </div>
  </Dialog>
}
