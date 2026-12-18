import { useState } from 'react'
import { ChevronRight, RefreshCw, X } from 'lucide-react'
import { Dialog } from '../../components/Dialog'
import type { FindingRow, SourceRow, SourceRowsResponse, WorkflowStep } from '../../types'
import { alignSourceColumns, categoryLabel } from './compareFindings'

export function displayValue(value: unknown): string { return value == null ? 'Absent' : String(value) }

function same(a: unknown, b: unknown): boolean { return JSON.stringify(a) === JSON.stringify(b) }

const KEY_CATEGORIES = ['missing', 'unexpected', 'duplicate_key']

/** Steps before `step` in pipeline order: the "Go to step…" choices. */
export function earlierSteps(steps: WorkflowStep[], step: WorkflowStep): WorkflowStep[] {
  return steps.filter((candidate) => candidate.position < step.position).sort((a, b) => a.position - b.position)
}

/** Every returned source row on one side, in the finding's order; absent IDs are skipped. */
export function sideRows(ids: string[] | undefined, source: SourceRowsResponse): Array<{ id: string; row: SourceRow }> {
  return (ids ?? []).flatMap((id) => source.rows[id] ? [{ id, row: source.rows[id] }] : [])
}

/** One expected record against one actual record, aligned by column. */
function PairedRecord({ expected, actual, field }: { expected?: SourceRow; actual?: SourceRow; field?: string }) {
  return <div role="table" aria-label="Expected and actual source rows">
    <div role="row" className="grid grid-cols-[minmax(120px,1fr)_1fr_1fr] border-b border-surface-border text-xs font-semibold text-gray-300">
      <div role="columnheader" className="p-2">Column</div><div role="columnheader" className="p-2">Expected</div><div role="columnheader" className="p-2">Actual</div>
    </div>
    {alignSourceColumns(expected, actual, field ? [field] : []).map((column) => {
      const differs = !same(expected?.[column], actual?.[column])
      const cell = `break-words p-2 ${differs ? 'bg-danger/10 text-danger' : 'text-gray-200'}`
      return <div role="row" key={column} className="grid grid-cols-[minmax(120px,1fr)_1fr_1fr] border-b border-surface-border/50 text-xs">
        <div role="rowheader" className="p-2 font-mono text-gray-400">{column}</div>
        <div role="cell" className={cell}>{displayValue(expected?.[column])}</div>
        <div role="cell" className={cell}>{displayValue(actual?.[column])}</div>
      </div>
    })}
  </div>
}

/** Every returned row on one side of a duplicate group; columns that vary within the group are highlighted. */
function SideGroup({ label, rows, total, field }: { label: string; rows: Array<{ id: string; row: SourceRow }>; total: number; field?: string }) {
  const columns = alignSourceColumns(undefined, undefined, [...(field ? [field] : []), ...rows.flatMap(({ row }) => Object.keys(row))])
  const varies = (column: string) => rows.some(({ row }) => !same(row[column], rows[0]?.row[column]))
  return <section className="mb-4" aria-label={`${label} rows`}>
    <h4 className="mb-2 text-sm font-semibold text-gray-100">{label} <span className="font-normal text-gray-400">· showing {rows.length.toLocaleString()} of {total.toLocaleString()}</span></h4>
    {rows.length === 0 ? <p className="text-xs text-gray-400">Absent: no {label.toLowerCase()} rows in this group.</p>
      : <div className="overflow-x-auto rounded border border-surface-border"><table className="w-full text-left text-xs">
        <thead className="bg-surface-overlay text-gray-300"><tr><th className="px-2 py-1.5 font-semibold">Row</th>{columns.map((column) => <th key={column} className="px-2 py-1.5 font-mono font-semibold">{column}</th>)}</tr></thead>
        <tbody>{rows.map(({ id, row }, index) => <tr key={id} className="border-t border-surface-border/50">
          <th scope="row" className="px-2 py-1.5 font-normal tabular-nums text-gray-400">{index + 1}</th>
          {columns.map((column) => <td key={column} className={`break-words px-2 py-1.5 ${varies(column) ? 'bg-danger/10 text-danger' : 'text-gray-200'}`}>{displayValue(row[column])}</td>)}
        </tr>)}</tbody>
      </table></div>}
  </section>
}

/** All returned source rows for a finding: one aligned pair, or every row of a bounded duplicate group. */
export function SourceRecords({ finding, source }: { finding: FindingRow; source: SourceRowsResponse }) {
  const expected = sideRows(finding.expectedRowIds, source)
  const actual = sideRows(finding.actualRowIds, source)
  const group = (finding.expectedRowIds?.length ?? 0) > 1 || (finding.actualRowIds?.length ?? 0) > 1
  const omitted = source.omitted?.length ?? 0
  return <>
    {group
      ? <><SideGroup label="Expected" rows={expected} total={source.totals?.expected ?? expected.length} field={finding.field} /><SideGroup label="Actual" rows={actual} total={source.totals?.actual ?? actual.length} field={finding.field} /></>
      : <PairedRecord expected={expected[0]?.row} actual={actual[0]?.row} field={finding.field} />}
    {omitted > 0 && <p className="mt-3 text-xs text-warning">Showing a bounded duplicate group; {omitted.toLocaleString()} source rows omitted.</p>}
  </>
}

function RecordedRule({ trace, finding }: { trace: NonNullable<SourceRowsResponse['trace']>; finding: FindingRow }) {
  return <section aria-label="Recorded comparison rule" className="mb-4 space-y-2 rounded border border-surface-border p-3 text-xs">
    <h3 className="font-semibold text-gray-100">Recorded comparison rule</h3>
    <p>Legacy <code>{trace.expectedExpression || trace.expectedColumn}</code> → <code>{displayValue(finding.expected)}</code></p>
    <p>Replacement <code>{trace.actualExpression || trace.actualColumn}</code> → <code>{displayValue(finding.actual)}</code></p>
    <p>{trace.absolute || trace.relative ? `Tolerance: absolute ${trace.absolute}, relative ${trace.relative}` : 'Exact comparison'} · {finding.fieldResult === 'tolerated' ? 'Tolerated' : 'Different'}</p>
    <p className="text-gray-400">Original records are shown below. Intermediate transformation values are not available here.</p>
  </section>
}

interface DrawerProps {
  finding: FindingRow
  source: SourceRowsResponse | null
  trend?: 'New' | 'Persistent' | null
  loading: boolean
  goToSteps: WorkflowStep[]
  onClose: () => void
  onRetry: () => void
  onEditField?: (field?: string, finding?: FindingRow) => void
  onEditKey?: (finding?: FindingRow) => void
  onGoToStep?: (stepId: string, finding?: FindingRow) => void
}

/** The selected finding's source evidence, as a focus-trapped right-side dialog. */
export function FindingDrawer({ finding, source, trend, loading, goToSteps, onClose, onRetry, onEditField, onEditKey, onGoToStep }: DrawerProps) {
  const [choosingStep, setChoosingStep] = useState(false)
  return <Dialog open onClose={onClose} title="Original source rows" placement="right"
    titleClassName="px-4 pr-12 pt-4 font-semibold text-gray-100"
    className="relative flex h-full w-[min(720px,90vw)] flex-col">
    <p className="truncate border-b border-surface-border px-4 pb-4 text-xs text-gray-400">{categoryLabel(finding.category)} · {finding.field ?? 'record'}{trend && <span className="ml-2 text-warning">{trend} vs. previous comparison</span>}</p>
    <button type="button" className="icon-btn absolute right-3 top-3" aria-label="Close finding" onClick={onClose}><X size={15} aria-hidden /></button>
    {loading && <div role="status" className="p-4 text-xs text-info">Loading source rows…</div>}
    {source && <div className="min-h-0 flex-1 overflow-auto p-4">
      {source.trace && <RecordedRule trace={source.trace} finding={finding} />}
      <SourceRecords finding={finding} source={source} />
    </div>}
    {!loading && !source && <div role="alert" className="flex-1 p-4 text-xs text-danger">Source rows could not be loaded. Retry to view the recorded input snapshot.</div>}
    {choosingStep && <div className="border-t border-surface-border p-3">
      <p id="go-to-step-label" className="mb-2 text-xs font-semibold text-gray-300">Open an earlier step in the editor</p>
      <ul aria-labelledby="go-to-step-label" className="max-h-48 space-y-1 overflow-auto">{goToSteps.map((candidate, index) => <li key={candidate.id}>
        <button type="button" className="btn-ghost w-full justify-start text-xs" onClick={() => onGoToStep?.(candidate.id, finding)}>
          <span className="tabular-nums text-gray-400">{index + 1}.</span> {candidate.name}{!candidate.enabled && <span className="ml-1 text-gray-500">(disabled)</span>}
        </button>
      </li>)}</ul>
    </div>}
    <div className="flex flex-wrap gap-2 border-t border-surface-border p-3">
      <button type="button" className="btn-ghost text-xs" onClick={() => onEditField?.(finding.field, finding)}>Edit field mapping</button>
      {KEY_CATEGORIES.includes(finding.category ?? '') && <button type="button" className="btn-ghost text-xs" onClick={() => onEditKey?.(finding)}>Edit key mapping</button>}
      {onGoToStep && <button type="button" className="btn-ghost text-xs" aria-expanded={choosingStep} disabled={goToSteps.length === 0}
        title={goToSteps.length === 0 ? 'No earlier steps in this workflow' : undefined} onClick={() => setChoosingStep(!choosingStep)}>
        Go to step… <ChevronRight size={12} aria-hidden className={choosingStep ? 'rotate-90' : ''} />
      </button>}
      <button type="button" className="btn-ghost ml-auto text-xs" onClick={onRetry}><RefreshCw size={12} aria-hidden /> Retry</button>
    </div>
  </Dialog>
}
