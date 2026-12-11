import { useEffect, useState } from 'react'
import { AlertTriangle, History } from 'lucide-react'
import { workflowApi } from '../api/workflow'
import type { Run } from '../types'

interface Props {
  workflowId: string
  /** Changes when a run finishes, to refresh the list. */
  refreshKey?: string
  onOpenDataset: (datasetId: string) => void
  onExportDataset: (datasetId: string) => void
}

function outputDatasetId(run: Run): string | undefined {
  const id = run.artifacts?.[0]?.meta?.datasetId
  return typeof id === 'string' ? id : undefined
}

/** Past runs of a workflow: input, mapping, output and drift, with access to
 *  each run's input and output datasets (snapshots are immutable). */
export function RunHistory({ workflowId, refreshKey, onOpenDataset, onExportDataset }: Props) {
  const [runs, setRuns] = useState<Run[]>([])
  const [error, setError] = useState<string | null>(null)
  useEffect(() => {
    let current = true
    workflowApi.listRuns(workflowId)
      .then((list) => { if (current) { setRuns(list); setError(null) } })
      .catch((e: unknown) => { if (current) setError(e instanceof Error ? e.message : String(e)) })
    return () => { current = false }
  }, [workflowId, refreshKey])

  if (error) return <p className="px-4 py-2 text-xs text-danger">{error}</p>
  if (runs.length === 0) return <p className="px-4 py-2 text-xs text-gray-600">No runs yet.</p>
  return (
    <div className="max-h-56 overflow-y-auto">
      <table className="w-full text-xs">
        <thead className="sticky top-0 bg-surface text-2xs uppercase tracking-wider text-gray-600">
          <tr>
            <th className="px-4 py-1.5 text-left font-semibold"><History size={11} className="inline" aria-hidden /> Started</th>
            <th className="px-2 py-1.5 text-left font-semibold">Status</th>
            <th className="px-2 py-1.5 text-right font-semibold">Rows in → out</th>
            <th className="px-2 py-1.5 text-left font-semibold">Mapping</th>
            <th className="px-2 py-1.5 text-left font-semibold">Changes</th>
            <th className="px-4 py-1.5" />
          </tr>
        </thead>
        <tbody>
          {runs.map((run) => {
            const output = outputDatasetId(run)
            const refs = Object.entries(run.referenceInputs ?? {})
            const bindings = [run.binding, ...refs.map(([, ref]) => ref.binding)]
            const mappings = bindings.flatMap((b) => (b?.columnMappings ?? []).map((m) => ({ ...m, input: b?.contractId })))
            const renamed = mappings.filter((m) => !m.missing && m.actualName && m.actualName !== m.expectedName)
            const mappingDetails = mappings.map((m) => `${m.input}: ${m.actualName || '(unmapped)'} → ${m.expectedName}`)
            const drift = run.drift ?? []
            const fullBaseline = run.previousRunId && refs.every(([, ref]) => ref.compared)
            return (
              <tr key={run.id} className="border-t border-surface-border/60 text-gray-400">
                <td className="px-4 py-1.5 whitespace-nowrap tabular-nums">{new Date(run.startedAt).toLocaleString()}</td>
                <td className="px-2 py-1.5 capitalize">{run.status}</td>
                <td className="px-2 py-1.5 text-right tabular-nums whitespace-nowrap">
                  {run.status === 'succeeded' ? `${run.metrics.rowsIn.toLocaleString()} → ${run.metrics.rowsOut.toLocaleString()}` : '—'}
                </td>
                <td className="px-2 py-1.5 truncate max-w-48" title={mappingDetails.join('\n')}>
                  {mappings.length === 0 ? '—' : bindings.some((b) => b && b.status !== 'ready') ? 'needs review' : renamed.length === 0 ? 'exact' : `${renamed.length} renamed`}
                </td>
                <td className="px-2 py-1.5">
                  {drift.length > 0 ? (
                    <span className="inline-flex items-center gap-1 text-warning" title={drift.map((w) => `${[w.inputId, w.column].filter(Boolean).join('.') || 'dataset'}: ${w.message}`).join('\n')}>
                      <AlertTriangle size={11} aria-hidden /> {drift.length}
                    </span>
                  ) : fullBaseline ? 'none detected' : '—'}
                </td>
                <td className="px-4 py-1.5 text-right whitespace-nowrap">
                  {run.inputDatasetId && (
                    <button type="button" className="btn-ghost px-1.5 py-0.5 text-2xs" onClick={() => onOpenDataset(run.inputDatasetId!)}>Input</button>
                  )}
                  {refs.map(([key, ref]) => ref.datasetId && (
                    <button key={key} type="button" className="btn-ghost px-1.5 py-0.5 text-2xs" title={`Open reference input ${key}`} onClick={() => ref.datasetId && onOpenDataset(ref.datasetId)}>{key}</button>
                  ))}
                  {output && (
                    <>
                      <button type="button" className="btn-ghost px-1.5 py-0.5 text-2xs" onClick={() => onOpenDataset(output)}>Output</button>
                      <button type="button" className="btn-ghost px-1.5 py-0.5 text-2xs" onClick={() => onExportDataset(output)}>Export</button>
                    </>
                  )}
                </td>
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}
