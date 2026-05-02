import { api } from './index'
import type { Profile } from '../types'

export const profilerApi = {
  /** Run auto-profiling on a dataset and persist the result. */
  profile(datasetId: string): Promise<Profile> {
    return api('POST', `/profile/${datasetId}`)
  },

  /** Fetch the most recent profile for a dataset. */
  getProfile(datasetId: string): Promise<Profile> {
    return api('GET', `/profile/${datasetId}`)
  },
}
