import { api } from './index'
import type { Profile, Row } from '../types'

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
  /** Read-only page of the rows a whitespace observation flags on one column. */
  affectedRows(datasetId: string, column: string, offset: number, limit: number): Promise<AffectedRowsPage> {
    return api('POST', `/datasets/${datasetId}/affected-rows`, { column, offset, limit })
  },
}
