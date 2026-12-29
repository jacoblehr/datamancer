import { create } from 'zustand'
import type { Run } from '../types'

/** What the rows view says when a run no longer has its rows. */
export const ROWS_UNAVAILABLE = 'The rows for this run are no longer available. Run again.'

/**
 * The failed run whose affected rows are open. It is kept here because the
 * Runs panel that opens them remounts when the layout changes width.
 */
export const useCheckRowsStore = create<{
  run: Run | null
  /** Runs whose rows could not be read. */
  unavailable: Record<string, true>
  open: (run: Run) => void
  close: () => void
  markUnavailable: (runId: string) => void
}>((set) => ({
  run: null,
  unavailable: {},
  open: (run) => set({ run }),
  close: () => set({ run: null }),
  markUnavailable: (runId) => set((state) => ({ unavailable: { ...state.unavailable, [runId]: true } })),
}))
