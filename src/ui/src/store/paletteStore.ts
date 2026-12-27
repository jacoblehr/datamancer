import { create } from 'zustand'
import type { TransformOp } from '../types'

/** A command the open view offers in the Ctrl+K palette. */
export interface PaletteCommand {
  id: string
  label: string
  meta: string
  keywords: string
  /** Section heading, e.g. "This workflow". */
  group: string
  kind: 'run' | 'view' | 'column' | 'step'
  /** Listed only once the person types, so a long list doesn't bury the rest. */
  searchOnly?: boolean
  stepTarget?: { op: TransformOp; column: string; selected?: boolean }
  run: () => void | Promise<void>
}

interface PaletteState {
  /** Builds the active view's commands when the palette opens; null when the view offers none. */
  provider: (() => PaletteCommand[]) | null
  setProvider: (provider: (() => PaletteCommand[]) | null) => void
}

export const usePaletteStore = create<PaletteState>((set) => ({
  provider: null,
  setProvider: (provider) => set({ provider }),
}))

/** Whether every word of the query appears in the text ("upper email" finds "Uppercase · email"). */
export function matchesQuery(text: string, query: string): boolean {
  const haystack = text.toLowerCase()
  return query.toLowerCase().split(/\s+/).filter(Boolean).every((word) => haystack.includes(word))
}
