import { useState } from 'react'
import { AlertTriangle } from 'lucide-react'
import { ConfirmDialog } from '../../components/Dialog'
import { isUnconfirmed, type TrackingKind } from './workflowRunSession'

export const RUN_TRACKING_DESCRIPTION_ID = 'run-tracking-description'

const STATUS_COPY = {
  checkingActive: ['Checking for an active run…', ''],
  submitting: ['Starting run…', ''],
  checkingSubmit: ['Checking whether the run started…', ''],
  progress: ['Run in progress', 'It may be waiting for another run.'],
  slow: ['Run in progress', 'Taking longer than usual. You can keep working.'],
  reconnecting: ['Run in progress', 'Reconnecting…'],
  unknown: ['Run status unknown', 'Can’t reach Datamancer. The run may still be going.'],
  unconfirmedActive: ['Couldn’t confirm that your run started', 'A run is active. It may not be yours. Check Runs before trying again.'],
  unconfirmedClear: ['Couldn’t confirm that your run started', 'Check Runs before trying again.'],
  unconfirmedOffline: ['Couldn’t confirm that your run started', 'Can’t check for an active run. Check Runs before trying again.'],
  cancelUnknown: ['Run status unknown', 'Cancel not confirmed. The run may still be going.'],
  gone: ['Run record not found', 'Check Runs before running again.'],
} satisfies Partial<Record<TrackingKind, [string, string]>>

export function trackingUnknown(kind: TrackingKind): boolean {
  return kind === 'unknown' || kind === 'cancelUnknown' || isUnconfirmed(kind)
}

interface Props {
  kind: TrackingKind
  checking: boolean
  cancelling: boolean
  hasRun: boolean
  notice: string | null
  onCheck: () => void
  onCancel: () => void
  onOpenRuns: () => void
  onDismiss: () => void
  onRestart: () => void
}

/** One live region for the status copy, independent of poll ticks and action labels. */
export function RunTracking({ kind, checking, cancelling, hasRun, notice, onCheck, onCancel, onOpenRuns, onDismiss, onRestart }: Props) {
  const [confirming, setConfirming] = useState(false)
  if (kind === 'idle' || kind === 'terminal') return null
  const [title, detail] = STATUS_COPY[kind]
  const unknown = trackingUnknown(kind)
  const gone = kind === 'gone'
  return <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-xs">
    <div id={RUN_TRACKING_DESCRIPTION_ID} role="status" className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-gray-300">
      <strong className={unknown || gone ? 'compare-warning inline-flex items-center gap-1' : 'font-medium text-gray-100'}>
        {(unknown || gone) && <AlertTriangle size={13} aria-hidden />} {title}
      </strong>
      {(notice || detail) && <span>{notice || detail}</span>}
    </div>
    {unknown && <button type="button" className="btn-ghost px-2 py-0.5 text-xs" aria-disabled={checking || cancelling}
      onClick={() => { if (!checking && !cancelling) onCheck() }}>{checking ? 'Checking…' : isUnconfirmed(kind) ? 'Check again' : 'Check status'}</button>}
    {kind === 'unconfirmedClear' && <button type="button" className="btn-ghost px-2 py-0.5 text-xs" aria-disabled={checking}
      onClick={() => { if (!checking) setConfirming(true) }}>Start again…</button>}
    {confirming && <ConfirmDialog title="Start another run?"
      body="The earlier attempt may already have run, or may still start. Starting again could create a duplicate run."
      confirmLabel="Start another run" confirmClassName="run-restart-confirm" onCancel={() => setConfirming(false)}
      onConfirm={() => { setConfirming(false); onRestart() }} />}
    {hasRun && !gone && <button type="button" className="btn-ghost px-2 py-0.5 text-xs" aria-disabled={cancelling}
      onClick={() => { if (!cancelling) onCancel() }}>{cancelling ? 'Cancelling…' : 'Cancel run'}</button>}
    {(unknown || gone) && <button type="button" className="btn-ghost px-2 py-0.5 text-xs" onClick={onOpenRuns}>Open Runs</button>}
    {gone && <button type="button" className="btn-ghost px-2 py-0.5 text-xs" onClick={onDismiss}>Dismiss</button>}
  </div>
}
