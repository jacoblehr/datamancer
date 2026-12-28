import { useEffect, useState } from 'react'
import { listen } from '@tauri-apps/api/event'
import { AlertTriangle, Loader2 } from 'lucide-react'
import { MAX_RECONNECT_ATTEMPTS, useEventStreamDegraded } from '../hooks/useBackendEvents'

type BackendState =
  | { kind: 'ok' }
  | { kind: 'restarting'; detail: string }
  | { kind: 'failed'; detail: string }
  | { kind: 'events-stopped' }

/** Reports backend crashes and restarts announced by the desktop shell. */
export function BackendStatusBanner() {
  const [state, setState] = useState<BackendState>({ kind: 'ok' })
  useEffect(() => {
    const unlisten = [
      listen<string>('backend://exited', (e) => setState({ kind: 'restarting', detail: String(e.payload) })),
      listen('backend://restarted', () => setState({ kind: 'ok' })),
      listen<string>('backend://failed', (e) => setState({ kind: 'failed', detail: String(e.payload) })),
    ]
    return () => { unlisten.forEach((p) => { p.then((fn) => fn()).catch(() => {}) }) }
  }, [])
  const eventsStopped = useEventStreamDegraded()
  // Process-level state from the shell wins; live-event loss is shown only when the shell is otherwise healthy.
  if (state.kind !== 'ok') return <BackendStatusMessage state={state} />
  if (eventsStopped) return <BackendStatusMessage state={{ kind: 'events-stopped' }} />
  return null
}

export function BackendStatusMessage({ state }: { state: Exclude<BackendState, { kind: 'ok' }> }) {
  const failed = state.kind === 'failed' || state.kind === 'events-stopped'
  return (
    <div role="status" className={`flex items-center gap-2 px-4 py-1.5 text-xs ${failed ? 'bg-danger/15 text-danger' : 'bg-warning/15 text-warning'}`}>
      {failed ? <AlertTriangle size={13} aria-hidden /> : <Loader2 size={13} className="animate-spin" aria-hidden />}
      <span>{bannerText(state)}</span>
    </div>
  )
}

function bannerText(state: Exclude<BackendState, { kind: 'ok' }>): string {
  switch (state.kind) {
    case 'failed':
      return `The data engine stopped and could not be restarted: ${state.detail}`
    case 'events-stopped':
      return `Live updates stopped after ${MAX_RECONNECT_ATTEMPTS} reconnect attempts. Run progress will not refresh until the data engine restarts.`
    case 'restarting':
      return 'The data engine stopped unexpectedly and is restarting… Work in progress may need to be repeated.'
  }
}
