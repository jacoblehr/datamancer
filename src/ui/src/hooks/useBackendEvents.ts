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
  // Published by the client when a socket opens again after a drop, a failed attempt, or a manual or restart-driven reconnect.
  Reconnected:    'connection.reconnected',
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

// ── Event stream status ───────────────────────────────────────────────────────

/**
 * live: socket open, or no failure yet. stopped: the retry budget is spent and
 * the user must act or wait for a restart. reconnecting: a manual or restart-driven
 * attempt is running from the stopped state.
 */
export type EventStreamStatus = 'live' | 'stopped' | 'reconnecting'

let eventStreamStatus: EventStreamStatus = 'live'
const statusListeners: Set<() => void> = new Set()

function setEventStreamStatus(next: EventStreamStatus) {
  if (eventStreamStatus === next) return
  eventStreamStatus = next
  statusListeners.forEach((listener) => listener())
}

function subscribeEventStreamStatus(listener: () => void): () => void {
  statusListeners.add(listener)
  return () => { statusListeners.delete(listener) }
}

export function getEventStreamStatus(): EventStreamStatus {
  return eventStreamStatus
}

/** Returns the current event stream status and re-renders when it changes. */
export function useEventStreamStatus(): EventStreamStatus {
  return useSyncExternalStore(subscribeEventStreamStatus, getEventStreamStatus, () => 'live')
}

// Reset-and-reconnect for the active stream; null when no stream is running.
let retryActiveStream: (() => void) | null = null

/**
 * Resets the retry budget and reconnects. Only acts from the stopped state, so
 * repeated clicks during an attempt do nothing.
 */
export function retryBackendEventStream() {
  retryActiveStream?.()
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
  // True once any socket has opened; the first open of a session is not a reconnect.
  let hasOpened = false
  // Set by a failure, manual retry, or restart; the next open then announces a reconnect.
  let reconnectSignalPending = false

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
    reconnectSignalPending = true
    if (unmounted || reconnectTimer) return
    if (attempts >= MAX_RECONNECT_ATTEMPTS) {
      // Fail visibly: stop retrying and tell the user live updates are down.
      console.error(`Live backend events stopped after ${MAX_RECONNECT_ATTEMPTS} reconnect attempts; waiting for a backend restart or a manual retry.`)
      setEventStreamStatus('stopped')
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
      // Announce recovery so consumers can refetch state that may have changed while offline.
      if (hasOpened || reconnectSignalPending) {
        deps.dispatch({ type: EventTypes.Reconnected, payload: null, ts: new Date().toISOString() })
      }
      hasOpened = true
      reconnectSignalPending = false
      attempts = 0
      setEventStreamStatus('live')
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
    startAttemptBudget()
  }

  // The user's Reconnect button and restart events both reset the budget. Only the
  // stopped state moves to reconnecting, so a live or in-flight stream is untouched.
  function startAttemptBudget() {
    attempts = 0
    reconnectSignalPending = true
    if (eventStreamStatus === 'stopped') setEventStreamStatus('reconnecting')
    void connect()
  }
  retryActiveStream = () => {
    // Only the stopped state accepts a manual retry; live and in-flight attempts ignore it.
    if (!unmounted && eventStreamStatus === 'stopped') startAttemptBudget()
  }

  // listen() rejects outside the Tauri shell; live updates then rely on the initial connect only.
  const restartedUnlisten = deps.listen(BACKEND_RESTARTED_EVENT, onBackendRestarted).catch(() => () => {})

  void connect()

  return () => {
    unmounted = true
    retryActiveStream = null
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
