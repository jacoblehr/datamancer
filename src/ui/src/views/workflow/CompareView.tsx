import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { AlertTriangle, Check, Download } from 'lucide-react'
import { workflowApi } from '../../api/workflow'
import { errorMessage } from '../../lib/errors'
import { blockingCompareStep, hasCompareEvidence, verificationVerdict, sameVerificationPolicy } from '../../lib/verification'
import type { FindingRow, FindingsPage, Run, SourceRowsResponse, WorkflowStep } from '../../types'
import { AMBER_TEXT, RED_TEXT, categoryDeltas, categoryLabel, comparePairs, completeKey, findingCell, findingMeasure, findingIdentity, queryKeyIfComplete, rerunFindingStatus, serializeCompleteKey, sourceGroupLabel, summaryCategories } from './compareFindings'
import { compareRunError } from '../../lib/compareRunError'
import { originStatusApplies } from './compareInvestigation'
import { displayValue as display, earlierSteps, FindingDrawer } from './FindingDrawer'
import { ErrorText } from '../../components/ErrorText'
import { emptiedValues, RecipeChangedNote } from './RunBar'
import { EmptiedBadge } from './EmptiedBadge'
import { RUN_TRACKING_DESCRIPTION_ID, trackingUnknown } from './RunTracking'
import type { TrackingKind } from './workflowRunSession'

const PAGE_SIZE = 100

export function requestOwns(requestId: number, currentRequestId: number): boolean {
  return requestId === currentRequestId
}

interface Props {
  run: Run | null
  /** Latest terminal outcome when deliberately showing an older run's findings. */
  newerRun?: Run | null
  step: WorkflowStep
  /** The workflow's steps; the earlier ones are the "Go to step…" choices. */
  steps?: WorkflowStep[]
  originFinding?: FindingRow | null
  originRunId?: string
  onEditField?: (field?: string, finding?: FindingRow) => void
  onEditKey?: (finding?: FindingRow) => void
  onGoToStep?: (stepId: string, finding?: FindingRow) => void
  onOpenRunDetails?: () => void
  onRunComparison?: (trigger: HTMLButtonElement) => void
  /** Save every finding of this run's step to a file. */
  onExportFindings?: () => void
  onExportReadiness?: () => void
  busy?: boolean
  trackingStatus?: React.ReactNode
  trackingKind?: TrackingKind
  /** The run shown is of an earlier recipe than the workflow's current one. */
  recipeChanged?: boolean
  /** Move focus to the result heading once it is on screen. */
  focusSummary?: boolean
  onSummaryFocused?: () => void
}

function StateCard({ title, children }: { title: string; children: React.ReactNode }) {
  return <div className="flex h-full items-center justify-center p-8"><div className="max-w-md rounded-lg border border-surface-border bg-surface-raised p-6 text-center"><h2 data-compare-summary tabIndex={-1} className="text-lg font-semibold text-gray-100">{title}</h2>{children}</div></div>
}

/** A rerun that did not succeed stays a distinct run: show its own outcome and error, never a finding status. */
function UnfinishedRun({ run, originFinding, busy, trackingStatus, onOpenRunDetails, onRunComparison, config, onEditField }: { run: Run; originFinding?: FindingRow | null; busy: boolean; trackingStatus?: React.ReactNode; onOpenRunDetails?: () => void; onRunComparison?: (trigger: HTMLButtonElement) => void; config?: Record<string, unknown>; onEditField?: (field?: string) => void }) {
  if (run.status === 'pending' || run.status === 'running') {
    return <StateCard title="Comparison running"><p role="status" className="mt-2 text-sm text-gray-400">Run {run.id} is still running. Findings open here when it finishes.</p></StateCard>
  }
  const failed = run.status === 'failed'
  const known = failed && run.error ? compareRunError(run.error, config) : null
  return <StateCard title={failed ? 'Comparison run failed' : 'Comparison run cancelled'}>
    <p className="mt-2 text-sm text-gray-400">Run {run.id} {failed ? 'failed' : 'was cancelled'} before findings were recorded.</p>
    {failed && <p role="alert" className={`mt-3 break-words rounded border border-danger/40 bg-danger/10 px-3 py-2 text-left text-xs ${RED_TEXT}`}>{run.error ? <ErrorText raw={run.error} message={known?.message} /> : 'No error details were recorded for this run.'}</p>}
    {trackingStatus}
    {originFinding && <p className="mt-3 text-xs text-warning">The finding you started from has not been checked; fix the problem and run the comparison again.</p>}
    <div className="mt-4 flex flex-wrap justify-center gap-2">
      {known && onEditField && <button type="button" className="btn-primary text-xs" onClick={() => onEditField(known.field)}>Edit field mapping</button>}
      {onOpenRunDetails && <button type="button" className="btn-ghost text-xs" onClick={onOpenRunDetails}>View run details</button>}
      {onRunComparison && <button type="button" className={`${known && onEditField ? 'btn-ghost' : 'btn-primary'} text-xs`} aria-disabled={busy} aria-describedby={trackingStatus ? RUN_TRACKING_DESCRIPTION_ID : undefined} onClick={(event) => { if (!busy) onRunComparison(event.currentTarget) }}><Check size={13} aria-hidden /> Run comparison</button>}
    </div>
  </StateCard>
}
export function valueClass(row: FindingRow, side: 'expected' | 'actual'): string {
  if (row.fieldResult === 'tolerated') return `bg-warning/10 ${AMBER_TEXT}`
  // A missing or unexpected record is wrong only on the side that lacks it.
  if (row.category === 'missing') return side === 'actual' ? `bg-danger/10 ${RED_TEXT}` : 'text-gray-300'
  if (row.category === 'unexpected') return side === 'expected' ? `bg-danger/10 ${RED_TEXT}` : 'text-gray-300'
  if (row.fieldResult === 'different' || row.category === 'duplicate_key') return `bg-danger/10 ${RED_TEXT}`
  return side === 'expected' || side === 'actual' ? 'text-gray-300' : ''
}

/** A cell's hover text: the value with its engine type, which matters when an exact comparison crosses types. */
function typedTitle(row: FindingRow, side: 'expected' | 'actual'): string {
  const type = side === 'expected' ? row.expectedType : row.actualType
  const cell = findingCell(row, side)
  return type && (side === 'expected' ? row.expected : row.actual) != null ? `${cell} (${type})` : cell
}

/** When a run started, for people; the run ID stays in the hover text. */
function runStarted(run: Run): string {
  const started = new Date(run.startedAt)
  return Number.isNaN(started.getTime()) ? 'Run' : `Run of ${started.toLocaleString()}`
}

function findingStateLabel(row: FindingRow): string | undefined {
  if (row.fieldResult === 'tolerated') return 'Tolerated'
  if (row.fieldResult === 'different') return 'Different'
  return undefined
}

/** Four fixed columns that fit the narrowest pane, so both compared values are visible without sideways scrolling. */
export function FindingsTable({ rows, keyColumns, selected, onSelect }:
  { rows: FindingRow[]; keyColumns: string[]; selected: FindingRow | null; onSelect: (row: FindingRow) => void }) {
  return <table className="w-full min-w-[28rem] table-fixed text-left text-xs [overflow-wrap:anywhere]">
    <caption className="sr-only">Compare findings</caption>
    <colgroup><col className="w-[31%]" /><col className="w-[24%]" /><col className="w-[24%]" /><col className="w-[21%]" /></colgroup>
    <thead className="sticky top-0 z-10 bg-surface-overlay text-gray-400"><tr>
      {['Finding', 'Legacy', 'Replacement', 'Delta / tolerance'].map((label) => <th key={label} scope="col" className="px-2 py-2 align-top">{label}</th>)}
    </tr></thead>
    <tbody>{rows.map((row, index) => <tr key={`${index}-${serializeCompleteKey(completeKey(row))}`} aria-selected={selected === row} onClick={() => onSelect(row)} className={`cursor-pointer border-t border-surface-border/50 hover:bg-surface-raised/60 ${selected === row ? 'bg-brand/10' : ''}`}>
      <th scope="row" className="px-2 py-2 text-left align-top font-normal">
        <button type="button" className="text-left text-gray-100 underline-offset-2 hover:underline" aria-label={`Open finding: ${row.field ?? categoryLabel(row.category)}, key ${Object.values(completeKey(row)).map(display).join(', ')}`} onClick={(e) => { e.stopPropagation(); onSelect(row) }}>{row.field ?? categoryLabel(row.category)}</button>
        {findingStateLabel(row) ? <span className={`ml-2 rounded px-1.5 py-0.5 text-2xs ${row.fieldResult === 'tolerated' ? `bg-warning/10 ${AMBER_TEXT}` : `bg-danger/10 ${RED_TEXT}`}`}>{findingStateLabel(row)}</span> : null}
        {sourceGroupLabel(row) ? <span className="block text-gray-400">({sourceGroupLabel(row)})</span> : null}
        {keyColumns.map((name) => <span key={name} className="block"><span className="text-gray-400">{name}: </span><span className="font-mono tabular-nums">{display(row[name])}</span></span>)}
      </th>
      {(['expected', 'actual'] as const).map((side) => <td key={side} className={`px-2 py-2 align-top font-mono tabular-nums ${valueClass(row, side)}`} title={typedTitle(row, side)}><div className="line-clamp-4">{findingCell(row, side)}</div></td>)}
      <td className="px-2 py-2 align-top">
        <div><span className="text-gray-400">Delta </span><span className="font-mono tabular-nums">{findingMeasure(row.delta)}</span></div>
        <div><span className="text-gray-400">Tolerance </span><span className="font-mono tabular-nums">{findingMeasure(row.tolerance)}</span></div>
      </td>
    </tr>)}</tbody>
  </table>
}

export function CompareView({ run, newerRun, step, steps = [], originFinding, originRunId, onEditField, onEditKey, onGoToStep, onOpenRunDetails, onRunComparison, onExportFindings, onExportReadiness, busy = false, trackingStatus, trackingKind, recipeChanged = false, focusSummary = false, onSummaryFocused }: Props) {
  const summary = run?.compareSummaries?.[step.id]
  const eligible = hasCompareEvidence(run, step.id)
  const verdict = run ? verificationVerdict(run, step.id) : null
  const hasPersistedSummary = Boolean(summary)
  // Compare hides the run bar, so what it would warn about is said here.
  const drift = run?.drift?.length ?? 0
  const emptied = run ? emptiedValues(run) : 0
  // A gate block on this step is the verdict itself; any other unfinished end needs its reason.
  const unexplained = Boolean(run && (run.status === 'failed' || run.status === 'cancelled') && blockingCompareStep(run) !== step.id)
  const [category, setCategory] = useState('')
  const [field, setField] = useState('')
  const [keys, setKeys] = useState<Record<string, string>>({})
  const [offset, setOffset] = useState(0)
  const [page, setPage] = useState<FindingsPage | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [selected, setSelected] = useState<FindingRow | null>(null)
  const [detail, setDetail] = useState<SourceRowsResponse | null>(null)
  const [findingTrend, setFindingTrend] = useState<'New' | 'Persistent' | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)
  const [previous, setPrevious] = useState<Run | null>(null)
  const previousRunId = summary?.previousRunId ?? run?.previousRunId
  const previousSummary = previous?.id === previousRunId ? previous?.compareSummaries?.[step.id] : undefined
  const comparable = Boolean(run && previous && previousSummary && sameVerificationPolicy(previous, run)
    && verificationVerdict(previous, step.id) !== 'Could not verify' && verdict !== 'Could not verify')
  const keyColumns = useMemo(() => {
    const row = page?.rows?.[0]
    return summary?.keyColumns ?? (row ? Object.keys(completeKey(row)) : [])
  }, [summary?.keyColumns, page?.rows])
  const keyFilter = useMemo(() => queryKeyIfComplete(keys, keyColumns), [keys, keyColumns])
  const categories = summary ? summaryCategories(summary) : []
  const [rerunStatus, setRerunStatus] = useState<ReturnType<typeof rerunFindingStatus>>(null)
  const listRequestRef = useRef(0)
  const detailRequestRef = useRef(0)
  const fields = useMemo(() => [...new Set(summary?.comparedFields ?? [...(page?.rows ?? []).flatMap((row) => row.field ? [row.field] : []), ...(field ? [field] : [])])].sort(), [summary?.comparedFields, page?.rows, field])

  const keySignature = serializeCompleteKey(keyFilter ?? {})
  const load = useCallback(async () => {
    if (!run || !eligible || !hasPersistedSummary) return
    const requestId = ++listRequestRef.current
    setLoading(true); setError(null)
    try {
      const fieldResult = category === 'tolerated' ? 'tolerated' : category === 'value_discrepancy' ? 'different' : undefined
      const response = await workflowApi.findings(run.id, step.id, { category: fieldResult ? 'value_discrepancy' : category || undefined, fieldResult, field: field || undefined, key: keyFilter, offset })
      if (requestOwns(requestId, listRequestRef.current)) setPage({ ...response.page, rows: response.page.rows ?? [] })
    } catch (err) {
      if (requestOwns(requestId, listRequestRef.current)) setError(errorMessage(err))
    } finally {
      if (requestOwns(requestId, listRequestRef.current)) setLoading(false)
    }
  }, [run, eligible, hasPersistedSummary, step.id, category, field, keyFilter, offset])
  useEffect(() => { void load() }, [load, keySignature])
  useEffect(() => {
    let current = true
    setPrevious(null)
    if (previousRunId) void workflowApi.getRun(previousRunId).then((result) => {
      if (current) setPrevious(result)
    }).catch(() => { if (current) setPrevious(null) })
    return () => { current = false }
  }, [previousRunId])
  const originKey = useMemo(() => originFinding ? completeKey(originFinding) : null, [originFinding])
  const originKeySignature = serializeCompleteKey(originKey ?? {})
  useEffect(() => {
    let current = true
    setRerunStatus(null)
    const isPersistedRerun = Boolean(originFinding && originStatusApplies(run, originRunId, step.id))
    if (!isPersistedRerun || !run || !originFinding || !originKey || !Object.keys(originKey).length
      || summary?.keyColumns?.some((column) => !(column in originKey))) return () => { current = false }
    void workflowApi.findings(run.id, step.id, { key: originKey }).then((response) => {
      // A bounded lookup cannot establish absence unless it returned the entire key group.
      if (current && response.page.total <= (response.page.rows?.length ?? 0)) setRerunStatus(rerunFindingStatus(originFinding, response.page.rows ?? [], true))
    }).catch(() => { if (current) setRerunStatus(null) })
    return () => { current = false }
  }, [originFinding, originKey, originKeySignature, originRunId, run, step.id, summary])

  useEffect(() => {
    detailRequestRef.current += 1
    setSelected(null)
    setDetail(null)
    setDetailLoading(false)
  }, [run?.id, step.id])

  useEffect(() => {
    if (!focusSummary) return
    const heading = document.querySelector<HTMLElement>('[data-compare-summary]')
    if (!heading) return
    heading.focus()
    onSummaryFocused?.()
  }, [focusSummary, onSummaryFocused, run])

  async function selectFinding(row: FindingRow) {
    if (!run) return
    const requestId = ++detailRequestRef.current
    setSelected(row); setDetailLoading(true); setDetail(null); setFindingTrend(null); setError(null)
    const key = completeKey(row)
    if (comparable && previousRunId && keyColumns.length && keyColumns.every((column) => column in key)) {
      void workflowApi.findings(previousRunId, step.id, { key, field: row.field, category: row.category }).then(({ page: prior }) => {
        if (!requestOwns(requestId, detailRequestRef.current)) return
        if (prior.rows.some((old) => findingIdentity(old) === findingIdentity(row) && old.fieldResult === row.fieldResult)) setFindingTrend('Persistent')
        else if (prior.total <= prior.rows.length) setFindingTrend('New')
      }).catch(() => { /* Source evidence remains usable when a prior finding cannot be checked. */ })
    }
    try {
      const source = await workflowApi.sourceRows(run.id, step.id, [...(row.expectedRowIds ?? []), ...(row.actualRowIds ?? [])], row.field)
      if (requestOwns(requestId, detailRequestRef.current)) setDetail(source)
    } catch (err) {
      if (requestOwns(requestId, detailRequestRef.current)) setError(errorMessage(err))
    } finally {
      if (requestOwns(requestId, detailRequestRef.current)) setDetailLoading(false)
    }
  }

  if (run && !eligible && run.status !== 'succeeded') return <UnfinishedRun run={run} originFinding={originFinding} busy={busy} trackingStatus={trackingStatus} onOpenRunDetails={onOpenRunDetails} onRunComparison={onRunComparison} config={step.config} onEditField={onEditField} />
  if (!run) return <StateCard title="No comparison yet"><p className="mt-2 text-sm text-gray-400">Run the comparison to see its findings here.</p>{trackingStatus}{onRunComparison && <button type="button" className="btn-primary mt-3 aria-disabled:opacity-60" aria-disabled={busy} aria-describedby={trackingStatus ? RUN_TRACKING_DESCRIPTION_ID : undefined} onClick={(event) => { if (!busy) onRunComparison(event.currentTarget) }}>Run comparison</button>}</StateCard>
  if (!hasPersistedSummary) return <div className="flex h-full items-center justify-center p-8"><div className="max-w-md rounded-lg border border-surface-border bg-surface-raised p-6 text-center"><h2 data-compare-summary tabIndex={-1} className="text-lg font-semibold text-gray-100">Compare findings unavailable</h2><p className="mt-2 text-sm text-gray-400">Can't compare with the previous run: the compare step has no findings in this run</p>{trackingStatus}{onOpenRunDetails && <button type="button" className="btn-ghost mt-4 text-xs" onClick={onOpenRunDetails}>View run details</button>}</div></div>

  return <div className="flex h-full min-h-0 flex-col overflow-hidden p-4 text-sm">
    {/* The run's result, said once: verdict, size, and the category counts that filter the list below. */}
    <section aria-labelledby="compare-summary" className="mb-3 rounded border border-surface-border bg-surface-raised/60 px-3 py-2 text-xs text-gray-400">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 id="compare-summary" data-compare-summary tabIndex={-1} className="text-lg font-semibold text-gray-100">{verdict}</h2>
          <p>{summary!.expectedRows.toLocaleString()} legacy rows · {summary!.actualRows.toLocaleString()} replacement rows · {summary!.fieldsCompared} mapped fields</p>
          <p className="text-gray-500" title={`Run ${run.id}`}>{runStarted(run)} · Legacy (expected) · Replacement (actual)</p>
        </div>
        <div className="flex flex-wrap gap-2">{onExportReadiness && <button type="button" className="btn-ghost text-xs" onClick={onExportReadiness}>Save readiness report</button>}{onExportFindings && <button type="button" className="btn-ghost text-xs" onClick={onExportFindings}><Download size={13} aria-hidden /> Export findings</button>}<button type="button" className="btn-primary text-xs aria-disabled:opacity-60" aria-disabled={busy || !onRunComparison} aria-describedby={trackingStatus ? RUN_TRACKING_DESCRIPTION_ID : undefined} onClick={(event) => { if (!busy) onRunComparison?.(event.currentTarget) }}><Check size={13} aria-hidden /> Run comparison</button></div>
      </div>
      {newerRun && <p role="status" className="mt-2 font-medium text-gray-200" title={`Run ${newerRun.id}`}>
        Showing historical evidence. The newer run {newerRun.status === 'cancelled' ? 'was cancelled' : newerRun.status}.
      </p>}
      {trackingStatus && <div className="my-2 border-t border-surface-border pt-2">
        {trackingKind && trackingUnknown(trackingKind) && <p className="mb-1">A newer run’s status is unknown.</p>}
        {(trackingKind === 'progress' || trackingKind === 'slow' || trackingKind === 'reconnecting') && <p className="mb-1">Showing the previous run. A newer run is in progress.</p>}
        {trackingStatus}
      </div>}
      {/* Counts are the headline, so they read inline rather than as five large cards. */}
      <div className="my-2 flex flex-wrap items-center gap-2" role="group" aria-label="Filter findings">
        {categories.map((item) => {
          const pressed = category === item.id
          const tone = pressed ? 'border-brand bg-brand/10 text-gray-100'
            : item.count === 0 ? 'border-surface-border text-gray-500'
            : item.id === 'tolerated' ? 'border-warning/40 text-gray-200' : 'border-danger/40 text-gray-200'
          return <button key={item.id} type="button" aria-pressed={pressed} onClick={() => { setCategory(pressed ? '' : item.id); setOffset(0) }}
            className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs ${tone}`}>
            {item.label}<span className="tabular-nums font-semibold">{item.count.toLocaleString()}</span>
          </button>
        })}
      </div>
      <div role="status">
        {recipeChanged && <div><RecipeChangedNote /></div>}
        {unexplained && <p className={`break-words ${RED_TEXT}`}>{run.error ? <ErrorText raw={run.error} message={compareRunError(run.error, step.config)?.message} /> : `Run ${run.status}`}</p>}
        <div className="flex flex-wrap items-center gap-3">
          {drift > 0 && <button type="button" className="inline-flex items-center gap-1 text-warning hover:underline" onClick={onOpenRunDetails}><AlertTriangle size={12} aria-hidden /> {drift} input change{drift === 1 ? '' : 's'}</button>}
          {emptied > 0 && <EmptiedBadge count={emptied} title="Show which steps emptied values" onClick={onOpenRunDetails} />}
          {onOpenRunDetails && <button type="button" className="text-brand hover:underline" onClick={onOpenRunDetails}>Details</button>}
        </div>
        {verdict === 'Could not verify' && <span>Partial evidence only. The run did not complete all checks. </span>}
        {Boolean((summary?.excludedColumns ?? summary?.oneSidedColumns)?.length) && <details className="my-1"><summary>Excluded columns</summary>
          {(summary?.excludedColumns ?? summary?.oneSidedColumns)?.map((column) => <span className="mr-3" key={`${column.side}:${column.name}`}>{column.name} ({column.side === 'expected' ? 'legacy' : 'replacement'})</span>)}
        </details>}
        {!previousRunId ? 'No earlier comparison to compare against' : !comparable || !previousSummary ? 'Not comparable with the previous run: policy, inputs, or complete evidence could not be confirmed.' : <>Count change from previous run: {Object.entries(categoryDeltas(previousSummary, summary!)).map(([name, delta]) => <span key={name} className="ml-3 text-warning">{name} {delta > 0 ? '+' : ''}{delta}</span>)}</>}
        {rerunStatus && <strong className="ml-3 text-warning">{rerunStatus === 'Cleared' ? (comparable ? 'No longer flagged under the same rules' : 'Not found under the current rules; resolution not verified') : rerunStatus}</strong>}
      </div>
    </section>
    <div className="mb-3 flex flex-wrap items-center gap-2">
      <select aria-label="Field" className="field-input w-auto py-1 text-xs" value={field} onChange={(e) => { setField(e.target.value); setOffset(0) }}><option value="">All fields</option>{fields.map((name) => <option key={name} value={name}>{name}</option>)}</select>
      {keyColumns.map((name) => <input key={name} aria-label={`Find ${name}`} className="field-input-mono w-36 py-1 text-xs" value={keys[name] ?? ''}
        onChange={(e) => { const value = e.target.value; setKeys((current) => ({ ...current, [name]: value })); setOffset(0) }}
        placeholder={`${name}…`} title="Exact value" />)}
      {keyColumns.length > 1 && <span className="text-2xs text-gray-500">Exact composite-key search requires every key value.</span>}
    </div>
    {error && <div role="alert" className="mb-3 flex items-center gap-2 rounded border border-danger/40 bg-danger/10 px-3 py-2 text-xs text-danger"><AlertTriangle size={14} aria-hidden /><span className="flex-1">Findings could not be loaded. Check the backend connection and try again.</span><button type="button" className="btn-ghost text-xs" onClick={() => void load()}>Retry loading findings</button></div>}
    {loading && <div role="status" className="mb-2 text-xs text-info">Loading findings…</div>}
    {!loading && page && page.rows.length === 0 && <div className="flex flex-1 items-center justify-center rounded border border-surface-border"><div className="text-center"><h3 className="font-semibold text-gray-100">No findings for this run</h3><p className="mt-1 text-xs text-gray-400">This comparison returned no findings, or no findings match the current filters. Clear the filters or choose another run.</p></div></div>}
    {page && page.rows.length > 0 && <div className="min-h-0 flex-1 overflow-auto rounded border border-surface-border"><FindingsTable rows={page.rows} keyColumns={keyColumns} selected={selected} onSelect={(row) => void selectFinding(row)} /></div>}
    <div className="flex items-center justify-between border-t border-surface-border py-2 text-xs text-gray-400"><span>{page ? `${page.offset + 1}-${Math.min(page.offset + page.rows.length, page.total)} of ${page.total}` : 'No findings loaded'}</span><div className="flex gap-1"><button type="button" className="btn-ghost" disabled={offset === 0 || loading} onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}>Previous</button><button type="button" className="btn-ghost" disabled={!page || offset + PAGE_SIZE >= page.total || loading} onClick={() => setOffset(offset + PAGE_SIZE)}>Next</button></div></div>
    {selected && <FindingDrawer finding={selected} source={detail} trend={findingTrend} loading={detailLoading} goToSteps={earlierSteps(steps, step)} pairs={comparePairs(step.config)}
      onClose={() => { detailRequestRef.current += 1; setSelected(null); setDetail(null); setDetailLoading(false) }}
      onRetry={() => void selectFinding(selected)} onEditField={onEditField} onEditKey={onEditKey} onGoToStep={onGoToStep} />}
  </div>
}
