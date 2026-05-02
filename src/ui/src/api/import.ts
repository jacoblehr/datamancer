import { api } from './index'
import type { Dataset, PagedRows } from '../types'

export const importApi = {
  /** Import a file from the local filesystem into a Dataset. */
  importFile(filePath: string, projectId?: string): Promise<Dataset> {
    return api('POST', '/import', { filePath, ...(projectId ? { projectId } : {}) })
  },

  /** Fetch dataset metadata (without rows). */
  getDataset(id: string): Promise<Dataset> {
    return api('GET', `/datasets/${id}`)
  },

  /** Fetch a page of rows from a dataset. */
  getRows(id: string, offset = 0, limit = 100): Promise<PagedRows> {
    return api('GET', `/datasets/${id}/rows?offset=${offset}&limit=${limit}`)
  },
}
