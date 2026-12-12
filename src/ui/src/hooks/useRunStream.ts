/**
 * useRunStream — subscribes to a run's backend events and exposes a rolling
 * log (progress messages and log lines) plus the rows processed so far.
 *
 * Clears whenever `runId` changes.
 */
import { useEffect, useState } from 'react'
import { onBackendEvent, EventTypes } from './useBackendEvents'

export interface RunStreamState {
  /** Rolling log lines (capped at MAX_LOG_LINES). */
  logs: string[]
  /** Aggregate rows processed so far. */
  rowsProcessed: number
}

export const MAX_LOG_LINES = 200

const EMPTY: RunStreamState = { logs: [], rowsProcessed: 0 }

interface RunEventPayload {
  runId?: string
  rowsProcessed?: number
  message?: string
}

/**
 * Folds one run.progress or run.log.appended payload into the stream state.
 * Events for other runs, and malformed payloads, leave it unchanged.
 */
export function applyRunEvent(state: RunStreamState, runId: string, payload: unknown): RunStreamState {
  if (!payload || typeof payload !== 'object') return state
  const p = payload as RunEventPayload
  if (p.runId && p.runId !== runId) return state
  const message = typeof p.message === 'string' && p.message.length > 0 ? p.message : null
  const rowsProcessed = typeof p.rowsProcessed === 'number' ? p.rowsProcessed : state.rowsProcessed
  if (!message && rowsProcessed === state.rowsProcessed) return state
  return {
    rowsProcessed,
    logs: message ? [...state.logs.slice(-(MAX_LOG_LINES - 1)), message] : state.logs,
  }
}

export function useRunStream(runId: string | null): RunStreamState {
  const [state, setState] = useState<RunStreamState>(EMPTY)

  useEffect(() => {
    setState(EMPTY)
    if (!runId) return
    const apply = (payload: unknown) => setState((prev) => applyRunEvent(prev, runId, payload))
    const unsubs = [
      onBackendEvent(EventTypes.RunProgress, (ev) => apply(ev.payload)),
      onBackendEvent(EventTypes.RunLogAppended, (ev) => apply(ev.payload)),
    ]
    return () => unsubs.forEach((fn) => fn())
  }, [runId])

  return state
}
