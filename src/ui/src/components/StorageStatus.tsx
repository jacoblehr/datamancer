import { useCallback, useEffect, useState } from 'react'
import { save as saveDialog } from '@tauri-apps/plugin-dialog'
import { AlertTriangle, HardDrive } from 'lucide-react'
import { formatBytes, maintenanceApi, type CleanupPlan, type DiskUsage } from '../api/maintenance'
import { useToast } from './ToastProvider'

/** Data directory size, a low-free-space warning, cleanup and backup. */
export function StorageStatus() {
  const toast = useToast()
  const [usage, setUsage] = useState<DiskUsage | null>(null)
  const [busy, setBusy] = useState(false)
  const [keepRecent, setKeepRecent] = useState(2)
  const [plan, setPlan] = useState<CleanupPlan | null>(null)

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

  async function previewCleanup(count: number) {
    setKeepRecent(count)
    setBusy(true)
    try {
      setPlan(await maintenanceApi.previewCleanup(count))
    } catch (e) {
      setPlan(null)
      toast.error(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }

  async function cleanUp() {
    if (!plan) return
    setBusy(true)
    try {
      const result = await maintenanceApi.applyCleanup(keepRecent, plan.token)
      setPlan(null)
      toast.success(result.freedBytes > 0 ? `Freed ${formatBytes(result.freedBytes)}` : 'Nothing to clean up')
      await refresh()
    } catch (e) {
      setPlan(null)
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
        <button type="button" className="hover:text-gray-300 disabled:opacity-50" disabled={busy} onClick={() => void previewCleanup(keepRecent)}>Preview cleanup</button>
        <button type="button" className="hover:text-gray-300 disabled:opacity-50" disabled={busy} onClick={backUp}>Back up…</button>
      </div>
      {plan && (
        <section className="mt-2 space-y-2 text-gray-300" aria-label="Storage cleanup preview">
          <label className="flex items-center gap-2">
            Keep intermediates for
            <select className="field-input w-auto" value={keepRecent} disabled={busy} onChange={(e) => void previewCleanup(Number(e.target.value))}>
              <option value={0}>No runs</option>
              <option value={2}>Last 2 runs</option>
              <option value={10}>Last 10 runs</option>
            </select>
          </label>
          <p>Per workflow. Run inputs and outputs stay; restore deleted intermediates only from an earlier backup.</p>
          <p>{plan.items.length} candidates · {formatBytes(plan.bytes)} reclaimable</p>
          <ul className="max-h-28 overflow-y-auto">
            {plan.items.map((item) => <li key={item.datasetId ?? item.name} title={item.name} className="truncate">{item.name} · {formatBytes(item.bytes)}</li>)}
          </ul>
          <button type="button" className="btn-ghost text-danger" disabled={busy || !plan.items.length} onClick={() => void cleanUp()}>Delete listed items</button>
          <button type="button" className="btn-ghost" disabled={busy} onClick={() => setPlan(null)}>Close</button>
        </section>
      )}
    </div>
  )
}
