import { create } from 'zustand'
import { workflowApi } from '../api/workflow'
import type { InputBinding, Run } from '../types'

interface RunState {
  runs: Record<string, Run>
  activeRunId: string | null
  isPolling: boolean

  setRun: (run: Run) => void
  startRun: (workflowId: string, inputFiles: Record<string, string>, binding?: InputBinding, referenceBindings?: Record<string, InputBinding>) => Promise<Run>
  /** Poll run status until terminal state or timeout. */
  pollUntilDone: (
    runId: string,
    onUpdate?: (run: Run) => void,
    timeoutMs?: number,
  ) => Promise<Run>
  pruneRuns: () => void
}

const TERMINAL: Run['status'][] = ['succeeded', 'failed', 'cancelled']
const POLL_INTERVAL = 1000

export const useRunStore = create<RunState>((set, get) => ({
  runs: {},
  activeRunId: null,
  isPolling: false,

  setRun: (run) =>
    set((s) => ({ runs: { ...s.runs, [run.id]: run } })),

  startRun: async (workflowId, inputFiles, binding, referenceBindings) => {
    const validates = (key: string, approval: InputBinding) =>
      approval.status === 'ready' && !approval.problems?.length && approval.contractId === key && inputFiles[key] === approval.datasetId
    const refs = Object.entries(referenceBindings ?? {})
    if ((binding && (!validates(binding.contractId, binding) || Object.keys(inputFiles).length !== refs.length + 1)) ||
      refs.some(([key, approval]) => key === binding?.contractId || !validates(key, approval))) {
      throw new Error('Review the schema mapping for each selected input before running.')
    }
    const run = referenceBindings
      ? await workflowApi.run(workflowId, inputFiles, binding, referenceBindings)
      : await workflowApi.run(workflowId, inputFiles, binding)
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

  pruneRuns: () => {
    set((s) => {
      const FIVE_MIN_MS = 5 * 60 * 1000
      const now = Date.now()
      const entries = Object.values(s.runs)
      // Keep all non-terminal runs + terminal runs finished within 5 min
      const keep = entries.filter(
        (r) => !TERMINAL.includes(r.status) || (r.finishedAt && now - new Date(r.finishedAt).getTime() < FIVE_MIN_MS),
      )
      // Cap at 10 most recent
      const sorted = [...keep].sort(
        (a, b) => new Date(b.finishedAt ?? b.startedAt ?? 0).getTime() - new Date(a.finishedAt ?? a.startedAt ?? 0).getTime(),
      )
      const pruned = sorted.slice(0, 10)
      return { runs: Object.fromEntries(pruned.map((r) => [r.id, r])) }
    })
  },
}))

function delay(ms: number) {
  return new Promise((resolve) => setTimeout(resolve, ms))
}
