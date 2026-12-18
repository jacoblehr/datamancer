import { AlertTriangle, CheckCircle2, Circle, ShieldAlert, XCircle } from 'lucide-react'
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
  const blocked = run.status === 'failed' && Boolean(run.blocked)
  const failed = run.status === 'failed' && !blocked
  const [tone, icon, label] = ok ? ['text-success', <CheckCircle2 key="i" size={11} aria-hidden />, 'Ran']
    : blocked ? ['text-warning', <ShieldAlert key="i" size={11} aria-hidden />, 'Found blockers']
    : failed ? ['text-danger', <XCircle key="i" size={11} aria-hidden />, 'Failed']
    : ['text-gray-400', <Circle key="i" size={11} aria-hidden />, run.status]
  return (
    <span className="inline-flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs">
      <span className={`inline-flex items-center gap-1 ${tone}`} title={blocked ? 'The comparison completed and held back output' : run.error}>
        {icon}
        {label} {formatRelativeTime(run.startedAt)}
      </span>
      {run.recipeChanged && (
        <span className="inline-flex items-center gap-1 text-warning" title="The workflow has been edited since this run">
          <AlertTriangle size={11} aria-hidden /> Recipe changed since this run
        </span>
      )}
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
