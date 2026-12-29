import type { Run } from '../types'

/** Use the last executed step, as the backend does, not today's recipe. */
export function outputIsFindings(run: Run): boolean {
  const steps = run.stepMetrics
  return steps?.[steps.length - 1]?.op === 'compare'
}

export function formatRunOutput(run: Run): string {
  return `${run.metrics.rowsOut.toLocaleString()} ${outputIsFindings(run) ? 'findings written' : 'out'}`
}
