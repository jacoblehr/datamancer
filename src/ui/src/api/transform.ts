import { api } from './index'
import type { DiffResult, TransformSpec } from '../types'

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
}
