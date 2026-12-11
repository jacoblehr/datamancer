import { useCallback, useEffect, useState } from 'react'
import { open as openDialog, save as saveDialog } from '@tauri-apps/plugin-dialog'
import { AlertTriangle, CheckCircle2, CircleSlash, FolderOpen, Loader2, Play, XCircle } from 'lucide-react'
import { workflowApi } from '../../api/workflow'
import { useToast } from '../../components/ToastProvider'
import { onBackendEvent } from '../../hooks/useBackendEvents'
import { formatRelativeTime } from '../../lib/format'
import type { Automation, AutomationEvent, AutomationSettings, AutomationTrigger, Workflow } from '../../types'
import { PRESETS, parsePreset, presetCron, type SchedulePreset } from './schedulePresets'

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

const STATUS: Record<AutomationEvent['status'], { label: string; Icon: typeof CheckCircle2; className: string }> = {
  succeeded: { label: 'Succeeded', Icon: CheckCircle2, className: 'text-success' },
  failed: { label: 'Failed', Icon: XCircle, className: 'text-danger' },
  check_failed: { label: 'Check failed', Icon: XCircle, className: 'text-danger' },
  drift: { label: 'Drift — not written', Icon: AlertTriangle, className: 'text-warning' },
  needs_review: { label: 'Needs review', Icon: AlertTriangle, className: 'text-warning' },
  skipped: { label: 'Nothing new', Icon: CircleSlash, className: 'text-gray-400' },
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
  const [busy, setBusy] = useState<'save' | 'run' | null>(null)
  const [error, setError] = useState<string | null>(null)

  const apply = useCallback((a: Automation | null) => {
    setAutomation(a)
    const next = draftFrom(a)
    setDraft(next)
    const parsed = parsePreset(next.schedule)
    setPreset(parsed.preset)
    setTime(parsed.time)
  }, [])

  const load = useCallback(() => {
    workflowApi.getAutomation(workflow.id).then(apply).catch(() => apply(null))
  }, [workflow.id, apply])
  useEffect(load, [load])

  // Automated runs happen in the background; refresh when one finishes.
  useEffect(() => onBackendEvent('automation.run', (event) => {
    const payload = event.payload as { workflowId?: string }
    if (payload.workflowId === workflow.id) {
      // Refresh status without discarding settings that are still being edited.
      workflowApi.getAutomation(workflow.id).then(setAutomation).catch(() => {})
      onRan?.()
    }
  }), [workflow.id, onRan])

  const update = (patch: Partial<AutomationSettings>) => setDraft((d) => ({ ...d, ...patch }))
  const schedule = preset === 'custom' ? draft.schedule : presetCron(preset, time)

  async function chooseFolder() {
    const selected = await openDialog({ directory: true, multiple: false, defaultPath: draft.folder || undefined })
    if (typeof selected === 'string') update({ folder: selected })
  }

  async function chooseOutput() {
    const path = await saveDialog({
      defaultPath: draft.outputPath || `${workflow.name.toLowerCase().replace(/[^a-z0-9]+/g, '-')}-{yyyy-mm}.csv`,
      filters: [{ name: 'Output', extensions: ['csv', 'xlsx', 'parquet'] }],
    })
    if (path) update({ outputPath: path })
  }

  async function save(runExisting = false) {
    setBusy('save')
    setError(null)
    try {
      const saved = await workflowApi.saveAutomation(workflow.id, { ...draft, schedule, runExisting })
      apply(saved)
      toast.success(saved.enabled ? (saved.trigger === 'watch' ? 'Watching the folder' : 'Schedule saved') : 'Automation paused')
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(null)
    }
  }

  async function remove() {
    try {
      await workflowApi.deleteAutomation(workflow.id)
      apply(null)
      toast.success('Automation removed')
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    }
  }

  async function runNow() {
    setBusy('run')
    try {
      const result = await workflowApi.runAutomationNow(workflow.id)
      apply(result.automation)
      onRan?.()
      const failed = (result.events ?? []).filter((e) => e.status !== 'succeeded' && e.status !== 'skipped').length
      if (failed) toast.error(`${failed} automated run(s) did not succeed — see Recent activity`)
      else toast.success(result.events?.some((e) => e.status === 'succeeded') ? 'Ran the newest file' : 'No files to run')
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(null)
    }
  }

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
        Drop next month's export into a folder and Refinery runs this workflow on it, with the same column matching and
        drift checks as a manual run. Automations run while Refinery is open; for an always-on machine, use the headless
        command in <span className="text-gray-200">Recipe</span> with your OS scheduler.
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
          <input className="field-input-mono min-w-0 flex-1" value={draft.folder} placeholder="/path/to/exports"
            aria-label="Inbox folder" onChange={(e) => update({ folder: e.target.value })} />
          <button type="button" className="btn-ghost flex-none border border-surface-border px-2 text-xs" onClick={() => void chooseFolder()}>
            <FolderOpen size={12} aria-hidden /> Choose…
          </button>
        </div>
        <label className="block space-y-1">
          <span className="text-gray-300">Files to pick up</span>
          <input className="field-input-mono" value={draft.pattern} onChange={(e) => update({ pattern: e.target.value })} />
          <span className="block text-gray-400">A file pattern, e.g. <code className="font-mono">orders-*.csv</code>. Files already in the folder are skipped.</span>
        </label>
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
                <input type="time" className="field-input-mono w-24" value={time} onChange={(e) => setTime(e.target.value)} />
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
          <button type="button" className="btn-ghost flex-none border border-surface-border px-2 text-xs" onClick={() => void chooseOutput()}>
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
          <button type="button" className="btn-ghost px-2 py-1 text-xs hover:text-danger" onClick={() => void remove()}>Remove</button>
        )}
        <button type="button" className="btn-primary ml-auto px-3 py-1 text-xs" disabled={busy !== null || !draft.folder.trim()} onClick={() => void save()}>
          {busy === 'save' ? 'Saving…' : automation ? 'Save' : draft.trigger === 'watch' ? 'Start watching' : 'Save schedule'}
        </button>
      </div>

      {automation?.history && automation.history.length > 0 && (
        <section className="space-y-2" aria-labelledby="automation-history">
          <h3 id="automation-history" className="text-xs font-semibold uppercase tracking-wider text-gray-400">Recent activity</h3>
          <ul className="divide-y divide-surface-border rounded-md border border-surface-border">
            {automation.history.map((ev, i) => {
              const s = STATUS[ev.status] ?? STATUS.failed
              return (
                <li key={`${ev.at}-${i}`} className="space-y-0.5 px-2 py-1.5">
                  <div className="flex items-center gap-1.5">
                    <s.Icon size={12} className={s.className} aria-hidden />
                    <span className={s.className}>{s.label}</span>
                    {ev.file && <span className="min-w-0 truncate font-mono text-gray-300">{ev.file}</span>}
                    <span className="ml-auto flex-none text-gray-400" title={new Date(ev.at).toLocaleString()}>{formatRelativeTime(ev.at)}</span>
                  </div>
                  {ev.message && <p className="text-gray-400">{ev.message}</p>}
                  {ev.output && <p className="truncate font-mono text-gray-400" title={ev.output}>→ {ev.output}</p>}
                </li>
              )
            })}
          </ul>
        </section>
      )}
    </div>
  )
}
