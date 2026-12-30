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

/**
 * After a step is removed its row, and the control that removed it, are gone.
 * Puts focus on the neighbouring step's row, or "Add step" when none is left,
 * unless focus has meanwhile gone somewhere else.
 */
export function focusAfterStepRemoved(removedId: string, neighbourId: string | undefined, frames = FOCUS_FRAMES) {
  requestAnimationFrame(() => {
    if (document.querySelector(`[data-step-row="${removedId}"]`)) {
      if (frames > 0) focusAfterStepRemoved(removedId, neighbourId, frames - 1)
      return
    }
    if (document.activeElement && document.activeElement !== document.body) return
    document.querySelector<HTMLElement>(neighbourId ? `[data-step-row="${neighbourId}"]` : '[data-add-step]')?.focus()
  })
}
