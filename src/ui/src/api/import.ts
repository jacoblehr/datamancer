import { api } from './index'
import type { Dataset, DatasetSource, GridPage, GridQuery, PagedRows } from '../types'

export const importApi = {
  /** Check that a launcher path is a supported regular file before creating a project. */
  validateFile(filePath: string): Promise<void> {
    return api('POST', '/import/validate-file', { filePath })
  },

  /** Import a file from the local filesystem into a Dataset. */
  importFile(filePath: string, projectId?: string): Promise<Dataset> {
    return api('POST', '/import', { filePath, ...(projectId ? { projectId } : {}) })
  },

  /** Import from a structured file/database source. */
  importSource(source: DatasetSource, projectId?: string): Promise<Dataset> {
    return api('POST', '/import', { source, ...(projectId ? { projectId } : {}) })
  },

  /** List tables available in a SQL source (used for auto-detection). */
  listSQLTables(source: Pick<DatasetSource, 'type' | 'filePath' | 'dsn'>): Promise<{ tables: string[] }> {
    return api('POST', '/sql/tables', { source })
  },

  /** Fetch dataset metadata (without rows). */
  getDataset(id: string): Promise<Dataset> {
    return api('GET', `/datasets/${id}`)
  },

  /** Fetch a page of rows from a dataset. */
  getRows(id: string, offset = 0, limit = 100): Promise<PagedRows> {
    return api('GET', `/datasets/${id}/rows?offset=${offset}&limit=${limit}`)
  },

  /** Search, filter and sort the whole dataset; returns one page. */
  queryRows(id: string, query: GridQuery): Promise<GridPage> {
    return api('POST', `/datasets/${id}/query`, query)
  },

  /** Remove a dataset from the backend cache. */
  deleteDataset(id: string): Promise<void> {
    return api('DELETE', `/datasets/${id}`)
  },
}
