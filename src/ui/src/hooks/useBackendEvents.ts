/**
 * useBackendEvents — connects to the Go backend's WebSocket event stream and
 * dispatches typed events to the Zustand stores.
 *
 * Usage: call once at the app root, e.g. in App.tsx:
 *   useBackendEvents()
 */
import { useEffect, useRef } from 'react'
import { invoke } from '@tauri-apps/api/core'

// ── Event shapes ──────────────────────────────────────────────────────────────

export interface BackendEvent {
  type: string
  payload: unknown
  ts: string
}

// Known event types (mirrors events/hub.go constants).
export const EventTypes = {
  // Per-step activity for saved-step runs (payload carries runId/stepId).
  // Not yet published by the backend; useRunStream is ready for it.
  NodeStateChanged:   'node.state.changed',
  RunStarted:         'run.started',
  RunProgress:        'run.progress',
  RunLogAppended:     'run.log.appended',
  RunFailed:          'run.failed',
  RunCompleted:       'run.completed',
  ArtifactCreated:    'artifact.created',
  WorkflowStale:      'workflow.stale',
  BindingNeedsReview: 'binding.needs_review',
  ProfileUpdated:     'profile.updated',
  ChartUpdated:       'chart.updated',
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

// ── Hook ──────────────────────────────────────────────────────────────────────

const BASE_RECONNECT_DELAY_MS = 1_000
const MAX_RECONNECT_DELAY_MS = 30_000
// Must match events.Protocol and tokenSubprotocolPrefix in the Go backend.
const EVENTS_PROTOCOL = 'refinery.events'
const TOKEN_PROTOCOL_PREFIX = 'refinery.token.'

interface BackendConnection {
  port: number
  token: string
}
const MAX_RECONNECT_ATTEMPTS = 10

export function useBackendEvents() {
  const wsRef = useRef<WebSocket | null>(null)
  const attemptsRef = useRef(0)
  const unmountedRef = useRef(false)
  const reconnectTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  useEffect(() => {
    unmountedRef.current = false

    function clearReconnectTimer() {
      if (reconnectTimerRef.current) {
        clearTimeout(reconnectTimerRef.current)
        reconnectTimerRef.current = null
      }
    }

    async function connect() {
      if (unmountedRef.current) return
      clearReconnectTimer()

      try {
        const { port, token } = await invoke<BackendConnection>('get_backend_connection')
        if (unmountedRef.current) return

        // Browsers cannot set headers on WebSocket handshakes, so the launch
        // token travels as a subprotocol; the backend selects EVENTS_PROTOCOL.
        const ws = new WebSocket(`ws://127.0.0.1:${port}/events`, [
          EVENTS_PROTOCOL,
          `${TOKEN_PROTOCOL_PREFIX}${token}`,
        ])
        wsRef.current = ws

        ws.onopen = () => {
          attemptsRef.current = 0
        }

        ws.onmessage = (msg) => {
          try {
            const event: BackendEvent = JSON.parse(msg.data)
            dispatch(event)
          } catch {
            // Ignore malformed messages.
          }
        }

        ws.onerror = () => {
          ws.close()
        }

        ws.onclose = () => {
          if (wsRef.current === ws) {
            wsRef.current = null
          }
          if (!unmountedRef.current && attemptsRef.current < MAX_RECONNECT_ATTEMPTS) {
            const delay = Math.min(
              BASE_RECONNECT_DELAY_MS * 2 ** attemptsRef.current,
              MAX_RECONNECT_DELAY_MS,
            )
            attemptsRef.current++
            reconnectTimerRef.current = setTimeout(connect, delay)
          }
        }
      } catch {
        // Tauri IPC not available (e.g. browser dev mode) — skip WebSocket.
      }
    }

    connect()

    return () => {
      unmountedRef.current = true
      clearReconnectTimer()
      const ws = wsRef.current
      wsRef.current = null
      ws?.close()
    }
  }, [])
}
