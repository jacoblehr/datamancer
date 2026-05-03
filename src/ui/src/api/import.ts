import { api } from './index'
import type { Dataset, DatasetSource, PagedRows, Row } from '../types'

interface UpdateCellResponse {
  dataset: Dataset
  row: Row
}

export const importApi = {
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

  /** Update one cell in the cached dataset snapshot. */
  updateCell(id: string, rowIndex: number, column: string, value: unknown): Promise<UpdateCellResponse> {
    return api('PUT', `/datasets/${id}/rows/${rowIndex}`, { column, value })
  },

  /** Remove a dataset from the backend cache. */
  deleteDataset(id: string): Promise<void> {
    return api('DELETE', `/datasets/${id}`)
  },
}
