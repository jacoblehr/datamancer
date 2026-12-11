import { useCallback, useEffect, useState } from 'react'
import { save as saveDialog } from '@tauri-apps/plugin-dialog'
import { AlertTriangle, HardDrive } from 'lucide-react'
import { formatBytes, maintenanceApi, type DiskUsage } from '../api/maintenance'
import { useToast } from './ToastProvider'

/** Data directory size, a low-free-space warning, cleanup and backup. */
export function StorageStatus() {
  const toast = useToast()
  const [usage, setUsage] = useState<DiskUsage | null>(null)
  const [busy, setBusy] = useState(false)

  const refresh = useCallback(async () => {
    try {
      setUsage(await maintenanceApi.diskUsage())
    } catch {
      setUsage(null)
    }
  }, [])

  useEffect(() => {
    void refresh()
    const timer = setInterval(() => { void refresh() }, 60_000)
    return () => clearInterval(timer)
  }, [refresh])

  async function cleanUp() {
    setBusy(true)
    try {
      const result = await maintenanceApi.collectGarbage()
      toast.success(result.freedBytes > 0 ? `Freed ${formatBytes(result.freedBytes)}` : 'Nothing to clean up')
      await refresh()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }

  async function backUp() {
    const path = await saveDialog({ defaultPath: 'refinery-backup.tar.gz', filters: [{ name: 'Backup', extensions: ['gz'] }] })
    if (!path) return
    setBusy(true)
    try {
      await maintenanceApi.backup(path)
      toast.success('Backup written')
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }

  if (!usage) return null
  const used = usage.snapshotBytes + usage.databaseBytes
  return (
    <div className="border-t border-surface-border px-3 py-2 text-2xs text-gray-500" title={usage.dataDir}>
      <div className="flex items-center gap-1.5">
        {usage.lowSpace ? <AlertTriangle size={11} className="text-warning" aria-hidden /> : <HardDrive size={11} aria-hidden />}
        <span className={usage.lowSpace ? 'text-warning' : undefined}>
          {formatBytes(used)} used · {formatBytes(usage.freeBytes)} free{usage.lowSpace ? ' — low disk space' : ''}
        </span>
      </div>
      <div className="mt-1 flex gap-2">
        <button type="button" className="hover:text-gray-300 disabled:opacity-50" disabled={busy} onClick={cleanUp}>Clean up</button>
        <button type="button" className="hover:text-gray-300 disabled:opacity-50" disabled={busy} onClick={backUp}>Back up…</button>
      </div>
    </div>
  )
}
