import { useEffect } from 'react'
import { onBackendEvent } from '../hooks/useBackendEvents'
import type { AutomationEvent } from '../types'
import { useToast } from './ToastProvider'

interface Payload {
  workflowId: string
  workflowName: string
  event: AutomationEvent
}

/** The one-line summary shown for an automated run. */
export function automationMessage({ workflowName, event }: Payload): string | null {
  const file = event.file ? ` (${event.file})` : ''
  switch (event.status) {
    case 'succeeded': return `${workflowName}: ran${file}${event.message ? ` — ${event.message}` : ''}`
    case 'needs_review': return `${workflowName}${file} needs review: the file's columns need a mapping decision`
    case 'drift': return `${workflowName}${file}: input drift detected; output not written`
    case 'check_failed':
    case 'failed': return `${workflowName}${file} failed: ${event.message ?? 'unknown error'}`
    default: return null // nothing new on a schedule: not worth interrupting
  }
}

/**
 * Announces watched-folder and scheduled runs: a toast in the app, plus a
 * system notification when the window is in the background and the run
 * needs attention.
 */
export function AutomationNotifier() {
  const toast = useToast()
  useEffect(() => onBackendEvent('automation.run', (e) => {
    const payload = e.payload as Payload
    const message = automationMessage(payload)
    if (!message) return
    const ok = payload.event.status === 'succeeded'
    if (ok) toast.success(message)
    else if (payload.event.status === 'needs_review' || payload.event.status === 'drift') toast.warning(message)
    else toast.error(message)
    if (!ok && document.hidden && typeof Notification !== 'undefined') {
      const show = () => new Notification('Refinery', { body: message })
      if (Notification.permission === 'granted') show()
      else if (Notification.permission !== 'denied') void Notification.requestPermission().then((p) => { if (p === 'granted') show() })
    }
  }), [toast])
  return null
}
