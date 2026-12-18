import { AlertTriangle, CheckCircle2, Loader2, XCircle } from 'lucide-react'
import type { Run } from '../../types'
import { EmptiedBadge } from './EmptiedBadge'

export function formatDuration(ns: number): string {
  const ms = ns / 1_000_000
  if (ms < 1000) return `${Math.round(ms)}ms`
  return `${(ms / 1000).toFixed(1)}s`
}

/** Total values that steps left empty during a run. */
function emptiedValues(run: Run): number {
  return (run.stepMetrics ?? []).reduce(
    (sum, m) => sum + Object.values(m.newNulls ?? {}).reduce((a, n) => a + n, 0),
    0,
  )
}

export function RunStatusBadge({ status }: { status: Run['status'] }) {
  if (status === 'succeeded') {
    return <span className="badge-success gap-1 text-xs"><CheckCircle2 size={12} aria-hidden /> Succeeded</span>
  }
  if (status === 'failed') {
    return <span className="badge-error gap-1 text-xs"><XCircle size={12} aria-hidden /> Failed</span>
  }
  if (status === 'cancelled') return <span className="badge bg-surface-overlay text-xs text-gray-400">Cancelled</span>
  return <span className="badge-info gap-1 text-xs"><Loader2 size={12} className="animate-spin" aria-hidden /> Running</span>
}

export const INITIAL_HISTORY_LIMIT = 50

export function compareEligible(run: Run, stepIds: string[]): boolean {
  return run.status === 'succeeded' && stepIds.some((stepId) => Boolean(run.compareSummaries?.[stepId]))
}

interface Props {
  run: Run
  /** Open the Runs panel (drift, step results, logs, history). */
  onOpenDetails: () => void
  compareStepIds?: string[]
  onOpenFindings?: (stepId: string) => void
  /** Cancel the run while it is pending or running. */
  onCancel?: () => void
}

/** One-line status of the latest run, below the data view. */
export function RunBar({ run, onOpenDetails, compareStepIds = [], onOpenFindings, onCancel }: Props) {
  const drift = run.drift?.length ?? 0
  const emptied = emptiedValues(run)
  return (
    <div className="flex h-10 items-center gap-3 border-t border-surface-border bg-surface-raised/80 px-4 text-xs min-w-0" role="status">
      <RunStatusBadge status={run.status} />
      {run.status === 'succeeded' && (
        <>
          <span className="tabular-nums text-gray-400 whitespace-nowrap">
            {run.metrics.rowsIn.toLocaleString()} rows in → <span className="font-medium text-gray-100">{run.metrics.rowsOut.toLocaleString()} out</span>
          </span>
          <span className="text-gray-500 whitespace-nowrap">{formatDuration(run.metrics.duration)}</span>
          {!run.previousRunId && <span className="text-gray-400 whitespace-nowrap">First run: this input is now the baseline</span>}
          {run.previousRunId && drift === 0 && (
            <span className="inline-flex items-center gap-1 text-success whitespace-nowrap"><CheckCircle2 size={12} aria-hidden /> No input changes</span>
          )}
          {drift > 0 && (
            <button type="button" className="inline-flex items-center gap-1 text-warning hover:underline whitespace-nowrap" onClick={onOpenDetails}>
              <AlertTriangle size={12} aria-hidden /> {drift} input change{drift === 1 ? '' : 's'}
            </button>
          )}
          {emptied > 0 && (
            <EmptiedBadge count={emptied} title="Show which steps emptied values" onClick={onOpenDetails} />
          )}
          {onOpenFindings && compareStepIds.filter((stepId) => compareEligible(run, [stepId])).map((stepId) => (
            <button key={stepId} type="button" className="inline-flex items-center gap-1 text-brand hover:underline whitespace-nowrap focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand" onClick={() => onOpenFindings(stepId)}>
              Open findings
            </button>
          ))}
        </>
      )}
      {(run.status === 'pending' || run.status === 'running') && (
        <span className="inline-flex items-center gap-1.5 text-gray-400">
          <span className="live-dot" aria-hidden />
          Running · {run.phase.replace(/_/g, ' ')}
        </span>
      )}
      {run.status === 'running' && onCancel && (
        <button type="button" className="btn-ghost px-2 py-0.5 text-xs flex-none" onClick={onCancel}>Cancel run</button>
      )}
      {(run.status === 'failed' || run.status === 'cancelled') && (
        <span className="truncate text-danger" title={run.error}>{run.error || `Run ${run.status}`}</span>
      )}
      <button type="button" className="btn-ghost ml-auto px-2 py-0.5 text-xs flex-none" onClick={onOpenDetails}>
        Details
      </button>
    </div>
  )
}
