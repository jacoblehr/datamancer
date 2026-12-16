export type ThemePreference = 'dark' | 'light' | 'system'

const KEY = 'datamancer-theme'

export function getThemePreference(): ThemePreference {
  try {
    const stored = localStorage.getItem(KEY)
    return stored === 'light' || stored === 'system' ? stored : 'dark'
  } catch {
    return 'dark'
  }
}

/** The theme a preference resolves to now. Dark unless the user chose otherwise. */
export function resolveTheme(preference: ThemePreference, prefersLight: boolean): 'dark' | 'light' {
  if (preference === 'system') return prefersLight ? 'light' : 'dark'
  return preference
}

let unwatch: (() => void) | null = null

/** Apply a preference to the document (and follow the OS when it is 'system'). */
export function applyTheme(preference: ThemePreference = getThemePreference()) {
  unwatch?.()
  unwatch = null
  const media = typeof window.matchMedia === 'function' ? window.matchMedia('(prefers-color-scheme: light)') : null
  const set = () => {
    const theme = resolveTheme(preference, Boolean(media?.matches))
    if (theme === 'light') document.documentElement.dataset.theme = 'light'
    else delete document.documentElement.dataset.theme
  }
  set()
  if (preference === 'system' && media) {
    media.addEventListener('change', set)
    unwatch = () => media.removeEventListener('change', set)
  }
}

export function setThemePreference(preference: ThemePreference) {
  try { localStorage.setItem(KEY, preference) } catch { /* the choice still applies to this session */ }
  applyTheme(preference)
}
