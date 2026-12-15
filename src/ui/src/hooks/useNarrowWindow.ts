import { useEffect, useState } from 'react'

/** Below this window width the workspace hides the project sidebar by default. */
const NARROW_QUERY = '(max-width: 1199px)'

function matches(): boolean {
  return typeof window !== 'undefined' && typeof window.matchMedia === 'function' && window.matchMedia(NARROW_QUERY).matches
}

/** True while the window is too narrow for the sidebar and a full workbench. */
export function useNarrowWindow(): boolean {
  const [narrow, setNarrow] = useState(matches)
  useEffect(() => {
    if (typeof window.matchMedia !== 'function') return
    const media = window.matchMedia(NARROW_QUERY)
    const update = () => setNarrow(media.matches)
    update()
    media.addEventListener('change', update)
    return () => media.removeEventListener('change', update)
  }, [])
  return narrow
}
