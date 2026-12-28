import { useEffect, useState } from 'react'

const KEY = 'workflow-steps-hidden'
/** Below this window width the rail starts hidden, so the data keeps its room. */
const NARROW = '(max-width: 1023px)'

function stored(): boolean | null {
  try {
    const value = localStorage.getItem(KEY)
    return value === null ? null : value === '1'
  } catch {
    return null
  }
}

/**
 * Whether the step rail is hidden: the user's remembered choice, else by window
 * width. A sample walkthrough lives in the rail, so without a choice it starts
 * shown, and stays shown when the walkthrough is dismissed.
 */
export function useStepRail(walkthrough: boolean) {
  const [choice, setChoice] = useState(stored)
  const [narrow, setNarrow] = useState(() => window.matchMedia(NARROW).matches)
  const [revealed, setRevealed] = useState(false)
  if (walkthrough && choice === null && !revealed) setRevealed(true)
  useEffect(() => {
    const query = window.matchMedia(NARROW)
    const follow = () => setNarrow(query.matches)
    query.addEventListener('change', follow)
    return () => query.removeEventListener('change', follow)
  }, [])
  const hidden = !revealed && (choice ?? narrow)
  return {
    hidden,
    toggle: () => {
      try { localStorage.setItem(KEY, hidden ? '0' : '1') } catch { /* preference only */ }
      setRevealed(false)
      setChoice(!hidden)
    },
    /** Shows the rail for something inside it, without changing the remembered choice. */
    reveal: () => setRevealed(true),
  }
}
