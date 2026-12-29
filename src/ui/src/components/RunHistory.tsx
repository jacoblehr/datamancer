import { useState, type ReactNode } from 'react'
import { AlertTriangle, Download, ExternalLink, FileText, GitCompare, MoreHorizontal, RotateCcw } from 'lucide-react'
import { save as saveDialog } from '@tauri-apps/plugin-dialog'
import { CheckFailureDetails } from './CheckFailureDetails'
import { FixSuggestions } from './FixSuggestions'
import { useToast } from './ToastProvider'
import { useRunHistory } from './useRunHistory'
import { InputChanges } from '../views/workflow/InputChanges'
import { RunComparisonDialog } from '../views/workflow/RunComparisonDialog'
import { workflowApi } from '../api/workflow'
import type { Run } from '../types'
import { errorMessage } from '../lib/errors'
import { columnMatch } from '../lib/columnMatch'
import { formatRunOutput, outputIsFindings } from '../lib/runOutput'
import { RUN_TRACKING_DESCRIPTION_ID } from '../views/workflow/RunTracking'
import { compareEligible, INITIAL_HISTORY_LIMIT } from '../views/workflow/RunBar'
import { blockingCompareStep } from '../lib/verification'
import { ErrorText } from './ErrorText'

/** The less frequent run actions, behind one button. */
function RunActionsMenu({ children }: { children: ReactNode }) {
  const [open, setOpen] = useState(false)
  return (
    <div className="relative" onBlur={(event) => {
      if (!event.currentTarget.contains(event.relatedTarget as Node | null)) setOpen(false)
    }}>
      <button type="button" className="btn-ghost gap-1 px-2 py-0.5 text-xs" aria-label="More run actions" title="More run actions"
        aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen((value) => !value)}
        onKeyDown={(event) => { if (event.key === 'Escape') setOpen(false) }}>
        <MoreHorizontal size={12} aria-hidden /> More
      </button>
      {open && (
        // Choosing an item closes the menu; the item's own handler runs first.
        <div className="menu absolute left-0 z-20 mt-1 min-w-44" role="menu" tabIndex={-1}
          onClickCapture={() => window.setTimeout(() => setOpen(false))}
          onKeyDown={(event) => { if (event.key === 'Escape') setOpen(false) }}>
          {children}
        </div>
      )}
    </div>
  )
}

interface Props {
  workflowId: string
  /** Changes when a run finishes, to refresh the list. */
  refreshKey?: string
  trackedRun?: Run | null
  onOpenDataset: (datasetId: string, title: string) => void
  onExportDataset: (datasetId: string) => void
  compareStepIds?: string[]
  onOpenFindings?: (run: Run, stepId: string) => void
  runLocked?: boolean
  onReplay?: (runId: string) => Promise<void>
}

export function mappingSummary(run: Run): { label: string; details: string } {
  const refs = Object.entries(run.referenceInputs ?? {})
  const bindings = [run.binding, ...refs.map(([, ref]) => ref.binding)]
  const mappings = bindings.flatMap((b) => (b?.columnMappings ?? []).map((m) => ({ ...m, input: b?.contractId })))
  const renamed = mappings.filter((m) => !m.missing && m.actualName && m.actualName !== m.expectedName)
  const details = mappings.map((m) => `${m.input}: ${m.actualName || '(unmapped)'} → ${m.expectedName}`).join('\n')
  if (mappings.length === 0) return { label: '', details }
  const match = columnMatch(run)
  // A lacking column is never "matched exactly", whatever else happened.
  if (match.missing.length > 0) return { label: match.label, details }
  if (bindings.some((b) => b && b.status !== 'ready')) return { label: 'mapping needed review', details }
  return { label: renamed.length === 0 ? 'columns matched exactly' : `${renamed.length} column${renamed.length === 1 ? '' : 's'} renamed`, details }
}

function OutputCountTrend({ runs }: { runs: Run[] }) {
  const recent = runs.filter((run) => run.status === 'succeeded').slice(0, 12)
  if (recent.length < 2) return null
  const findings = outputIsFindings(recent[0])
  // A recipe edit can change what the count measures; don't plot mixed units.
  if (recent.some((run) => outputIsFindings(run) !== findings)) return null
  const label = findings ? 'Findings written' : 'Output rows'
  const counts = recent.reverse().map((run) => run.metrics.rowsOut)
  const min = Math.min(...counts)
  const max = Math.max(...counts)
  const points = counts.map((count, i) => `${2 + i * 92 / (counts.length - 1)},${max === min ? 12 : 22 - 20 * (count - min) / (max - min)}`).join(' ')
  return (
    <div className="mb-3 flex items-center justify-between gap-2 text-xs text-gray-400" title={counts.map((count) => count.toLocaleString()).join(' → ')}>
      <span>{label} · last {counts.length} successful runs</span>
      <svg role="img" aria-label={`${label}, oldest to newest: ${counts.join(', ')}`} viewBox="0 0 96 24" className="h-6 w-24 flex-none text-brand">
        <polyline points={points} fill="none" stroke="currentColor" strokeWidth="2" strokeLinejoin="round" strokeLinecap="round" />
      </svg>
    </div>
  )
}

/** Past runs of a workflow: input, mapping, output and drift, with access to
 *  each run's input and output datasets (snapshots are immutable). */
export function RunHistory({ workflowId, refreshKey, trackedRun, onOpenDataset, onExportDataset, compareStepIds = [], onOpenFindings, runLocked = false, onReplay }: Props) {
  const { runs, loading, error, stale, hasMore, refresh, retry, loadOlder } = useRunHistory(workflowId, refreshKey, trackedRun)
  const [comparing, setComparing] = useState<[Run, Run] | null>(null)
  const toast = useToast()
  const [replaying, setReplaying] = useState(false)

  async function replay(run: Run) {
    if (runLocked || replaying || !onReplay) return
    setReplaying(true)
    try {
      await onReplay(run.id)
      void refresh()
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setReplaying(false)
    }
  }

  async function saveReport(run: Run) {
    const day = new Date(run.startedAt).toISOString().slice(0, 10)
    const path = await saveDialog({ defaultPath: `run-report-${day}.html`, filters: [{ name: 'HTML report', extensions: ['html'] }] })
    if (!path) return
    try {
      await workflowApi.runReport(run.id, path)
      toast.success(`Report saved to ${path.split(/[\\/]/).pop() ?? path}`)
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  // Build the comparison links in one pass, including across loaded pages.
  const previousById = new Map<string, Run>()
  let older: Run | undefined
  for (let index = runs.length - 1; index >= 0; index -= 1) {
    const run = runs[index]
    if (run.status !== 'succeeded') continue
    if (older) previousById.set(run.id, older)
    older = run
  }

  return (
    <>
    {comparing && <RunComparisonDialog older={comparing[0]} newer={comparing[1]} onClose={() => setComparing(null)} />}
    {error && <p role="alert" className="text-xs text-danger">{error}</p>}
    {error && (
      <button type="button" className="btn-ghost text-xs" onClick={() => void retry()}>Retry history</button>
    )}
    {loading && <p role="status" className="text-xs text-info">Loading run history…</p>}
    {runs.length === 0 && !error && !loading && (
      <p className="text-xs text-gray-400">No runs yet. Run the workflow to see results.</p>
    )}
    {runs.length > 0 && !loading && compareStepIds.length > 0 && !runs.some((run) => compareEligible(run, compareStepIds)) && (
      <p className="text-xs text-gray-400">No successful compare run yet. Run the workflow successfully to open findings.</p>
    )}
    {stale && (
      <p role="status" className="mb-2 text-xs text-warning">Can't refresh run status; the list may be out of date.</p>
    )}
    <OutputCountTrend runs={runs} />
    <ol className="space-y-2">
      {runs.map((run) => {
        const previous = previousById.get(run.id)
        const output = run.outputDatasetId
        const refs = Object.entries(run.referenceInputs ?? {})
        const drift = run.drift ?? []
        const mapping = mappingSummary(run)
        const started = new Date(run.startedAt)
        const blocked = Boolean(blockingCompareStep(run))
        const statusClass = blocked ? 'text-warning' : { succeeded: 'text-success', failed: 'text-danger' }[run.status as 'succeeded' | 'failed'] ?? 'text-gray-400'
        return (
          <li key={run.id} className="rounded-lg border border-surface-border bg-surface/50 p-2.5 text-xs">
            <div className="flex items-center gap-2">
              <span className={blocked ? statusClass : `capitalize ${statusClass}`}>{blocked ? 'Verified with blockers' : run.status}</span>
              <time className="ml-auto tabular-nums text-gray-400" dateTime={run.startedAt}>{started.toLocaleString()}</time>
            </div>
            {run.status === 'succeeded' && (
              <p className="mt-1 tabular-nums text-gray-300">
                {run.metrics.rowsIn.toLocaleString()} rows in → {formatRunOutput(run)}
                {mapping.label && <span className="text-gray-400" title={mapping.details}> · {mapping.label}</span>}
              </p>
            )}
            <InputChanges run={run} />
            {run.replayedFrom && <p className="mt-1 text-gray-400">Replay of <code>{run.replayedFrom}</code></p>}
            {!run.provenance && run.status !== 'running' && <p className="mt-1 text-gray-400">Run provenance is unavailable.</p>}
            {blocked && <p className="mt-1 text-gray-400">The comparison found blockers; output was held back.</p>}
            {run.checkFailure && !blocked && <CheckFailureDetails run={run} onOpen={onOpenDataset} />}
            {run.status === 'failed' && !run.checkFailure && !run.outputDatasetId && !blocked && <p className="mt-1 text-gray-200">Run failed. Nothing was published.</p>}
            {run.status === 'failed' && !run.checkFailure && run.error && <p className="mt-1 text-gray-400 line-clamp-2"><ErrorText raw={run.error} /></p>}
            {run.status === 'failed' && !run.checkFailure && <div className="mt-1 text-xs"><FixSuggestions run={run} /></div>}
            {drift.length > 0 && (
              <details className="mt-1">
                <summary className="cursor-pointer text-warning">
                  <AlertTriangle size={11} className="inline" aria-hidden /> {drift.length} input change{drift.length === 1 ? '' : 's'}
                </summary>
                <ul className="mt-1 space-y-0.5 text-gray-400">
                  {drift.map((w, i) => (
                    <li key={i}><span className="font-mono text-gray-300">{[w.inputId, w.column].filter(Boolean).join('.') || 'dataset'}</span>: {w.message}</li>
                  ))}
                </ul>
              </details>
            )}
            <div className="mt-2 flex flex-wrap items-center gap-1">
              {onOpenFindings && compareStepIds.filter((stepId) => compareEligible(run, [stepId])).map((stepId) => (
                <button key={stepId} type="button" className="btn-ghost border border-brand/40 px-2 py-0.5 text-xs text-brand focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand" onClick={() => onOpenFindings(run, stepId)}>
                  Open findings
                </button>
              ))}
              {output && (
                <button type="button" className="btn-ghost border border-surface-border px-2 py-0.5 text-xs" onClick={() => onOpenDataset(output, `Run output · ${started.toLocaleDateString()}`)}>
                  <ExternalLink size={11} aria-hidden /> Output
                </button>
              )}
              <RunActionsMenu>
                  {output && (
                    <button type="button" role="menuitem" className="menu-item flex items-center gap-1.5" onClick={() => onExportDataset(output)}>
                      <Download size={11} aria-hidden /> Export output
                    </button>
                  )}
                  {previous && (
                    <button type="button" role="menuitem" className="menu-item flex items-center gap-1.5" onClick={() => setComparing([previous, run])}>
                      <GitCompare size={11} aria-hidden /> Compare with previous
                    </button>
                  )}
                  {run.inputDatasetId && (
                    <button type="button" role="menuitem" className="menu-item flex items-center gap-1.5" onClick={() => onOpenDataset(run.inputDatasetId!, `Run input · ${started.toLocaleDateString()}`)}>
                      <ExternalLink size={11} aria-hidden /> Input
                    </button>
                  )}
                  {refs.map(([key, ref]) => ref.datasetId && (
                    <button key={key} type="button" role="menuitem" className="menu-item flex items-center gap-1.5" title={`Open reference input ${key}`} onClick={() => ref.datasetId && onOpenDataset(ref.datasetId, `${key} · ${started.toLocaleDateString()}`)}>
                      <ExternalLink size={11} aria-hidden /> {key}
                    </button>
                  ))}
                  <button type="button" role="menuitem" className="menu-item flex items-center gap-1.5" onClick={() => void saveReport(run)} title="Save a self-contained HTML report of this run">
                    <FileText size={11} aria-hidden /> Report
                  </button>
                  {onReplay && run.status === 'succeeded' && run.provenance && (
                    <button type="button" role="menuitem" className="menu-item flex items-center gap-1.5 aria-disabled:opacity-60" aria-disabled={replaying || runLocked}
                      aria-describedby={runLocked ? RUN_TRACKING_DESCRIPTION_ID : undefined} onClick={() => void replay(run)} title="Run the recorded recipe against its retained input snapshots">
                      <RotateCcw size={11} aria-hidden /> Replay this run
                    </button>
                  )}
              </RunActionsMenu>
            </div>
          </li>
        )
      })}
    </ol>
    {hasMore && !error && (
      <button type="button" className="btn-ghost text-xs" onClick={loadOlder} disabled={loading}>
        {loading ? 'Loading runs…' : `Show older runs (first ${INITIAL_HISTORY_LIMIT} shown)`}
      </button>
    )}
    </>
  )
}
