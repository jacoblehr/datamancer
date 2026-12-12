import { api } from './index'

/** A step the user may add, as the workflow editor saves it. */
export interface StepProposal {
  name: string
  config: Record<string, unknown>
}

export interface FixSuggestion {
  title: string
  explanation: string
  /** Set when the fix is a step to add; otherwise it is advice to act on by hand. */
  step?: StepProposal
  /** The step the proposal belongs before: the one that failed. */
  insertBeforeStepId?: string
}

export interface Diagnosis {
  summary: string
  /** Facts taken from the run, so each claim can be checked. */
  evidence: string[]
  suggestions: FixSuggestion[]
}

export const fixApi = {
  /** Explains a failed run from what it recorded. Reads no cell values; changes nothing. */
  forRun(runId: string): Promise<Diagnosis> {
    return api('GET', `/runs/${runId}/fix`)
  },
}
