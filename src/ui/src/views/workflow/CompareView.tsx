import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { AlertTriangle, Check, Download } from 'lucide-react'
import { workflowApi } from '../../api/workflow'
import { errorMessage } from '../../lib/errors'
import type { CompareSummary, FindingRow, FindingsPage, Run, SourceRowsResponse, WorkflowStep } from '../../types'
import { categoryDeltas, categoryLabel, completeKey, queryKeyIfComplete, rerunFindingStatus, serializeCompleteKey, sourceGroupLabel, summaryCategories } from './compareFindings'
import { originStatusApplies } from './compareInvestigation'
import { displayValue as display, earlierSteps, FindingDrawer } from './FindingDrawer'

const PAGE_SIZE = 100

export function requestOwns(requestId: number, currentRequestId: number): boolean {
  return requestId === currentRequestId
}

interface Props {
  run: Run | null
  step: WorkflowStep
  /** The workflow's steps; the earlier ones are the "Go to step…" choices. */
  steps?: WorkflowStep[]
  originFinding?: FindingRow | null
  originRunId?: string
  onEditField?: (field?: string, finding?: FindingRow) => void
  onEditKey?: (finding?: FindingRow) => void
  onGoToStep?: (stepId: string, finding?: FindingRow) => void
  onOpenRunDetails?: () => void
  onRunComparison?: () => void
  /** Save every finding of this run's step to a file. */
  onExportFindings?: () => void
  busy?: boolean
}

function StateCard({ title, children }: { title: string; children: React.ReactNode }) {
  return <div className="flex h-full items-center justify-center p-8"><div className="max-w-md rounded-lg border border-surface-border bg-surface-raised p-6 text-center"><h2 className="text-lg font-semibold text-gray-100">{title}</h2>{children}</div></div>
}

/** A rerun that did not succeed stays a distinct run: show its own outcome and error, never a finding status. */
function UnfinishedRun({ run, originFinding, busy, onOpenRunDetails, onRunComparison }: { run: Run; originFinding?: FindingRow | null; busy: boolean; onOpenRunDetails?: () => void; onRunComparison?: () => void }) {
  if (run.status === 'pending' || run.status === 'running') {
    return <StateCard title="Comparison running"><p role="status" className="mt-2 text-sm text-gray-400">Run {run.id} is still running. Findings open here when it finishes.</p></StateCard>
  }
  const failed = run.status === 'failed'
  return <StateCard title={failed ? 'Comparison run failed' : 'Comparison run cancelled'}>
    <p className="mt-2 text-sm text-gray-400">Run {run.id} {failed ? 'failed' : 'was cancelled'} before findings were recorded.</p>
    {failed && <p role="alert" className="mt-3 break-words rounded border border-danger/40 bg-danger/10 px-3 py-2 text-left text-xs text-danger">{run.error || 'No error details were recorded for this run.'}</p>}
    {originFinding && <p className="mt-3 text-xs text-warning">The finding you started from has not been checked; fix the problem and run the comparison again.</p>}
    <div className="mt-4 flex justify-center gap-2">
      {onOpenRunDetails && <button type="button" className="btn-ghost text-xs" onClick={onOpenRunDetails}>View run details</button>}
      {onRunComparison && <button type="button" className="btn-primary text-xs" disabled={busy} onClick={onRunComparison}><Check size={13} aria-hidden /> Run comparison</button>}
    </div>
  </StateCard>
}
export function valueClass(row: FindingRow, side: 'expected' | 'actual'): string {
  if (row.fieldResult === 'tolerated') return 'bg-warning/10 text-warning'
  if (row.fieldResult === 'different' || ['missing', 'unexpected', 'duplicate_key'].includes(row.category ?? '')) return 'bg-danger/10 text-danger'
  return side === 'expected' || side === 'actual' ? 'text-gray-300' : ''
}

function findingStateLabel(row: FindingRow): string | undefined {
  if (row.fieldResult === 'tolerated') return 'Tolerated'
  if (row.fieldResult === 'different') return 'Different'
  return undefined
}

export function CompareView({ run, step, steps = [], originFinding, originRunId, onEditField, onEditKey, onGoToStep, onOpenRunDetails, onRunComparison, onExportFindings, busy = false }: Props) {
  const summary = run?.compareSummaries?.[step.id]
  const eligible = run?.status === 'succeeded'
  const hasPersistedSummary = Boolean(summary)
  const [category, setCategory] = useState('')
  const [field, setField] = useState('')
  const [keys, setKeys] = useState<Record<string, string>>({})
  const [offset, setOffset] = useState(0)
  const [page, setPage] = useState<FindingsPage | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [selected, setSelected] = useState<FindingRow | null>(null)
  const [detail, setDetail] = useState<{ findings: FindingRow[]; source: SourceRowsResponse } | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)
  const [previousSummary, setPreviousSummary] = useState<CompareSummary | null>(null)
  const keyColumns = useMemo(() => {
    const row = page?.rows?.[0]
    return row ? Object.keys(completeKey(row)) : []
  }, [page?.rows])
  const keyFilter = useMemo(() => queryKeyIfComplete(keys, keyColumns), [keys, keyColumns])
  const categories = summary ? summaryCategories(summary) : []
  const [rerunStatus, setRerunStatus] = useState<ReturnType<typeof rerunFindingStatus>>(null)
  const listRequestRef = useRef(0)
  const detailRequestRef = useRef(0)
  const fields = useMemo(() => [...new Set((page?.rows ?? []).map((row) => row.field).filter((value): value is string => Boolean(value)))].sort(), [page?.rows])

  const keySignature = serializeCompleteKey(keyFilter ?? {})
  const load = useCallback(async () => {
    if (!run || !eligible || !hasPersistedSummary) return
    const requestId = ++listRequestRef.current
    setLoading(true); setError(null)
    try {
      const response = await workflowApi.findings(run.id, step.id, { category: category || undefined, field: field || undefined, key: keyFilter, offset })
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
    if (!run?.previousRunId) { setPreviousSummary(null); return () => { current = false } }
    void workflowApi.getRun(run.previousRunId).then((previous) => {
      if (current) setPreviousSummary(previous.compareSummaries?.[step.id] ?? null)
    }).catch(() => { if (current) setPreviousSummary(null) })
    return () => { current = false }
  }, [run?.previousRunId, step.id])
  const originKey = useMemo(() => originFinding ? completeKey(originFinding) : null, [originFinding])
  const originKeySignature = serializeCompleteKey(originKey ?? {})
  useEffect(() => {
    let current = true
    setRerunStatus(null)
    const isPersistedRerun = Boolean(originFinding && originStatusApplies(run, originRunId, step.id))
    if (!isPersistedRerun || !run || !originFinding || !originKey) return () => { current = false }
    void workflowApi.findings(run.id, step.id, { key: originKey }).then((response) => {
      if (current) setRerunStatus(rerunFindingStatus(originFinding, response.page.rows ?? [], true))
    }).catch(() => { if (current) setRerunStatus(null) })
    return () => { current = false }
  }, [originFinding, originKey, originKeySignature, originRunId, run, step.id, summary])

  useEffect(() => {
    detailRequestRef.current += 1
    setSelected(null)
    setDetail(null)
    setDetailLoading(false)
  }, [run?.id, step.id])

  async function selectFinding(row: FindingRow) {
    if (!run) return
    const requestId = ++detailRequestRef.current
    setSelected(row); setDetailLoading(true); setDetail(null); setError(null)
    try {
      const key = completeKey(row)
      const [findings, source] = await Promise.all([
        workflowApi.findings(run.id, step.id, { key }),
        workflowApi.sourceRows(run.id, step.id, [...(row.expectedRowIds ?? []), ...(row.actualRowIds ?? [])]),
      ])
      if (requestOwns(requestId, detailRequestRef.current)) setDetail({ findings: findings.page.rows, source })
    } catch (err) {
      if (requestOwns(requestId, detailRequestRef.current)) setError(errorMessage(err))
    } finally {
      if (requestOwns(requestId, detailRequestRef.current)) setDetailLoading(false)
    }
  }

  if (run && run.status !== 'succeeded') return <UnfinishedRun run={run} originFinding={originFinding} busy={busy} onOpenRunDetails={onOpenRunDetails} onRunComparison={onRunComparison} />
  if (!eligible) return <StateCard title="Compare workbench unavailable"><p className="mt-2 text-sm text-gray-400">A successful compare run is required before findings can open.</p></StateCard>
  if (!hasPersistedSummary) return <div className="flex h-full items-center justify-center p-8"><div className="max-w-md rounded-lg border border-surface-border bg-surface-raised p-6 text-center"><h2 className="text-lg font-semibold text-gray-100">Compare findings unavailable</h2><p className="mt-2 text-sm text-gray-400">Can't compare with the previous run: the compare step has no findings in this run</p>{onOpenRunDetails && <button type="button" className="btn-ghost mt-4 text-xs" onClick={onOpenRunDetails}>View run details</button>}</div></div>

  return <div className="flex h-full min-h-0 flex-col overflow-hidden p-4 text-sm">
    <div className="mb-3 flex flex-wrap items-start justify-between gap-3"><div><h2 className="text-lg font-semibold text-gray-100">Run comparison</h2><p className="text-xs text-gray-400">Run {run.id} · Expected is the current dataset; Actual is the named reference input.</p></div><div className="flex gap-2">{onExportFindings && <button type="button" className="btn-ghost text-xs" onClick={onExportFindings}><Download size={13} aria-hidden /> Export findings</button>}<button type="button" className="btn-primary text-xs" disabled={busy || !onRunComparison} onClick={onRunComparison}><Check size={13} aria-hidden /> Run comparison</button></div></div>
    <div role="status" className="mb-3 rounded border border-surface-border bg-surface-raised/60 px-3 py-2 text-xs text-gray-400">{!run.previousRunId || !previousSummary ? 'First run, nothing to compare against' : <>Compared with the previous run: {Object.entries(categoryDeltas(previousSummary, summary!)).map(([name, delta]) => <span key={name} className="ml-3 text-warning">{name} {delta > 0 ? '+' : ''}{delta}</span>)}{rerunStatus && <strong className={`ml-3 ${rerunStatus === 'Cleared' ? 'text-success' : 'text-warning'}`}>{rerunStatus}</strong>}</>}</div>
    <div className="mb-3 grid grid-cols-2 gap-2 @lg:grid-cols-5">{categories.map((item) => <button key={item.id} type="button" aria-pressed={category === item.id} onClick={() => { setCategory(category === item.id ? '' : item.id); setOffset(0) }} className={`rounded border px-3 py-2 text-left ${category === item.id ? 'border-brand bg-brand/10' : 'border-surface-border bg-surface-raised'}`}><span className="block text-xs text-gray-400">{item.label}</span><span className="tabular-nums text-lg text-gray-100">{item.count.toLocaleString()}</span></button>)}</div>
    <div className="mb-3 flex flex-wrap items-end gap-2 rounded border border-surface-border bg-surface-raised/60 p-3"><label className="space-y-1 text-xs text-gray-400">Field<select className="field-input block" value={field} onChange={(e) => { setField(e.target.value); setOffset(0) }}><option value="">All fields</option>{fields.map((name) => <option key={name} value={name}>{name}</option>)}</select></label>{keyColumns.map((name) => <label key={name} className="space-y-1 text-xs text-gray-400">{name}<input className="field-input-mono block" value={keys[name] ?? ''} onChange={(e) => { const value = e.target.value; setKeys((current) => ({ ...current, [name]: value })); setOffset(0) }} placeholder="Exact value" /></label>)}<span className="text-2xs text-gray-500">Exact composite-key search requires every key value.</span></div>
    {error && <div role="alert" className="mb-3 flex items-center gap-2 rounded border border-danger/40 bg-danger/10 px-3 py-2 text-xs text-danger"><AlertTriangle size={14} aria-hidden /><span className="flex-1">Findings could not be loaded. Check the backend connection and try again.</span><button type="button" className="btn-ghost text-xs" onClick={() => void load()}>Retry loading findings</button></div>}
    {loading && <div role="status" className="mb-2 text-xs text-info">Loading findings…</div>}
    {!loading && page && page.rows.length === 0 && <div className="flex flex-1 items-center justify-center rounded border border-surface-border"><div className="text-center"><h3 className="font-semibold text-gray-100">No findings for this run</h3><p className="mt-1 text-xs text-gray-400">This comparison returned no findings, or no findings match the current filters. Clear the filters or choose another run.</p></div></div>}
    {page && page.rows.length > 0 && <div className="min-h-0 flex-1 overflow-auto rounded border border-surface-border"><table className="min-w-[900px] w-full text-left text-xs"><thead className="sticky top-0 z-10 bg-surface-overlay text-gray-400"><tr>{keyColumns.map((name) => <th key={name} className="px-3 py-2 font-mono">{name}</th>)}<th className="px-3 py-2">Field</th><th className="px-3 py-2">Expected</th><th className="px-3 py-2">Actual</th><th className="px-3 py-2">Delta</th><th className="px-3 py-2">Tolerance</th></tr></thead><tbody>{page.rows.map((row, index) => <tr key={`${index}-${serializeCompleteKey(completeKey(row))}`} aria-selected={selected === row} onClick={() => void selectFinding(row)} className={`cursor-pointer border-t border-surface-border/50 hover:bg-surface-raised/60 ${selected === row ? 'bg-brand/10' : ''}`}>{keyColumns.map((name) => <td key={name} className="max-w-40 truncate px-3 py-2 font-mono" title={String(row[name] ?? '')}>{display(row[name])}</td>)}<td className="px-3 py-2"><button type="button" className="text-left text-gray-100 underline-offset-2 hover:underline" aria-label={`Open finding: ${row.field ?? categoryLabel(row.category)}, key ${Object.values(completeKey(row)).map(display).join(', ')}`} onClick={(e) => { e.stopPropagation(); void selectFinding(row) }}>{row.field ?? categoryLabel(row.category)}</button>{findingStateLabel(row) ? <span className={`ml-2 rounded px-1.5 py-0.5 text-2xs ${row.fieldResult === 'tolerated' ? 'bg-warning/10 text-warning' : 'bg-danger/10 text-danger'}`}>{findingStateLabel(row)}</span> : null}{sourceGroupLabel(row) ? <span className="ml-1 text-gray-500">({sourceGroupLabel(row)})</span> : null}</td><td className={`max-w-48 truncate px-3 py-2 ${valueClass(row, 'expected')}`} title={display(row.expected)}>{display(row.expected)}</td><td className={`max-w-48 truncate px-3 py-2 ${valueClass(row, 'actual')}`} title={display(row.actual)}>{display(row.actual)}</td><td className="px-3 py-2">{display(row.delta)}</td><td className="px-3 py-2">{display(row.tolerance)}</td></tr>)}</tbody></table></div>}
    <div className="flex items-center justify-between border-t border-surface-border py-2 text-xs text-gray-400"><span>{page ? `${page.offset + 1}-${Math.min(page.offset + page.rows.length, page.total)} of ${page.total}` : 'No findings loaded'}</span><div className="flex gap-1"><button type="button" className="btn-ghost" disabled={offset === 0 || loading} onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}>Previous</button><button type="button" className="btn-ghost" disabled={!page || offset + PAGE_SIZE >= page.total || loading} onClick={() => setOffset(offset + PAGE_SIZE)}>Next</button></div></div>
    {selected && <FindingDrawer finding={selected} source={detail?.source ?? null} loading={detailLoading} goToSteps={earlierSteps(steps, step)}
      onClose={() => { detailRequestRef.current += 1; setSelected(null); setDetail(null); setDetailLoading(false) }}
      onRetry={() => void selectFinding(selected)} onEditField={onEditField} onEditKey={onEditKey} onGoToStep={onGoToStep} />}
  </div>
}
