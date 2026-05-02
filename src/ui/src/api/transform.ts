import { api } from './index'
import type { Dataset, DiffResult, TransformSpec } from '../types'

export const transformApi = {
  /**
   * Preview the effect of a transform on the first `previewRows` rows.
   * Does NOT persist any changes.
   */
  preview(
    datasetId: string,
    spec: TransformSpec,
    previewRows = 100,
  ): Promise<DiffResult> {
    return api('POST', '/transform/preview', { datasetId, spec, previewRows })
  },

  /**
   * Apply a transform and persist the result as a new Dataset.
   * Returns the new Dataset (with a new ID).
   */
  commit(datasetId: string, spec: TransformSpec, stepId?: string): Promise<Dataset> {
    return api('POST', '/transform/commit', { datasetId, spec, stepId: stepId ?? '' })
  },

  /**
   * Revert the last commit for (datasetId, stepId) within the 5-minute snapshot window.
   */
  revert(datasetId: string, stepId: string): Promise<Dataset> {
    return api('POST', '/transform/revert', { datasetId, stepId })
  },
}
