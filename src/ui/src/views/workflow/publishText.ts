import type { PublishController } from './usePublishOutput'

export function fileName(path: string): string {
  return path.split(/[\\/]/).pop() || path
}

export function publishTime(value: string): string {
  return new Date(value).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })
}

/** The state in words; publishing is allowed only when the backend says so. */
export function publishStatusText({ state, unreachable, publishing }: PublishController): string {
  if (publishing) return 'Publishing…'
  if (unreachable) return 'Run status unknown. Can’t reach Datamancer.'
  switch (state?.state) {
    case undefined: return 'Checking the latest run…'
    case 'never_run': return 'Not run yet.'
    case 'running': return 'Run in progress'
    case 'rejected': return 'Rejected candidate. Not published.'
    case 'failed': return 'Run failed. Nothing was published.'
    case 'cancelled': return 'Run cancelled. Nothing was published.'
    case 'stale': return `Out of date. Run again. ${state.reason ?? ''}`.trim()
    case 'unavailable': return 'This run’s output is no longer available. Run again.'
    case 'ready': return `Ready to publish · run ${publishTime(state.runStartedAt!)}`
    case 'published': return `Published ${publishTime(state.lastPublished!.time)} to ${fileName(state.lastPublished!.path)}`
    default: return 'Run status unknown'
  }
}

/**
 * What is left of a failure under the given publish state. A new failure (null
 * key) takes that state as its own; any later change of state drops it.
 */
export function keptFailure<T extends { stateKey: string | null }>(failure: T | null, stateKey: string): T | null {
  if (!failure) return null
  if (failure.stateKey === null) return { ...failure, stateKey }
  return failure.stateKey === stateKey ? failure : null
}
