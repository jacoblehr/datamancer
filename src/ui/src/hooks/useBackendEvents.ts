/**
 * useBackendEvents — connects to the Go backend's WebSocket event stream and
 * dispatches typed events to the Zustand stores.
 *
 * Usage: call once at the app root, e.g. in App.tsx:
 *   useBackendEvents()
 */
import { useEffect, useSyncExternalStore } from 'react'
import { invoke } from '@tauri-apps/api/core'
import { listen } from '@tauri-apps/api/event'

// ── Event shapes ──────────────────────────────────────────────────────────────

export interface BackendEvent {
  type: string
  payload: unknown
  ts: string
}

// Run event types the backend publishes for a run's live log.
export const EventTypes = {
  RunProgress:    'run.progress',
  RunLogAppended: 'run.log.appended',
} as const

type EventHandler = (event: BackendEvent) => void

const globalHandlers: Map<string, Set<EventHandler>> = new Map()

/** Subscribe to a specific backend event type. Returns an unsubscribe fn. */
export function onBackendEvent(eventType: string, handler: EventHandler): () => void {
  if (!globalHandlers.has(eventType)) {
    globalHandlers.set(eventType, new Set())
  }
  globalHandlers.get(eventType)!.add(handler)
  return () => globalHandlers.get(eventType)?.delete(handler)
}

function dispatch(event: BackendEvent) {
  const handlers = globalHandlers.get(event.type)
  handlers?.forEach((h) => h(event))
}

// ── Degraded state ────────────────────────────────────────────────────────────

// True once the reconnect budget is spent. Banners read it so the user sees that
// live updates are stopped instead of silently stale.
let eventStreamDegraded = false
const degradedListeners: Set<() => void> = new Set()

function setEventStreamDegraded(next: boolean) {
  if (eventStreamDegraded === next) return
  eventStreamDegraded = next
  degradedListeners.forEach((listener) => listener())
}

function subscribeEventStreamDegraded(listener: () => void): () => void {
  degradedListeners.add(listener)
  return () => { degradedListeners.delete(listener) }
}

/** Returns true while live backend events are unavailable after the reconnect cap. */
export function isEventStreamDegraded(): boolean {
  return eventStreamDegraded
}

/** Returns true while live backend events are unavailable after the reconnect cap. */
export function useEventStreamDegraded(): boolean {
  return useSyncExternalStore(subscribeEventStreamDegraded, isEventStreamDegraded, () => false)
}

// ── Hook ──────────────────────────────────────────────────────────────────────

// Backoff doubles from the base delay and is capped, so the total wait across
// all attempts is bounded: 1+2+4+8+16+30+30+30+30+30 = 181 seconds at most.
const BASE_RECONNECT_DELAY_MS = 1_000
const MAX_RECONNECT_DELAY_MS = 30_000
export const MAX_RECONNECT_ATTEMPTS = 10
// Must match events.Protocol and tokenSubprotocolPrefix in the Go backend.
const EVENTS_PROTOCOL = 'datamancer.events'
const TOKEN_PROTOCOL_PREFIX = 'datamancer.token.'
// Emitted by the Tauri shell once a restarted backend is serving again.
const BACKEND_RESTARTED_EVENT = 'backend://restarted'

interface BackendConnection {
  port: number
  token: string
}

export interface BackendEventStreamDeps {
  invoke: (command: string) => Promise<BackendConnection>
  listen: (event: string, handler: () => void) => Promise<() => void>
  createSocket: (url: string, protocols: string[]) => WebSocket
  dispatch: (event: BackendEvent) => void
}

/**
 * Keeps one authenticated event socket open to the backend. Failed connection
 * lookups and closed sockets share one bounded retry budget. A restart event
 * resets that budget and reconnects at once, so a backend restart recovers even
 * after the cap was reached. Returns the cleanup function that stops everything.
 */
export function startBackendEventStream(deps: BackendEventStreamDeps): () => void {
  let unmounted = false
  // Bumped on every connect so a stale socket or lookup can never act on the current state.
  let generation = 0
  let socket: WebSocket | null = null
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  // Consecutive failed attempts since the last successful open or restart event.
  let attempts = 0

  function clearReconnectTimer() {
    if (reconnectTimer) {
      clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
  }

  function closeSocket() {
    const current = socket
    socket = null
    if (!current) return
    // Detach handlers first so closing an old socket cannot schedule a reconnect.
    current.onopen = null
    current.onmessage = null
    current.onerror = null
    current.onclose = null
    current.close()
  }

  function scheduleReconnect() {
    if (unmounted || reconnectTimer) return
    if (attempts >= MAX_RECONNECT_ATTEMPTS) {
      // Fail visibly: stop retrying and tell the user live updates are down.
      console.error(`Live backend events stopped after ${MAX_RECONNECT_ATTEMPTS} reconnect attempts; waiting for a backend restart.`)
      setEventStreamDegraded(true)
      return
    }
    const delay = Math.min(BASE_RECONNECT_DELAY_MS * 2 ** attempts, MAX_RECONNECT_DELAY_MS)
    attempts++
    reconnectTimer = setTimeout(() => {
      reconnectTimer = null
      void connect()
    }, delay)
  }

  async function connect() {
    if (unmounted) return
    clearReconnectTimer()
    closeSocket()
    const attemptGeneration = ++generation

    let connection: BackendConnection
    try {
      connection = await deps.invoke('get_backend_connection')
    } catch {
      // Tauri IPC is missing (browser dev mode) or the backend is still restarting.
      // Retry within the same budget; the cap makes the degraded state visible.
      if (attemptGeneration === generation) scheduleReconnect()
      return
    }
    if (unmounted || attemptGeneration !== generation) return

    const { port, token } = connection
    // Browsers cannot set headers on WebSocket handshakes, so the launch
    // token travels as a subprotocol; the backend selects EVENTS_PROTOCOL.
    const ws = deps.createSocket(`ws://127.0.0.1:${port}/events`, [
      EVENTS_PROTOCOL,
      `${TOKEN_PROTOCOL_PREFIX}${token}`,
    ])
    socket = ws

    ws.onopen = () => {
      if (attemptGeneration !== generation) return
      attempts = 0
      setEventStreamDegraded(false)
    }

    ws.onmessage = (msg) => {
      try {
        const event: BackendEvent = JSON.parse(msg.data)
        deps.dispatch(event)
      } catch {
        // Ignore malformed messages.
      }
    }

    ws.onerror = () => {
      ws.close()
    }

    ws.onclose = () => {
      if (attemptGeneration !== generation) return
      socket = null
      scheduleReconnect()
    }
  }

  // A restart means the old token and port are stale: reset the budget and reconnect now.
  function onBackendRestarted() {
    if (unmounted) return
    attempts = 0
    void connect()
  }

  // listen() rejects outside the Tauri shell; live updates then rely on the initial connect only.
  const restartedUnlisten = deps.listen(BACKEND_RESTARTED_EVENT, onBackendRestarted).catch(() => () => {})

  void connect()

  return () => {
    unmounted = true
    generation++
    clearReconnectTimer()
    closeSocket()
    restartedUnlisten.then((unlisten) => unlisten()).catch(() => {})
  }
}

const tauriBackendEventStreamDeps: BackendEventStreamDeps = {
  invoke: (command) => invoke<BackendConnection>(command),
  listen: (event, handler) => listen(event, handler),
  createSocket: (url, protocols) => new WebSocket(url, protocols),
  dispatch,
}

export function useBackendEvents() {
  useEffect(() => startBackendEventStream(tauriBackendEventStreamDeps), [])
}
