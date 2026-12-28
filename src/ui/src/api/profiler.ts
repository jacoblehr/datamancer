import { api } from './index'
import type { Profile, Row } from '../types'

/** The observation kinds with a rows view; they match the profile's issue types. */
export type AffectedRowsKind = 'leading_trailing_whitespace' | 'high_null_rate' | 'duplicate_rows'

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
  /** Read-only page of the rows a profile observation flags. column is used by column kinds only. */
  affectedRows(datasetId: string, kind: AffectedRowsKind, column: string, offset: number, limit: number): Promise<AffectedRowsPage> {
    return api('POST', `/datasets/${datasetId}/affected-rows`, { kind, column, offset, limit })
  },
}
