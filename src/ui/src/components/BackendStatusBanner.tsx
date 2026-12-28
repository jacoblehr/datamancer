import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { listen } from '@tauri-apps/api/event'
import { AlertTriangle, Loader2 } from 'lucide-react'
import { retryBackendEventStream, useEventStreamStatus, type EventStreamStatus } from '../hooks/useBackendEvents'

type BackendState = { kind: 'ok' } | { kind: 'restarting'; detail: string } | { kind: 'failed'; detail: string }
type BannerState = Exclude<BackendState, { kind: 'ok' }> | { kind: 'events'; status: Exclude<EventStreamStatus, 'live'> }

const BANNER_LAYOUT = 'flex flex-wrap items-center gap-x-3 gap-y-1.5 px-4 py-1.5 text-xs'
// Light-theme warning text is darkened in index.css so it keeps 4.5:1 on the tinted background.
const TONE_WARNING = 'bg-warning/15 text-warning events-banner-warning'
const TONE_DANGER = 'bg-danger/15 text-danger'

/**
 * Reports backend crashes and restarts announced by the desktop shell, and live
 * event stream loss. The role="status" container stays mounted so screen readers
 * announce each change; it is empty and unstyled while there is nothing to report.
 */
export function BackendStatusBanner() {
  const [state, setState] = useState<BackendState>({ kind: 'ok' })
  const eventStatus = useEventStreamStatus()
  useEffect(() => {
    const unlisten = [
      listen<string>('backend://exited', (e) => setState({ kind: 'restarting', detail: String(e.payload) })),
      listen('backend://restarted', () => setState({ kind: 'ok' })),
      listen<string>('backend://failed', (e) => setState({ kind: 'failed', detail: String(e.payload) })),
    ]
    return () => { unlisten.forEach((p) => { p.then((fn) => fn()).catch(() => {}) }) }
  }, [])
  // Process-level state from the shell wins; live-event loss is shown only when the shell is otherwise healthy.
  const view: BannerState | null = state.kind !== 'ok'
    ? state
    : eventStatus === 'live' ? null : { kind: 'events', status: eventStatus }

  // Focus handling: a focused control that unmounts would drop focus to the body.
  // Its cleanup sets this flag before the DOM removal; the effect after commit then
  // moves focus to the container while the banner remains, or to the view heading once it clears.
  const containerRef = useRef<HTMLDivElement>(null)
  const focusedControlRemovedRef = useRef(false)
  const onFocusedControlRemoved = useCallback(() => { focusedControlRemovedRef.current = true }, [])
  // Focus can also sit on the container itself (the banner box is focusable); when the banner
  // clears while it holds focus, the box stays mounted but empty, so move focus out of it.
  useEffect(() => {
    const focusLost = focusedControlRemovedRef.current
    focusedControlRemovedRef.current = false
    const focusInBanner = focusLost || document.activeElement === containerRef.current
    if (!focusInBanner) return
    if (!view) focusViewHeading()
    else if (focusLost) containerRef.current?.focus()
  })

  return (
    <div ref={containerRef} role="status" tabIndex={-1} className={view ? `${BANNER_LAYOUT} ${bannerTone(view)}` : ''}>
      {view && <BackendStatusMessage state={view} onFocusedControlRemoved={onFocusedControlRemoved} />}
    </div>
  )
}

/**
 * Moves focus to the current view's main heading, or its root when no heading is
 * present. The target is set to tabIndex -1 so it takes focus without joining the tab order.
 */
function focusViewHeading() {
  const target = document.querySelector<HTMLElement>('main h1') ?? document.querySelector<HTMLElement>('[data-view-root]')
  if (!target) return
  if (!target.hasAttribute('tabindex')) target.tabIndex = -1
  target.focus()
}

export function bannerTone(state: BannerState): string {
  return state.kind === 'failed' ? TONE_DANGER : TONE_WARNING
}

/** Message content for the banner container. Shell states and event loss share it. */
export function BackendStatusMessage({ state, onFocusedControlRemoved }: { state: BannerState; onFocusedControlRemoved?: () => void }) {
  if (state.kind === 'events') return <EventStreamMessage status={state.status} onFocusedControlRemoved={onFocusedControlRemoved} />
  const failed = state.kind === 'failed'
  return (
    <>
      {failed ? <AlertTriangle size={13} aria-hidden /> : <Loader2 size={13} className="animate-spin" aria-hidden />}
      <span>
        {failed
          ? `The data engine stopped and could not be restarted: ${state.detail}`
          : 'The data engine stopped unexpectedly and is restarting… Work in progress may need to be repeated.'}
      </span>
    </>
  )
}

function EventStreamMessage({ status, onFocusedControlRemoved }: { status: Exclude<EventStreamStatus, 'live'>; onFocusedControlRemoved?: () => void }) {
  const reconnecting = status === 'reconnecting'
  const buttonRef = useRef<HTMLButtonElement>(null)
  // Captured at mount: the button node stays the same across stopped and reconnecting.
  // Layout cleanup runs before the DOM removal, so activeElement still reports the button.
  useLayoutEffect(() => {
    const button = buttonRef.current
    return () => {
      if (button && document.activeElement === button) onFocusedControlRemoved?.()
    }
  }, [onFocusedControlRemoved])
  return (
    <>
      {reconnecting ? <Loader2 size={13} className="animate-spin" aria-hidden /> : <AlertTriangle size={13} aria-hidden />}
      <span>{reconnecting ? 'Reconnecting…' : 'Live updates are off. Run log messages and automation notices may not appear.'}</span>
      {/* aria-disabled rather than disabled keeps focus on the button while an attempt runs. */}
      <button
        ref={buttonRef}
        type="button"
        className="btn-secondary px-2 py-0.5 text-xs aria-disabled:pointer-events-none aria-disabled:opacity-60"
        aria-disabled={reconnecting}
        onClick={() => { if (!reconnecting) retryBackendEventStream() }}
      >
        Reconnect
      </button>
    </>
  )
}
