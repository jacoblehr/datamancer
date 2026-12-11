import { useEffect, useState } from 'react'
import { workflowApi } from '../../api/workflow'
import { Dialog } from '../../components/Dialog'
import type { Dataset } from '../../types'

interface Props {
  workflowId: string
  datasetId: string | null
  references: Record<string, string> | undefined
  step: { id: string; name: string; enabled: boolean }
  onCancel: () => void
  onApply: () => Promise<void>
}

export function StepTogglePreview({ workflowId, datasetId, references, step, onCancel, onApply }: Props) {
  const [result, setResult] = useState<{ before: Dataset; after: Dataset } | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  useEffect(() => {
    if (!datasetId) return
    let current = true
    const cursor = { kind: 'end' } as const
    Promise.all([
      workflowApi.materialize(workflowId, datasetId, cursor, references),
      workflowApi.materialize(workflowId, datasetId, cursor, references, step.id),
    ]).then(([before, after]) => { if (current) setResult({ before: before.dataset, after: after.dataset }) })
      .catch((e: unknown) => { if (current) setError(String(e)) })
    return () => { current = false }
  }, [workflowId, datasetId, references, step.id])

  const action = step.enabled ? 'Enable' : 'Disable'
  const columns = (data: Dataset) => new Map(data.columns.map(({ name, type }) => [name, type]))
  const before = result && columns(result.before)
  const after = result && columns(result.after)
  const added = before && after ? [...after.keys()].filter((name) => !before.has(name)) : []
  const removed = before && after ? [...before.keys()].filter((name) => !after.has(name)) : []
  const changed = before && after ? [...after.keys()].filter((name) => before.has(name) && before.get(name) !== after.get(name)) : []

  async function apply() {
    setSaving(true)
    try { await onApply() }
    catch (e) { setError(String(e)); setSaving(false) }
  }

  return (
    <Dialog open onClose={() => { if (!saving) onCancel() }} title={`${action} ${step.name}?`}>
      <div className="space-y-3 text-xs text-gray-300">
        {!datasetId ? <p>Choose an input to preview this change.</p>
          : error ? <p role="alert" className="text-warning">Preview unavailable: {error}</p>
          : !result ? <p role="status">Comparing final outputs…</p>
          : <>
            <p>Final output: <strong>{result.before.rowCount.toLocaleString()} → {result.after.rowCount.toLocaleString()}</strong> rows.</p>
            {added.length > 0 && <p>Added columns: {added.join(', ')}</p>}
            {removed.length > 0 && <p>Removed columns: {removed.join(', ')}</p>}
            {changed.length > 0 && <p>Changed column types: {changed.join(', ')}</p>}
            {!added.length && !removed.length && !changed.length && <p>Column names and types are unchanged. Cell values may still differ.</p>}
          </>}
        <div className="flex justify-end gap-2">
          <button type="button" className="btn-ghost" onClick={onCancel} disabled={saving}>Cancel</button>
          <button type="button" className="btn-primary" onClick={() => void apply()} disabled={saving || (!!datasetId && !result && !error)}>
            {saving ? 'Saving…' : `${action} step`}
          </button>
        </div>
      </div>
    </Dialog>
  )
}
