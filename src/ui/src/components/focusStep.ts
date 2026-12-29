/** Frames to wait for a new step's row, about two seconds: a new workflow tab has to load first. */
const FOCUS_FRAMES = 120

/** Puts focus on a step's row once it is on screen, e.g. the step a fix just added. */
export function focusStepWhenShown(stepId: string, frames = FOCUS_FRAMES) {
  requestAnimationFrame(() => {
    const row = document.querySelector<HTMLElement>(`[data-step-row="${stepId}"]`)
    if (row) row.focus()
    else if (frames > 0) focusStepWhenShown(stepId, frames - 1)
  })
}

/**
 * Focuses an element once it can take focus: it may still be remounting, or
 * transitioning out of a hidden state. Gives up after about half a second.
 */
export function focusWhenShown(find: () => HTMLElement | null | undefined, frames = 30) {
  requestAnimationFrame(() => {
    const element = find()
    element?.focus()
    if ((!element || document.activeElement !== element) && frames > 0) focusWhenShown(find, frames - 1)
  })
}
