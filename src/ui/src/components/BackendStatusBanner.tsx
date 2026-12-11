import { useEffect, useState } from 'react'
import { listen } from '@tauri-apps/api/event'
import { AlertTriangle, Loader2 } from 'lucide-react'

type BackendState = { kind: 'ok' } | { kind: 'restarting'; detail: string } | { kind: 'failed'; detail: string }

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
  if (state.kind === 'ok') return null
  return <BackendStatusMessage state={state} />
}

export function BackendStatusMessage({ state }: { state: Exclude<BackendState, { kind: 'ok' }> }) {
  const failed = state.kind === 'failed'
  return (
    <div role="status" className={`flex items-center gap-2 px-4 py-1.5 text-xs ${failed ? 'bg-danger/15 text-danger' : 'bg-warning/15 text-warning'}`}>
      {failed ? <AlertTriangle size={13} aria-hidden /> : <Loader2 size={13} className="animate-spin" aria-hidden />}
      <span>
        {failed
          ? `The data engine stopped and could not be restarted: ${state.detail}`
          : 'The data engine stopped unexpectedly and is restarting… Work in progress may need to be repeated.'}
      </span>
    </div>
  )
}
