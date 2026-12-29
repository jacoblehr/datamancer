import { useCallback, useEffect, useId, useRef, useState } from 'react'
import { open as openDialog, save as saveDialog } from '@tauri-apps/plugin-dialog'
import { FolderOpen, Loader2, Play } from 'lucide-react'
import { workflowApi } from '../../api/workflow'
import { ErrorText } from '../../components/ErrorText'
import { useToast } from '../../components/ToastProvider'
import { onBackendEvent } from '../../hooks/useBackendEvents'
import { AutomationActivity, ARIA_DISABLED } from './AutomationActivity'
import { InboxReview } from './InboxReview'
import type { Automation, AutomationJob, AutomationSettings, InboxApproval, Workflow } from '../../types'
import { errorDetails, errorMessage } from '../../lib/errors'

interface Props {
  workflow: Workflow
  /** Called after automated runs, so the run list can refresh. */
  onRan?: () => void
}

const DEFAULT_PATTERN = '*.{csv,tsv,xlsx,xls,json,parquet}'

function draftFrom(a: Automation | null): AutomationSettings {
  return {
    enabled: a?.enabled ?? true,
    folder: a?.folder ?? '',
    pattern: a?.pattern || DEFAULT_PATTERN,
    outputPath: a?.outputPath ?? '',
    failOnDrift: a?.failOnDrift ?? true,
  }
}

/**
 * Watched folder: new files that land in a folder run through the workflow by
 * themselves while the app is open. Output can be written to a dated file.
 */
export function AutomationPanel({ workflow, onRan }: Props) {
  const driftNoteId = useId()
  const toast = useToast()
  const [automation, setAutomation] = useState<Automation | null>(null)
  const [draft, setDraft] = useState<AutomationSettings>(() => draftFrom(null))
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState<'save' | 'remove' | 'run' | 'retry' | null>(null)
  const statusRequest = useRef(0)
  const hasLoadedStatus = useRef(false)
  // Until a read succeeds the form holds defaults, not the saved settings.
  const [settingsLoaded, setSettingsLoaded] = useState(false)
  // raw is the request failure behind the message, kept for "Copy details".
  const [statusError, setStatusError] = useState<{ message: string; raw?: string } | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [reviewJob, setReviewJob] = useState<AutomationJob | null>(null)

  const resetSettings = useCallback((status: Automation | null) => {
    ++statusRequest.current // disregard reads started before the save or remove
    hasLoadedStatus.current = true
    setSettingsLoaded(true)
    setAutomation(status)
    setStatusError(status?.statusError ? { message: status.statusError } : null)
    setDraft(draftFrom(status))
  }, [])

  // Keep the last readable settings on failure, but never present them as
  // current. The first successful read fills the form, which is read-only until
  // then so that saving cannot replace settings nobody has seen.
  const refreshStatus = useCallback(async () => {
    const request = ++statusRequest.current
    try {
      const status = await workflowApi.getAutomation(workflow.id)
      if (request !== statusRequest.current) return
      if (!hasLoadedStatus.current) setDraft(draftFrom(status))
      hasLoadedStatus.current = true
      setSettingsLoaded(true)
      // A partial status keeps the last count and jobs it could not reread.
      setAutomation((last) => status?.statusError
        ? { ...status, pending: last?.pending, jobs: status.jobs ?? last?.jobs }
        : status)
      setStatusError(status?.statusError ? { message: status.statusError } : null)
    } catch (err) {
      if (request === statusRequest.current) {
        setStatusError({ message: 'Couldn’t reach Datamancer. Trying again automatically.', raw: errorDetails(err) })
      }
    } finally {
      if (request === statusRequest.current) setLoading(false)
    }
  }, [workflow.id])

  useEffect(() => {
    void refreshStatus()
    // Paused inboxes can be checked manually. Keep polling even after an
    // initial read failure, when we do not yet know whether the inbox exists.
    const timer = window.setInterval(() => void refreshStatus(), 12_000)
    // statusRequest is a counter, not a ref to a DOM node.
    /* oxlint-disable react-hooks/exhaustive-deps */
    return () => {
      ++statusRequest.current
      window.clearInterval(timer)
    }
    /* oxlint-enable react-hooks/exhaustive-deps */
  }, [refreshStatus])

  useEffect(() => {
    if (loading) return
    return onBackendEvent('automation.run', (event) => {
      const payload = event.payload as { workflowId?: string }
      if (payload.workflowId !== workflow.id) return
      void refreshStatus()
      onRan?.()
    })
  }, [loading, workflow.id, onRan, refreshStatus])

  const update = (patch: Partial<AutomationSettings>) => setDraft((d) => ({ ...d, ...patch }))

  async function chooseFolder() {
    const selected = await openDialog({ directory: true, multiple: false, defaultPath: draft.folder || undefined })
    if (typeof selected === 'string') update({ folder: selected })
  }

  async function chooseOutput() {
    const path = await saveDialog({
      defaultPath: draft.outputPath || `${workflow.name.toLowerCase().replace(/[^a-z0-9]+/g, '-')}-{input}.csv`,
      filters: [{ name: 'Output', extensions: ['csv', 'xlsx', 'parquet'] }],
    })
    if (path) update({ outputPath: path })
  }

  async function save(runExisting = false) {
    setBusy('save')
    setError(null)
    try {
      const saved = await workflowApi.saveAutomation(workflow.id, { ...draft, runExisting })
      resetSettings(saved)
      toast.success(saved.enabled ? 'Watching the folder' : 'Automation paused')
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(null)
    }
  }

  async function remove() {
    setBusy('remove')
    setError(null)
    try {
      await workflowApi.deleteAutomation(workflow.id)
      resetSettings(null)
      toast.success('Automation removed')
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setBusy(null)
    }
  }

  async function runNow() {
    setBusy('run')
    try {
      await workflowApi.runAutomationNow(workflow.id)
      void refreshStatus()
      toast.success('Inbox check queued — see Recent activity for results')
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setBusy(null)
    }
  }

  async function retry(id: string, approval?: InboxApproval) {
    setBusy('retry')
    try {
      await workflowApi.retryAutomationJob(workflow.id, id, approval)
      void refreshStatus()
      toast.success('Inbox retry queued — see Recent activity for results')
    } catch (err) {
      if (approval) throw err // Display approval errors in the review dialog.
      toast.error(errorMessage(err))
    } finally {
      setBusy(null)
    }
  }

  // A status that was read before is stale; one never read is unavailable.
  const stale = statusError !== null && automation?.pending !== undefined
  // A background poll can set this while a button has focus, so those buttons
  // use aria-disabled: a disabled button would drop the focus.
  const actionsBlocked = busy !== null || statusError !== null

  if (loading) return <p role="status" className="p-3 text-xs text-gray-400">Loading automation settings…</p>

  return (
    <div className="space-y-4 p-3 text-xs">
      <p className="text-gray-300">Run this workflow on new files that arrive in a folder, with the same column matching and drift checks as a manual run.</p>
      <p className="text-gray-400">A missing column stops a run only if a step or rule uses it. Other missing columns are listed with the run.</p>
      <details className="text-gray-400">
        <summary className="cursor-pointer select-none hover:text-gray-200">Keep watching when the app is closed</summary>
        <p className="mt-1">Close the app and start the <code className="font-mono">datamancer-backend automate</code> worker with the same data directory.</p>
      </details>

      {statusError && <p className="text-warning" role="alert">
        Inbox status {stale ? 'is stale' : 'is unavailable'}.{' '}
        {statusError.raw === undefined ? statusError.message : <ErrorText raw={statusError.raw} message={statusError.message} />}
      </p>}
      {automation && (
        <div className="flex items-center gap-2 rounded-md border border-surface-border bg-surface/50 px-2 py-1.5">
          <span className={automation.enabled && !statusError ? 'h-2 w-2 rounded-full bg-success' : 'h-2 w-2 rounded-full bg-gray-500'} aria-hidden />
          <span className="min-w-0 flex-1 text-gray-300">
            {stale ? 'Last known: ' : ''}{automation.enabled ? 'Watching for new files' : 'Paused'}
            {!statusError && !!automation.pending && <span className="text-warning"> · {automation.pending} file(s) waiting</span>}
          </span>
          <button type="button" className={`btn-ghost px-2 py-0.5 text-xs ${ARIA_DISABLED}`} aria-disabled={actionsBlocked}
            onClick={() => { if (!actionsBlocked) void runNow() }}>
            {busy === 'run' ? <Loader2 size={12} className="animate-spin" aria-hidden /> : <Play size={12} aria-hidden />} Run now
          </button>
        </div>
      )}

      <fieldset className="min-w-0 space-y-4" disabled={!settingsLoaded}>
        <section className="space-y-2" aria-labelledby="automation-folder">
          <h3 id="automation-folder" className="section-label">Inbox folder</h3>
          <div className="flex gap-1.5">
            <input className="field-input-mono min-w-0 flex-1" value={draft.folder} placeholder="/path/to/inbox"
              aria-label="Inbox folder" onChange={(e) => update({ folder: e.target.value })} />
            <button type="button" className="btn-ghost flex-none border border-surface-border px-2 text-xs" onClick={() => void chooseFolder()} aria-label="Choose inbox folder">
              <FolderOpen size={12} aria-hidden /> Choose…
            </button>
          </div>
          <label className="block space-y-1">
            <span className="field-label">Files to pick up</span>
            <input className="field-input-mono" aria-label="Files to pick up" aria-describedby="automation-pattern-help" value={draft.pattern} onChange={(e) => update({ pattern: e.target.value })} />
          </label>
          <p id="automation-pattern-help" className="text-gray-400">A file pattern, e.g. <code className="font-mono">{'incoming-*.{csv,json,parquet}'}</code>. Files already in the folder are skipped.</p>
        </section>

        <section className="space-y-2" aria-labelledby="automation-output">
          <h3 id="automation-output" className="section-label">Output</h3>
          <div className="flex gap-1.5">
            <input className="field-input-mono min-w-0 flex-1" value={draft.outputPath} placeholder="Keep in Datamancer only"
              aria-label="Output file" onChange={(e) => update({ outputPath: e.target.value })} />
            <button type="button" className="btn-ghost flex-none border border-surface-border px-2 text-xs" onClick={() => void chooseOutput()} aria-label="Choose output file">
              Choose…
            </button>
          </div>
          <span className="block text-gray-400">Placeholders: {'{yyyy-mm}'}, {'{yyyy-mm-dd}'}, {'{yyyy}'}, {'{mm}'}, {'{dd}'}, {'{input}'} (the file's name)</span>
          <label className="flex items-start gap-2 text-gray-300">
            <input type="checkbox" className="mt-0.5" checked={draft.failOnDrift} aria-describedby={driftNoteId} onChange={(e) => update({ failOnDrift: e.target.checked })} />
            <span>Don't write output when an input drifts</span>
          </label>
          <p id={driftNoteId} className="pl-5 text-gray-400">A column that goes missing since the last run counts as drift, even if no step uses it, unless its drift checks ignore it.</p>
        </section>
      </fieldset>

      {/* Pausing is a setting of a saved automation; a new one starts watching. */}
      {automation && (
        <label className="flex items-start gap-2 text-gray-300">
          <input type="checkbox" className="mt-0.5" checked={!draft.enabled} onChange={(e) => update({ enabled: !e.target.checked })} />
          <span>Paused (keep the settings, don't pick up files)</span>
        </label>
      )}

      {error && <p className="text-danger" role="alert">{error}</p>}
      <div className="flex items-center gap-2">
        {automation && (
          <button type="button" className="btn-ghost px-2 py-1 text-xs hover:text-danger" disabled={busy !== null} onClick={() => void remove()}>
            {busy === 'remove' ? 'Removing…' : 'Remove'}
          </button>
        )}
        <button type="button" className="btn-primary ml-auto px-3 py-1 text-xs" disabled={busy !== null || !settingsLoaded || !draft.folder.trim()} onClick={() => void save()}>
          {busy === 'save' ? 'Saving…' : automation ? 'Save' : 'Start watching'}
        </button>
      </div>

      {reviewJob && <InboxReview key={reviewJob.event.runId} job={reviewJob} onClose={() => setReviewJob(null)}
        onApprove={(approval) => retry(reviewJob.id, approval)} />}
      <AutomationActivity jobs={automation?.jobs} history={automation?.history} busy={actionsBlocked}
        onJobAction={(job) => {
          if (job.state === 'needs_review' && job.event.runId) setReviewJob(job)
          else void retry(job.id)
        }} />
    </div>
  )
}
