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

/** Whether the step rail is hidden: the user's remembered choice, else by window width. */
export function useStepRail() {
  const [hidden, setHidden] = useState(() => stored() ?? window.matchMedia(NARROW).matches)
  useEffect(() => {
    const query = window.matchMedia(NARROW)
    const follow = () => { if (stored() === null) setHidden(query.matches) }
    query.addEventListener('change', follow)
    return () => query.removeEventListener('change', follow)
  }, [])
  return {
    hidden,
    toggle: () => {
      try { localStorage.setItem(KEY, hidden ? '0' : '1') } catch { /* preference only */ }
      setHidden(!hidden)
    },
    /** Shows the rail for something inside it, without changing the remembered choice. */
    reveal: () => setHidden(false),
  }
}
