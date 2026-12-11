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
            const mappings = run.binding?.columnMappings ?? []
            const renamed = mappings.filter((m) => !m.missing && m.actualName && m.actualName !== m.expectedName)
            return (
              <tr key={run.id} className="border-t border-surface-border/60 text-gray-400">
                <td className="px-4 py-1.5 whitespace-nowrap tabular-nums">{new Date(run.startedAt).toLocaleString()}</td>
                <td className="px-2 py-1.5 capitalize">{run.status}</td>
                <td className="px-2 py-1.5 text-right tabular-nums whitespace-nowrap">
                  {run.status === 'succeeded' ? `${run.metrics.rowsIn.toLocaleString()} → ${run.metrics.rowsOut.toLocaleString()}` : '—'}
                </td>
                <td className="px-2 py-1.5 truncate max-w-48" title={renamed.map((m) => `${m.actualName} → ${m.expectedName}`).join(', ')}>
                  {mappings.length === 0 ? '—' : renamed.length === 0 ? 'exact' : `${renamed.length} renamed`}
                </td>
                <td className="px-2 py-1.5">
                  {(run.drift?.length ?? 0) > 0 ? (
                    <span className="inline-flex items-center gap-1 text-warning" title={run.drift!.map((w) => `${w.column || 'dataset'}: ${w.message}`).join('\n')}>
                      <AlertTriangle size={11} aria-hidden /> {run.drift!.length}
                    </span>
                  ) : run.previousRunId ? 'none' : '—'}
                </td>
                <td className="px-4 py-1.5 text-right whitespace-nowrap">
                  {run.inputDatasetId && (
                    <button type="button" className="btn-ghost px-1.5 py-0.5 text-2xs" onClick={() => onOpenDataset(run.inputDatasetId!)}>Input</button>
                  )}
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
