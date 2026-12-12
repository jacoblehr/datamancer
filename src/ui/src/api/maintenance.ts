import { api } from './index'

export interface DiskUsage {
  dataDir: string
  snapshotBytes: number
  databaseBytes: number
  freeBytes: number
  lowSpace: boolean
}

export interface GCResult {
  deletedDatasets: number
  deletedFiles: number
  freedBytes: number
}

export interface CleanupPlan {
  token: string
  bytes: number
  items: { datasetId?: string; name: string; bytes: number }[]
}

export const maintenanceApi = {
  diskUsage(): Promise<DiskUsage> {
    return api('GET', '/maintenance/disk')
  },
  previewCleanup(keepRecent: number): Promise<CleanupPlan> {
    return api('POST', '/maintenance/retention', { keepRecent })
  },
  applyCleanup(keepRecent: number, token: string): Promise<GCResult> {
    return api('POST', '/maintenance/retention', { keepRecent, token })
  },
  /** Archive the database and all snapshots to path (outside the data directory). */
  backup(path: string): Promise<{ path: string }> {
    return api('POST', '/maintenance/backup', { path })
  },
}

export function formatBytes(bytes: number): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let value = bytes
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit++
  }
  return `${value < 10 && unit > 0 ? value.toFixed(1) : Math.round(value)} ${units[unit]}`
}
