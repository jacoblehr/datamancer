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
