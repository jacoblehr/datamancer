import { api } from './index'
import type { Column, IssueType, Profile, Row } from '../types'

/** The observation kinds the Profile view opens rows for; they match the profile's issue types. */
export type AffectedRowsKind = 'leading_trailing_whitespace' | 'high_null_rate' | 'duplicate_rows'

/** One observation of a run. rows counts the output rows it flags. */
export interface RunObservation {
  type: IssueType
  /** Absent when the observation is about whole rows. */
  column?: string
  rows: number
  /** Against the previous successful run; absent without one. */
  change?: 'new' | 'more' | 'same' | 'fewer'
}

export interface RunObservations {
  /** False when the output is a comparison's findings rather than data. */
  applicable: boolean
  outputDatasetId?: string
  columns: Column[]
  still: RunObservation[]
  fixed: RunObservation[]
  comparisonFailed?: boolean
}

/** One page of snapshot rows flagged by a profile observation. Positions are zero-based snapshot rows. */
export interface AffectedRowsPage {
  rows: Row[]
  rowIndexes: number[]
  total: number
}

export const profilerApi = {
  /** Run auto-profiling on a dataset and persist the result. */
  profile(datasetId: string): Promise<Profile> {
    return api('POST', `/profile/${datasetId}`)
  },
  /** What is still wrong in a successful run's output. Changes no data or recipe. */
  runObservations(runId: string): Promise<RunObservations> {
    return api('GET', `/runs/${runId}/observations`)
  },
  /** Read-only page of the rows a profile observation flags. column is used by column kinds only. */
  affectedRows(datasetId: string, kind: IssueType, column: string, offset: number, limit: number): Promise<AffectedRowsPage> {
    return api('POST', `/datasets/${datasetId}/affected-rows`, { kind, column, offset, limit })
  },
}
