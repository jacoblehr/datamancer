import { api } from './index'
import type { Column, IssueType, Profile, Row } from '../types'

/** The observation kinds the Profile view opens rows for; they match the profile's issue types. */
export type AffectedRowsKind = 'leading_trailing_whitespace' | 'blank_values' | 'duplicate_rows'

/** The after-run list also reports repeated IDs without adding a Profile issue. */
export type RunObservationKind = IssueType | 'repeated_id'

/** One observation of a run. rows counts the output rows it flags. */
export interface RunObservation {
  type: RunObservationKind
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

/** One page of snapshot rows flagged by an observation. Positions are zero-based snapshot rows. */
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
  /** Read-only page of the rows an observation flags. column is used by column kinds only. */
  affectedRows(datasetId: string, kind: RunObservationKind, column: string, offset: number, limit: number): Promise<AffectedRowsPage> {
    return api('POST', `/datasets/${datasetId}/affected-rows`, { kind, column, offset, limit })
  },
}
