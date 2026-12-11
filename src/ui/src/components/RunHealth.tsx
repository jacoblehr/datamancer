import { AlertTriangle, CheckCircle2, Circle, XCircle } from 'lucide-react'
import { formatRelativeTime } from '../lib/format'
import type { RunBrief } from '../types'

/** Latest-run status in one line: outcome, when, and warnings worth a look. */
export function RunHealth({ run, compact = false }: { run?: RunBrief; compact?: boolean }) {
  if (!run) {
    return (
      <span className="inline-flex items-center gap-1 text-xs text-gray-400">
        <Circle size={11} aria-hidden /> Never run
      </span>
    )
  }
  const ok = run.status === 'succeeded'
  const failed = run.status === 'failed'
  return (
    <span className="inline-flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs">
      <span className={`inline-flex items-center gap-1 ${ok ? 'text-success' : failed ? 'text-danger' : 'text-gray-400'}`} title={run.error}>
        {ok ? <CheckCircle2 size={11} aria-hidden /> : failed ? <XCircle size={11} aria-hidden /> : <Circle size={11} aria-hidden />}
        {ok ? 'Ran' : failed ? 'Failed' : run.status} {formatRelativeTime(run.startedAt)}
      </span>
      {run.drift > 0 && (
        <span className="inline-flex items-center gap-1 text-warning" title="Input changes detected since the previous run">
          <AlertTriangle size={11} aria-hidden /> {run.drift} change{run.drift === 1 ? '' : 's'}
        </span>
      )}
      {!compact && run.emptied > 0 && (
        <span className="text-warning" title="Values that steps left empty">{run.emptied.toLocaleString()} emptied</span>
      )}
    </span>
  )
}
