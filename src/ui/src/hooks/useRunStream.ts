/**
 * useRunStream — subscribes to backend run events via the global event bus
 * and exposes per-step activity + a rolling log for live run visualisation.
 *
 * Automatically clears when `runId` changes to null.
 */
import { useEffect, useRef, useState } from 'react'
import { onBackendEvent, EventTypes } from './useBackendEvents'

export interface StepActivity {
  stepId: string
  status: 'pending' | 'running' | 'done' | 'failed'
  rowsProcessed?: number
  durationMs?: number
}

export interface RunStreamState {
  /** Per-step activity map from stepId → activity. */
  stepActivity: Record<string, StepActivity>
  /** Currently active step id (running). */
  activeStepId: string | null
  /** Rolling log lines (capped at 200). */
  logs: string[]
  /** Aggregate rows processed so far. */
  rowsProcessed: number
}

const EMPTY: RunStreamState = {
  stepActivity: {},
  activeStepId: null,
  logs: [],
  rowsProcessed: 0,
}

interface NodeStatePayload {
  runId?: string
  nodeId?: string
  state?: string
  stepId?: string
  rowsProcessed?: number
  durationMs?: number
}

interface ProgressPayload {
  runId?: string
  stepId?: string
  rowsProcessed?: number
  phase?: string
  message?: string
}

interface LogPayload {
  runId?: string
  line?: string
  message?: string
}

export function getRunLogLine(payload: unknown): string | null {
  if (!payload || typeof payload !== 'object') return null

  const log = payload as LogPayload
  if (typeof log.line === 'string' && log.line.length > 0) return log.line
  if (typeof log.message === 'string' && log.message.length > 0) return log.message
  return null
}

export function useRunStream(runId: string | null): RunStreamState {
  const [state, setState] = useState<RunStreamState>(EMPTY)
  const stateRef = useRef<RunStreamState>(EMPTY)

  function patch(updater: (prev: RunStreamState) => RunStreamState) {
    setState((prev) => {
      const next = updater(prev)
      stateRef.current = next
      return next
    })
  }

  useEffect(() => {
    if (!runId) {
      setState(EMPTY)
      stateRef.current = EMPTY
      return
    }

    // Reset on new run.
    setState(EMPTY)
    stateRef.current = EMPTY

    const unsubs = [
      onBackendEvent(EventTypes.NodeStateChanged, (ev) => {
        const p = ev.payload as NodeStatePayload
        if (p.runId && p.runId !== runId) return
        if (!p.stepId) return
        patch((prev) => {
          const status: StepActivity['status'] =
            p.state === 'running' ? 'running'
            : p.state === 'done' ? 'done'
            : p.state === 'failed' ? 'failed'
            : 'pending'
          return {
            ...prev,
            activeStepId: status === 'running' ? p.stepId! : prev.activeStepId,
            stepActivity: {
              ...prev.stepActivity,
              [p.stepId!]: {
                stepId: p.stepId!,
                status,
                rowsProcessed: p.rowsProcessed,
                durationMs: p.durationMs,
              },
            },
          }
        })
      }),

      onBackendEvent(EventTypes.RunProgress, (ev) => {
        const p = ev.payload as ProgressPayload
        if (p.runId && p.runId !== runId) return
        patch((prev) => ({
          ...prev,
          rowsProcessed: p.rowsProcessed ?? prev.rowsProcessed,
          activeStepId: p.stepId ?? prev.activeStepId,
          logs: p.message
            ? [...prev.logs.slice(-199), p.message]
            : prev.logs,
        }))
      }),

      onBackendEvent(EventTypes.RunLogAppended, (ev) => {
        const p = ev.payload as LogPayload
        if (p.runId && p.runId !== runId) return
        const line = getRunLogLine(p)
        if (!line) return
        patch((prev) => ({
          ...prev,
          logs: [...prev.logs.slice(-199), line],
        }))
      }),

      onBackendEvent(EventTypes.RunCompleted, (ev) => {
        const p = ev.payload as ProgressPayload
        if (p.runId && p.runId !== runId) return
        patch((prev) => ({ ...prev, activeStepId: null }))
      }),

      onBackendEvent(EventTypes.RunFailed, (ev) => {
        const p = ev.payload as ProgressPayload
        if (p.runId && p.runId !== runId) return
        patch((prev) => ({ ...prev, activeStepId: null }))
      }),
    ]

    return () => unsubs.forEach((fn) => fn())
  }, [runId])

  return state
}
