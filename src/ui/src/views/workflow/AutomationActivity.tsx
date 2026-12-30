import { AlertTriangle, CheckCircle2, CircleSlash, Loader2, XCircle } from 'lucide-react'
import { formatRelativeTime } from '../../lib/format'
import type { AutomationEvent, AutomationJob } from '../../types'

const STATUS: Record<AutomationEvent['status'], { label: string; Icon: typeof CheckCircle2; className: string }> = {
  succeeded: { label: 'Succeeded', Icon: CheckCircle2, className: 'text-success' },
  failed: { label: 'Failed', Icon: XCircle, className: 'text-danger' },
  check_failed: { label: 'Check failed', Icon: XCircle, className: 'text-danger' },
  drift: { label: 'Drift — not written', Icon: AlertTriangle, className: 'text-warning' },
  needs_review: { label: 'Needs review', Icon: AlertTriangle, className: 'text-warning' },
  queued: { label: 'Waiting', Icon: CircleSlash, className: 'text-gray-400' },
  running: { label: 'Running', Icon: Loader2, className: 'text-info' },
  interrupted: { label: 'Interrupted', Icon: AlertTriangle, className: 'text-warning' },
  skipped: { label: 'Nothing new', Icon: CircleSlash, className: 'text-gray-400' },
}

const LEFT_OUT_SHOWN_MAX = 3

const JOB_ACTION: Partial<Record<AutomationJob['state'], string>> = {
  succeeded: 'Replay', needs_review: 'Review mapping', failed: 'Retry', interrupted: 'Retry',
}

/** Looks disabled while staying focusable; the click handler must ignore it. */
export const ARIA_DISABLED = 'aria-disabled:cursor-default aria-disabled:opacity-40 aria-disabled:hover:bg-transparent aria-disabled:active:translate-y-0'

interface Props {
  jobs?: AutomationJob[]
  history?: AutomationEvent[]
  busy: boolean
  onJobAction: (job: AutomationJob) => void
}

export function AutomationActivity({ jobs = [], history = [], busy, onJobAction }: Props) {
  return <>
    {jobs.length > 0 && <section className="space-y-2" aria-labelledby="automation-jobs">
      <h3 id="automation-jobs" className="section-label">Inbox jobs</h3>
      <ul className="divide-y divide-surface-border rounded-md border border-surface-border">
        {jobs.map((job) => {
          const action = JOB_ACTION[job.state]
          return <ActivityRow key={job.id} event={job.event}>
            {action && <button type="button" className={`btn-ghost px-2 py-0.5 text-xs ${ARIA_DISABLED}`} aria-disabled={busy}
              onClick={() => { if (!busy) onJobAction(job) }}>{action}</button>}
          </ActivityRow>
        })}
      </ul>
    </section>}
    {history.length > 0 && <section className="space-y-2" aria-labelledby="automation-history">
      <h3 id="automation-history" className="section-label">Recent activity</h3>
      <ul className="divide-y divide-surface-border rounded-md border border-surface-border">
        {history.map((event, i) => <ActivityRow key={`${event.at}-${i}`} event={event} historical />)}
      </ul>
    </section>}
  </>
}

/** " · left out: a, b, c and 2 more", or nothing. */
function listed(label: string, names: string[] = []): string {
  const more = names.length - LEFT_OUT_SHOWN_MAX
  return names.length === 0 ? '' : ` · ${label}: ${names.slice(0, LEFT_OUT_SHOWN_MAX).join(', ')}${more > 0 ? ` and ${more} more` : ''}`
}

function ActivityRow({ event, historical = false, children }: {
  event: AutomationEvent
  historical?: boolean
  children?: React.ReactNode
}) {
  const { Icon, className, label } = STATUS[event.status] ?? STATUS.failed
  // A run waiting for review did not go on without anything.
  const without = event.status === 'needs_review' ? '' : listed('left out', event.leftOut) + listed('filled empty', event.filledEmpty)
  return <li className="space-y-1 p-2">
    <div className="flex items-center gap-2">
      {historical && <Icon size={12} className={className} aria-hidden />}
      <span className={`min-w-0 [overflow-wrap:anywhere] ${className}`}>{label}{without}</span>
      {event.file && <span className="min-w-0 flex-1 truncate font-mono text-gray-300">{event.file}</span>}
      {historical && <span className="ml-auto flex-none text-gray-400" title={new Date(event.at).toLocaleString()}>
        {formatRelativeTime(event.at)}
      </span>}
      {children}
    </div>
    {event.message && <p className="text-gray-400">{event.message}</p>}
    {event.output && <p className="truncate font-mono text-gray-400" title={event.output}>
      {historical && '→ '}{event.output}
    </p>}
  </li>
}
