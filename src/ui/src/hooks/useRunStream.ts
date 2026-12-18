/**
 * useRunStream — subscribes to a run's backend events and exposes its rolling
 * log of progress messages and log lines. Clears whenever `runId` changes.
 */
import { useEffect, useState } from 'react'
import { onBackendEvent, EventTypes } from './useBackendEvents'

export const MAX_LOG_LINES = 200

const EMPTY: string[] = []

/**
 * Folds one run.progress or run.log.appended payload into the log. Events for
 * other runs, and payloads without a message, leave it unchanged.
 */
export function applyRunEvent(logs: string[], runId: string, payload: unknown): string[] {
  if (!payload || typeof payload !== 'object') return logs
  const { runId: eventRun, message } = payload as { runId?: unknown; message?: unknown }
  if (eventRun && eventRun !== runId) return logs
  if (typeof message !== 'string' || message.length === 0) return logs
  return [...logs.slice(-(MAX_LOG_LINES - 1)), message]
}

export function useRunStream(runId: string | null): string[] {
  const [logs, setLogs] = useState<string[]>(EMPTY)

  useEffect(() => {
    setLogs(EMPTY)
    if (!runId) return
    const apply = (payload: unknown) => setLogs((prev) => applyRunEvent(prev, runId, payload))
    const unsubs = [
      onBackendEvent(EventTypes.RunProgress, (ev) => apply(ev.payload)),
      onBackendEvent(EventTypes.RunLogAppended, (ev) => apply(ev.payload)),
    ]
    return () => unsubs.forEach((fn) => fn())
  }, [runId])

  return logs
}
