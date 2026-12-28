/** Whether the user's last action came from the keyboard rather than a pointer. */
let keyboard = false

if (typeof window !== 'undefined') {
  window.addEventListener('keydown', (e) => { if (e.key === 'Enter' || e.key === ' ') keyboard = true }, true)
  window.addEventListener('pointerdown', () => { keyboard = false }, true)
  // Assistive technology can activate a control with no key or pointer event: the click has no detail.
  window.addEventListener('click', (e) => { if (e.detail === 0) keyboard = true }, true)
}

export function usedKeyboard(): boolean {
  return keyboard
}

/**
 * For controls that receive focus on their own: a key held down from the
 * previous action must not activate them.
 */
export function ignoreRepeatedEnter(e: { key: string; repeat: boolean; preventDefault: () => void }) {
  if (e.repeat && e.key === 'Enter') e.preventDefault()
}
