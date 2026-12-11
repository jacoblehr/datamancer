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

export const maintenanceApi = {
  diskUsage(): Promise<DiskUsage> {
    return api('GET', '/maintenance/disk')
  },
  /** Delete superseded run intermediates and orphaned snapshot files. */
  collectGarbage(): Promise<GCResult> {
    return api('POST', '/maintenance/gc')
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
