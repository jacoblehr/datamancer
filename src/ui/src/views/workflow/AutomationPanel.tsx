import { useCallback, useEffect, useRef, useState } from 'react'
import { open as openDialog, save as saveDialog } from '@tauri-apps/plugin-dialog'
import { FolderOpen, Loader2, Play } from 'lucide-react'
import { workflowApi } from '../../api/workflow'
import { useToast } from '../../components/ToastProvider'
import { onBackendEvent } from '../../hooks/useBackendEvents'
import { AutomationActivity } from './AutomationActivity'
import { InboxReview } from './InboxReview'
import type { Automation, AutomationJob, AutomationSettings, AutomationTrigger, InboxApproval, Workflow } from '../../types'
import { PRESETS, parsePreset, presetCron, type SchedulePreset } from './schedulePresets'
import { errorMessage } from '../../lib/errors'

interface Props {
  workflow: Workflow
  /** Called after automated runs, so the run list can refresh. */
  onRan?: () => void
}

const DEFAULT_PATTERN = '*.{csv,tsv,xlsx,xls,json,parquet}'

function draftFrom(a: Automation | null): AutomationSettings {
  return {
    enabled: a?.enabled ?? true,
    trigger: a?.trigger ?? 'watch',
    folder: a?.folder ?? '',
    pattern: a?.pattern || DEFAULT_PATTERN,
    schedule: a?.schedule || '0 6 * * *',
    outputPath: a?.outputPath ?? '',
    failOnDrift: a?.failOnDrift ?? true,
  }
}

/**
 * Watched folder and schedule: new files that land in a folder run through
 * the workflow by themselves, immediately or at set times, while the app is
 * open. Output can be written to a dated file.
 */
export function AutomationPanel({ workflow, onRan }: Props) {
  const toast = useToast()
  const [automation, setAutomation] = useState<Automation | null>(null)
  const [draft, setDraft] = useState<AutomationSettings>(() => draftFrom(null))
  const [preset, setPreset] = useState<SchedulePreset>('daily')
  const [time, setTime] = useState('06:00')
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState<'save' | 'remove' | 'run' | 'retry' | null>(null)
  const statusRequest = useRef(0)
  const [error, setError] = useState<string | null>(null)
  const [reviewJob, setReviewJob] = useState<AutomationJob | null>(null)

  const applyStatus = useCallback((status: Automation | null) => {
    ++statusRequest.current // disregard reads started before this update
    setAutomation(status)
  }, [])

  const resetSettings = useCallback((a: Automation | null) => {
    applyStatus(a)
    const next = draftFrom(a)
    setDraft(next)
    const parsed = parsePreset(next.schedule)
    setPreset(parsed.preset)
    setTime(parsed.time)
  }, [applyStatus])

  useEffect(() => {
    const request = ++statusRequest.current
    void workflowApi.getAutomation(workflow.id).then((status) => {
      if (request !== statusRequest.current) return
      resetSettings(status)
      setLoading(false)
    }).catch((err: unknown) => {
      if (request !== statusRequest.current) return
      setError(errorMessage(err))
      setLoading(false)
    })
    // statusRequest is a counter shared by every status read, not a DOM ref:
    // bumping its latest value on cleanup is what discards this read.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    return () => { ++statusRequest.current }
  }, [workflow.id, resetSettings])

  // Activity refreshes never rewrite the settings draft. Late responses cannot
  // overwrite a newer refresh or a completed save/remove operation.
  const refreshStatus = useCallback(async () => {
    const request = ++statusRequest.current
    try {
      const status = await workflowApi.getAutomation(workflow.id)
      if (request === statusRequest.current) setAutomation(status)
    } catch {
      // Keep the last known status on a background read failure.
    }
  }, [workflow.id])

  useEffect(() => {
    if (!automation?.enabled) return
    const timer = window.setInterval(() => void refreshStatus(), 12_000)
    return () => window.clearInterval(timer)
  }, [automation?.enabled, refreshStatus])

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
  const schedule = preset === 'custom' ? draft.schedule : presetCron(preset, time)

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
      const saved = await workflowApi.saveAutomation(workflow.id, { ...draft, schedule, runExisting })
      resetSettings(saved)
      toast.success(saved.enabled ? (saved.trigger === 'watch' ? 'Watching the folder' : 'Schedule saved') : 'Automation paused')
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
      const result = await workflowApi.runAutomationNow(workflow.id)
      applyStatus(result.automation)
      onRan?.()
      const failed = (result.events ?? []).filter((e) => e.status !== 'succeeded' && e.status !== 'skipped').length
      if (failed) toast.error(`${failed} automated run(s) did not succeed — see Recent activity`)
      else toast.success(result.events?.some((e) => e.status === 'succeeded') ? 'Ran new files' : 'No new files ready')
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setBusy(null)
    }
  }

  async function retry(id: string, approval?: InboxApproval) {
    setBusy('retry')
    try {
      const job = await workflowApi.retryAutomationJob(workflow.id, id, approval)
      void refreshStatus()
      onRan?.()
      if (job.state === 'succeeded') toast.success(approval ? 'Reviewed inbox job finished' : 'Inbox job finished')
      else toast.error(job.event.message ?? 'Inbox job did not succeed')
    } catch (err) {
      if (approval) throw err // Display approval errors in the review dialog.
      toast.error(errorMessage(err))
    } finally {
      setBusy(null)
    }
  }

  if (loading) return <p role="status" className="p-3 text-xs text-gray-400">Loading automation settings…</p>

  const trigger = (t: AutomationTrigger, label: string, hint: string) => (
    <label className="flex flex-1 cursor-pointer items-start gap-2 rounded-md border border-surface-border p-2 has-[:checked]:border-brand/60 has-[:checked]:bg-brand/5">
      <input type="radio" name="trigger" className="mt-0.5" checked={draft.trigger === t} onChange={() => update({ trigger: t })} />
      <span>
        <span className="block text-gray-200">{label}</span>
        <span className="block text-gray-400">{hint}</span>
      </span>
    </label>
  )

  return (
    <div className="space-y-4 p-3 text-xs">
      <p className="text-gray-400">
        Run this workflow on matching files as they arrive or on a schedule. Automated runs use the same column
        matching and drift checks as manual runs. To keep automations running without the app, close it and start
        the <code className="font-mono">refinery-backend automate</code> worker with the same data directory.
      </p>

      {automation && (
        <div className="flex items-center gap-2 rounded-md border border-surface-border bg-surface/50 px-2 py-1.5">
          <span className={automation.enabled ? 'h-2 w-2 rounded-full bg-success' : 'h-2 w-2 rounded-full bg-gray-500'} aria-hidden />
          <span className="min-w-0 flex-1 text-gray-300">
            {!automation.enabled ? 'Paused'
              : automation.trigger === 'watch' ? 'Watching for new files'
              : automation.nextRun ? `Next check ${new Date(automation.nextRun).toLocaleString()}` : 'Scheduled'}
            {automation.pending > 0 && <span className="text-warning"> · {automation.pending} file(s) waiting</span>}
          </span>
          <button type="button" className="btn-ghost px-2 py-0.5 text-xs" onClick={() => void runNow()} disabled={busy !== null}>
            {busy === 'run' ? <Loader2 size={12} className="animate-spin" aria-hidden /> : <Play size={12} aria-hidden />} Run now
          </button>
        </div>
      )}

      <section className="space-y-2" aria-labelledby="automation-folder">
        <h3 id="automation-folder" className="text-xs font-semibold uppercase tracking-wider text-gray-400">Inbox folder</h3>
        <div className="flex gap-1.5">
          <input className="field-input-mono min-w-0 flex-1" value={draft.folder} placeholder="/path/to/inbox"
            aria-label="Inbox folder" onChange={(e) => update({ folder: e.target.value })} />
          <button type="button" className="btn-ghost flex-none border border-surface-border px-2 text-xs" onClick={() => void chooseFolder()} aria-label="Choose inbox folder">
            <FolderOpen size={12} aria-hidden /> Choose…
          </button>
        </div>
        <label className="block space-y-1">
          <span className="text-gray-300">Files to pick up</span>
          <input className="field-input-mono" aria-label="Files to pick up" aria-describedby="automation-pattern-help" value={draft.pattern} onChange={(e) => update({ pattern: e.target.value })} />
        </label>
        <p id="automation-pattern-help" className="text-gray-400">A file pattern, e.g. <code className="font-mono">{'incoming-*.{csv,json,parquet}'}</code>. Files already in the folder are skipped.</p>
      </section>

      <section className="space-y-2" aria-labelledby="automation-when">
        <h3 id="automation-when" className="text-xs font-semibold uppercase tracking-wider text-gray-400">When</h3>
        <div className="flex gap-2">
          {trigger('watch', 'When a file arrives', 'Runs within seconds')}
          {trigger('schedule', 'On a schedule', 'Checks the folder at set times')}
        </div>
        {draft.trigger === 'schedule' && (
          <div className="flex flex-wrap items-center gap-1.5">
            <select className="field-input w-auto" value={preset} aria-label="Schedule" onChange={(e) => setPreset(e.target.value as SchedulePreset)}>
              {PRESETS.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
            </select>
            {preset === 'custom' ? (
              <input className="field-input-mono w-36" value={draft.schedule} aria-label="Cron expression"
                placeholder="m h dom mon dow" onChange={(e) => update({ schedule: e.target.value })} />
            ) : preset === 'hourly' ? (
              <label className="flex items-center gap-1 text-gray-300">at minute
                <input type="number" min={0} max={59} className="field-input-mono w-14" value={Number(time.split(':')[1])}
                  onChange={(e) => setTime(`06:${String(Math.min(59, Math.max(0, Number(e.target.value) || 0))).padStart(2, '0')}`)} />
              </label>
            ) : (
              <label className="flex items-center gap-1 text-gray-300">at
                <input type="time" aria-label="Scheduled time" className="field-input-mono w-24" value={time} onChange={(e) => setTime(e.target.value)} />
              </label>
            )}
            <code className="font-mono text-gray-400">{schedule}</code>
          </div>
        )}
      </section>

      <section className="space-y-2" aria-labelledby="automation-output">
        <h3 id="automation-output" className="text-xs font-semibold uppercase tracking-wider text-gray-400">Output</h3>
        <div className="flex gap-1.5">
          <input className="field-input-mono min-w-0 flex-1" value={draft.outputPath} placeholder="Keep in Refinery only"
            aria-label="Output file" onChange={(e) => update({ outputPath: e.target.value })} />
          <button type="button" className="btn-ghost flex-none border border-surface-border px-2 text-xs" onClick={() => void chooseOutput()} aria-label="Choose output file">
            Choose…
          </button>
        </div>
        <span className="block text-gray-400">Placeholders: {'{yyyy-mm}'}, {'{yyyy-mm-dd}'}, {'{input}'} (the file's name)…</span>
        <label className="flex items-start gap-2 text-gray-300">
          <input type="checkbox" className="mt-0.5" checked={draft.failOnDrift} onChange={(e) => update({ failOnDrift: e.target.checked })} />
          <span>Don't write output when an input drifts</span>
        </label>
        <label className="flex items-start gap-2 text-gray-300">
          <input type="checkbox" className="mt-0.5" checked={draft.enabled} onChange={(e) => update({ enabled: e.target.checked })} />
          <span>Enabled</span>
        </label>
      </section>

      {error && <p className="text-danger" role="alert">{error}</p>}
      <div className="flex items-center gap-2">
        {automation && (
          <button type="button" className="btn-ghost px-2 py-1 text-xs hover:text-danger" disabled={busy !== null} onClick={() => void remove()}>
            {busy === 'remove' ? 'Removing…' : 'Remove'}
          </button>
        )}
        <button type="button" className="btn-primary ml-auto px-3 py-1 text-xs" disabled={busy !== null || !draft.folder.trim()} onClick={() => void save()}>
          {busy === 'save' ? 'Saving…' : automation ? 'Save' : draft.trigger === 'watch' ? 'Start watching' : 'Save schedule'}
        </button>
      </div>

      {reviewJob && <InboxReview key={reviewJob.event.runId} job={reviewJob} onClose={() => setReviewJob(null)}
        onApprove={(approval) => retry(reviewJob.id, approval)} />}
      <AutomationActivity jobs={automation?.jobs} history={automation?.history} busy={busy !== null}
        onJobAction={(job) => {
          if (job.state === 'needs_review' && job.event.runId) setReviewJob(job)
          else void retry(job.id)
        }} />
    </div>
  )
}
