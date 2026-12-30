import { useEffect, useRef, type ReactNode } from 'react'
import { RunSummary } from '../../components/RunSummary'
import { EmptiedBadge, emptiedColumns } from './EmptiedBadge'
import { RunHistory } from '../../components/RunHistory'
import { RunStatusBadge, formatDuration } from './RunBar'
import { blockingCompareStep } from '../../lib/verification'
import { opLabel } from './stepText'
import type { Run } from '../../types'
import { ErrorText } from '../../components/ErrorText'

interface Props {
  workflowId: string
  run: Run | null
  trackedRun?: Run | null
  logs: string[]
  onOpenDataset: (datasetId: string, title: string) => void
  onExportDataset: (datasetId: string) => void
  compareStepIds?: string[]
  onOpenFindings?: (run: Run, stepId: string) => void
  runLocked?: boolean
  onReplay?: (runId: string) => Promise<void>
  /** The latest run's verdict for publishing, with its button. */
  publishOutput?: ReactNode
}

/** Latest run in detail (drift, what each step did, log), then the run history. */
export function RunsPanel({ workflowId, run, trackedRun, logs, onOpenDataset, onExportDataset, compareStepIds, onOpenFindings, runLocked, onReplay, publishOutput }: Props) {
  const logsEnd = useRef<HTMLDivElement>(null)
  const blocked = Boolean(blockingCompareStep(run))
  useEffect(() => { logsEnd.current?.scrollIntoView({ block: 'nearest' }) }, [logs.length])
  return (
    <div className="space-y-4 p-3">
      {publishOutput && (
        <section aria-labelledby="publish-heading" className="space-y-2 rounded-lg border border-surface-border p-2.5">
          <h3 id="publish-heading" className="section-label">Output</h3>
          {publishOutput}
        </section>
      )}
      {run && (
        <section aria-labelledby="latest-run" className="space-y-2">
          <h3 id="latest-run" className="section-label">Latest run</h3>
          <div className="flex items-center gap-2 text-xs">
            <RunStatusBadge status={run.status} blocked={blocked} />
            {run.status === 'succeeded' && <span className="text-gray-400">{formatDuration(run.metrics.duration)}</span>}
          </div>
          {blocked && (
            <p className="text-xs text-gray-400">The comparison found blockers, so no output was published. Findings and source rows are kept.</p>
          )}
          {run.status === 'failed' && !run.checkFailure && !run.outputDatasetId && !blocked && (
            <p className="text-xs text-gray-200">Run failed. Nothing was published.</p>
          )}
          {run.status === 'failed' && run.error && !blocked && (
            <p className="rounded border border-danger/30 bg-danger/10 px-2 py-1.5 text-xs error-on-tint"><ErrorText raw={run.error} /></p>
          )}
          <div className="rounded-lg border border-surface-border">
            <RunSummary run={run} defaultOpen />
          </div>
          {(run.stepMetrics?.length ?? 0) > 0 && (
            <div>
              <h4 className="mb-1 text-xs font-medium text-gray-300">What each step did</h4>
              <ol className="space-y-1 text-xs">
                {run.stepMetrics!.map((m, i) => {
                  const emptied = emptiedColumns(m)
                  const delta = m.rowsOut - m.rowsIn
                  return (
                    <li key={m.stepId || i} className="rounded border border-surface-border/70 px-2 py-1">
                      <div className="flex gap-2">
                        <span className="w-5 flex-none tabular-nums text-gray-500">{i + 1}</span>
                        <span className="min-w-0 flex-1 truncate text-gray-200" title={opLabel(m.op)}>{m.name || opLabel(m.op)}</span>
                        <span className="tabular-nums text-gray-400 whitespace-nowrap">
                          {delta === 0 ? `${m.rowsOut.toLocaleString()} rows` : `${delta > 0 ? '+' : '−'}${Math.abs(delta).toLocaleString()} rows`}
                        </span>
                      </div>
                      {emptied.map(([column, n]) => (
                        <p key={column} className="ml-7 mt-0.5"><EmptiedBadge count={n} column={column} /></p>
                      ))}
                    </li>
                  )
                })}
              </ol>
            </div>
          )}
          {logs.length > 0 && (
            <details>
              <summary className="cursor-pointer text-xs text-gray-400">Log ({logs.length} lines)</summary>
              <div className="mt-1 max-h-40 overflow-y-auto rounded bg-surface px-2 py-1 font-mono text-xs text-gray-400">
                {logs.map((line, i) => <div key={i} className="whitespace-pre-wrap break-all">{line}</div>)}
                <div ref={logsEnd} />
              </div>
            </details>
          )}
        </section>
      )}
      <section aria-labelledby="run-history" className="space-y-2">
        <h3 id="run-history" className="section-label">History</h3>
        <RunHistory
          key={workflowId}
          workflowId={workflowId}
          refreshKey={trackedRun ? `${trackedRun.id}:${trackedRun.status}` : undefined}
          trackedRun={trackedRun}
          onOpenDataset={onOpenDataset}
          onExportDataset={onExportDataset}
          compareStepIds={compareStepIds}
          onOpenFindings={onOpenFindings}
          runLocked={runLocked} onReplay={onReplay}
        />
      </section>
    </div>
  )
}
