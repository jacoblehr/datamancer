import { AlertTriangle, CheckCircle2, Loader2, ShieldAlert, XCircle } from 'lucide-react'
import { formatRunOutput } from '../../lib/runOutput'
import { ignoreRepeatedEnter } from '../../lib/inputModality'
import { blockingCompareStep, blockingFindingCount, hasCompareEvidence, verificationVerdict } from '../../lib/verification'
import type { Run } from '../../types'
import { EmptiedBadge, emptiedCount } from './EmptiedBadge'
import { InputChanges, hasInputChanges } from './InputChanges'
import { ErrorText } from '../../components/ErrorText'

export function formatDuration(ns: number): string {
  const ms = ns / 1_000_000
  if (ms < 1000) return `${Math.round(ms)}ms`
  return `${(ms / 1000).toFixed(1)}s`
}

/** Total values that steps left empty during a run. */
export function emptiedValues(run: Run): number {
  return (run.stepMetrics ?? []).reduce((sum, m) => sum + emptiedCount(m), 0)
}

/**
 * A run's outcome. `blocked` marks a failed run whose compare gate held back
 * output: the verification worked and found blockers, so it is not shown as a crash.
 */
export function RunStatusBadge({ status, blocked = false }: { status: Run['status']; blocked?: boolean }) {
  if (blocked) {
    return <span className="badge-warning gap-1 text-xs whitespace-nowrap"><ShieldAlert size={12} aria-hidden /> Verified with blockers</span>
  }
  if (status === 'succeeded') {
    return <span className="badge-success gap-1 text-xs"><CheckCircle2 size={12} aria-hidden /> Succeeded</span>
  }
  if (status === 'failed') {
    return <span className="badge-error gap-1 text-xs"><XCircle size={12} aria-hidden /> Failed</span>
  }
  if (status === 'cancelled') return <span className="badge bg-surface-overlay text-xs text-gray-400">Cancelled</span>
  return <span className="badge-info gap-1 text-xs"><Loader2 size={12} className="animate-spin" aria-hidden /> Run in progress</span>
}

export const INITIAL_HISTORY_LIMIT = 50

/** Whether a run executed an earlier recipe than the workflow's current one. */
export function ranEarlierRecipe(run: Run, recipeSha256: string | undefined): boolean {
  const ran = run.provenance?.recipeSha256
  return Boolean(ran && recipeSha256 && ran !== recipeSha256)
}

export function compareEligible(run: Run, stepIds: string[]): boolean {
  return stepIds.some((stepId) => hasCompareEvidence(run, stepId))
}

interface Props {
  run: Run
  /** Open the Runs panel (drift, step results, logs, history). */
  onOpenDetails: () => void
  compareStepIds?: string[]
  onOpenFindings?: (stepId: string) => void
  /** The workflow has been edited since this run, so its outcome may not hold. */
  recipeChanged?: boolean
  /** The input file this run read, and when. */
  inputLabel?: string | null
}

/** One-line status of the latest run, below the data view. */
export function RunBar({ run, onOpenDetails, compareStepIds = [], onOpenFindings, recipeChanged = false, inputLabel }: Props) {
  const drift = run.drift?.length ?? 0
  const emptied = emptiedValues(run)
  const blockedStep = blockingCompareStep(run)
  const blockedSummary = blockedStep ? run.compareSummaries?.[blockedStep] : undefined
  const blockers = blockedSummary ? blockingFindingCount(blockedSummary) : 0
  return (
    <div className="flex min-h-10 min-w-0 flex-wrap items-center gap-x-3 gap-y-1 border-t border-surface-border bg-surface-raised/80 px-4 py-1 text-xs" role="status">
      <RunStatusBadge status={run.status} blocked={Boolean(blockedStep)} />
      {inputLabel && <span className="min-w-0 text-gray-200 [overflow-wrap:anywhere]">{inputLabel}</span>}
      {recipeChanged && <RecipeChangedNote run={run} />}
      {blockedStep && (
        <span className="inline-flex items-center gap-2 whitespace-nowrap text-gray-300">
          {blockers.toLocaleString()} finding{blockers === 1 ? '' : 's'} held back the output
          {onOpenFindings && <button type="button" data-next-action="findings" onKeyDown={ignoreRepeatedEnter} className="text-brand hover:underline" onClick={() => onOpenFindings(blockedStep)}>Open findings</button>}
        </span>
      )}
      {run.status === 'succeeded' && (
        <>
          <span className="tabular-nums text-gray-400 whitespace-nowrap">
            {run.metrics.rowsIn.toLocaleString()} rows in → <span className="font-medium text-gray-100">{formatRunOutput(run)}</span>
          </span>
          <span className="text-gray-500 whitespace-nowrap">{formatDuration(run.metrics.duration)}</span>
          {!run.previousRunId && !run.replayedFrom && <span className="text-gray-400 whitespace-nowrap">No earlier successful run; this input is now the baseline</span>}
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
        </>
      )}
      {compareStepIds.filter((id) => id !== blockedStep && hasCompareEvidence(run, id)).map((id) => (
        <span key={id} className="inline-flex items-center gap-2 whitespace-nowrap">
          {verificationVerdict(run, id)}
          {onOpenFindings && <button type="button" data-next-action="findings" onKeyDown={ignoreRepeatedEnter} className="text-brand hover:underline" onClick={() => onOpenFindings(id)}>Open findings</button>}
        </span>
      ))}
      {(run.status === 'failed' || run.status === 'cancelled') && !blockedStep && (
        run.error ? <ErrorText raw={run.error} truncate className="text-danger" /> : <span className="text-danger">{`Run ${run.status}`}</span>
      )}
      <button type="button" className="btn-ghost ml-auto px-2 py-0.5 text-xs flex-none" onClick={onOpenDetails}>
        Details
      </button>
      {run.status === 'succeeded' && hasInputChanges(run) && <div className="w-full min-w-0"><InputChanges run={run} /></div>}
    </div>
  )
}

/** Marks a run whose recipe has since been edited. */
export function RecipeChangedNote({ run }: { run?: Run }) {
  return (
    <span className="inline-flex items-center gap-1 whitespace-nowrap text-warning" title="Run again to see the outcome of the current steps">
      <AlertTriangle size={12} aria-hidden /> {run?.checkFailure ? 'Out of date. Run again.' : 'Recipe changed since this run'}
    </span>
  )
}
