import { useCallback, useEffect, useState } from 'react'

export type ChecklistStep = 'profile' | 'step' | 'run' | 'february' | 'drift' | 'headless'

export const CHECKLIST: ReadonlyArray<{ id: ChecklistStep; title: string; hint: string }> = [
  { id: 'profile', title: 'Profile the input', hint: 'Open the Profile tab to see the problems: invalid emails, region codes, "USD" amounts.' },
  { id: 'step', title: 'Step through the workflow', hint: 'Click any step to see its preview on the data as it arrives there.' },
  { id: 'run', title: 'Run it', hint: 'Press Run (Ctrl+Enter). The first successful run captures the baseline.' },
  { id: 'february', title: "Run next month's file", hint: 'Set the input to orders-2025-02 and the prices to price-list-2025-02, then run again.' },
  { id: 'drift', title: 'Review what changed', hint: 'Open Runs: renamed columns matched by alias, a new coupon column, a new region.' },
  { id: 'headless', title: 'Schedule it', hint: 'In Recipe, export the recipe and copy the headless command.' },
]

const storageKey = (projectId: string) => `sample-checklist:${projectId}`

interface Stored {
  done: ChecklistStep[]
  dismissed: boolean
}

function read(projectId: string): Stored {
  try {
    const parsed = JSON.parse(localStorage.getItem(storageKey(projectId)) ?? '') as Stored
    return { done: Array.isArray(parsed.done) ? parsed.done : [], dismissed: Boolean(parsed.dismissed) }
  } catch {
    return { done: [], dismissed: false }
  }
}

/** Progress through the sample walkthrough, kept per project. */
export function useSampleChecklist(projectId: string | undefined, active: boolean) {
  const [state, setState] = useState<Stored>(() => (projectId ? read(projectId) : { done: [], dismissed: false }))

  useEffect(() => {
    if (projectId) setState(read(projectId))
  }, [projectId])

  const write = useCallback((next: Stored) => {
    if (!projectId) return
    try { localStorage.setItem(storageKey(projectId), JSON.stringify(next)) } catch { /* ignore */ }
  }, [projectId])

  const mark = useCallback((step: ChecklistStep) => {
    if (!active) return
    setState((current) => {
      if (current.done.includes(step)) return current
      const next = { ...current, done: [...current.done, step] }
      write(next)
      return next
    })
  }, [active, write])

  const setDismissed = useCallback((dismissed: boolean) => {
    setState((current) => {
      const next = { ...current, dismissed }
      write(next)
      return next
    })
  }, [write])

  return { done: state.done, dismissed: state.dismissed, visible: active && !state.dismissed, mark, setDismissed }
}
