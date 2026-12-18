import { api } from './index'
import type { Profile } from '../types'

export const profilerApi = {
  /** Run auto-profiling on a dataset and persist the result. */
  profile(datasetId: string): Promise<Profile> {
    return api('POST', `/profile/${datasetId}`)
  },
}
