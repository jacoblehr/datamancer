import { create } from 'zustand'
import { workflowApi } from '../api/workflow'
import type { Run } from '../types'

interface RunState {
  runs: Record<string, Run>
  activeRunId: string | null
  isPolling: boolean

  setRun: (run: Run) => void
  startRun: (workflowId: string, inputFiles: Record<string, string>) => Promise<Run>
  /** Poll run status until terminal state or timeout. */
  pollUntilDone: (
    runId: string,
    onUpdate?: (run: Run) => void,
    timeoutMs?: number,
  ) => Promise<Run>
}

const TERMINAL: Run['status'][] = ['succeeded', 'failed', 'cancelled']
const POLL_INTERVAL = 1000

export const useRunStore = create<RunState>((set, get) => ({
  runs: {},
  activeRunId: null,
  isPolling: false,

  setRun: (run) =>
    set((s) => ({ runs: { ...s.runs, [run.id]: run } })),

  startRun: async (workflowId, inputFiles) => {
    const run = await workflowApi.run(workflowId, inputFiles)
    set((s) => ({
      runs: { ...s.runs, [run.id]: run },
      activeRunId: run.id,
    }))
    return run
  },

  pollUntilDone: async (runId, onUpdate, timeoutMs = 120_000) => {
    set({ isPolling: true })
    const deadline = Date.now() + timeoutMs
    try {
      let run = get().runs[runId]
      while (!TERMINAL.includes(run?.status)) {
        if (Date.now() > deadline) throw new Error('run timed out')
        await delay(POLL_INTERVAL)
        run = await workflowApi.getRun(runId)
        get().setRun(run)
        onUpdate?.(run)
      }
      return run
    } finally {
      set({ isPolling: false })
    }
  },
}))

function delay(ms: number) {
  return new Promise((resolve) => setTimeout(resolve, ms))
}
