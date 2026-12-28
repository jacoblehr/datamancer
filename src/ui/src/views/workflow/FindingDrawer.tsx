import { useState } from 'react'
import { ChevronRight, RefreshCw, X } from 'lucide-react'
import { Dialog } from '../../components/Dialog'
import type { FindingRow, SourceRow, SourceRowsResponse, WorkflowStep } from '../../types'
import { AMBER_TEXT, RED_TEXT, alignSourceColumns, categoryLabel, findingCell, findingMeasure, pairSourceColumns, untagged, type ColumnPair } from './compareFindings'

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

/** A source cell: its value, or a quiet dash when that record has no such column. */
function SourceCell({ row, column, tone }: { row?: SourceRow; column?: string; tone?: 'danger' | 'warning' }) {
  if (!row || !column) return <div role="cell" className="p-2 text-gray-500" aria-label="Not in this record">—</div>
  return <div role="cell" className={`break-words p-2 ${tone === 'danger' ? `bg-danger/10 ${RED_TEXT}` : tone === 'warning' ? `bg-warning/10 ${AMBER_TEXT}` : 'text-gray-200'}`}>{displayValue(row[column])}</div>
}

/**
 * One legacy record against one replacement record, lined up by the compare
 * step's key and field mapping. A field finding marks only its own pair, with
 * the engine's verdict; a match marks nothing. Other rows mark the mapped pairs
 * whose stored values differ.
 */
function PairedRecord({ finding, expected, actual, pairs, focus }: { finding: FindingRow; expected?: SourceRow; actual?: SourceRow; pairs?: ColumnPair[]; focus?: ColumnPair }) {
  const verdict = finding.fieldResult === 'tolerated' ? 'Tolerated' : finding.fieldResult === 'different' ? 'Different' : undefined
  const own = focus ?? (finding.field ? { expected: finding.field, actual: finding.field } : undefined)
  const header = (label: string, row?: SourceRow) => <div role="columnheader" className="p-2">{label}{!row && <span className="ml-1 font-normal text-danger">(no record)</span>}</div>
  return <div role="table" aria-labelledby="original-records">
    <div role="row" className="grid grid-cols-[minmax(120px,1fr)_1fr_1fr] border-b border-surface-border text-xs font-semibold text-gray-300">
      <div role="columnheader" className="p-2">Column</div>{header('Legacy', expected)}{header('Replacement', actual)}
    </div>
    {pairSourceColumns(expected, actual, pairs, focus).map((line) => {
      const marked = Boolean(verdict && own && line.expectedColumn === own.expected && line.actualColumn === own.actual)
      const differs = finding.category !== 'match' && !verdict && line.compared && !same(expected?.[line.expectedColumn ?? ''], actual?.[line.actualColumn ?? ''])
      const tone = marked && verdict === 'Tolerated' ? 'warning' : marked || differs ? 'danger' : undefined
      return <div role="row" key={`${line.expectedColumn ?? ''}|${line.actualColumn ?? ''}`} className="grid grid-cols-[minmax(120px,1fr)_1fr_1fr] border-b border-surface-border/50 text-xs">
        <div role="rowheader" className={`p-2 font-mono ${line.compared ? 'text-gray-300' : 'text-gray-500'}`}>{line.label}{marked && <span className={`ml-2 rounded px-1.5 py-0.5 font-sans text-2xs ${tone === 'warning' ? `bg-warning/10 ${AMBER_TEXT}` : `bg-danger/10 ${RED_TEXT}`}`}>{verdict}</span>}</div>
        <SourceCell row={expected} column={line.expectedColumn} tone={tone} />
        <SourceCell row={actual} column={line.actualColumn} tone={tone} />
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
export function SourceRecords({ finding, source, pairs }: { finding: FindingRow; source: SourceRowsResponse; pairs?: ColumnPair[] }) {
  const expected = sideRows(finding.expectedRowIds, source)
  const actual = sideRows(finding.actualRowIds, source)
  const group = (finding.expectedRowIds?.length ?? 0) > 1 || (finding.actualRowIds?.length ?? 0) > 1
  const omitted = source.omitted?.length ?? 0
  return <>
    <h3 id="original-records" className="text-xs font-semibold text-gray-100">Original records</h3>
    <p className="mb-2 text-xs text-gray-400">Values as they appear in each file.</p>
    {group
      ? <><SideGroup label="Legacy" rows={expected} total={source.totals?.expected ?? expected.length} field={finding.field} /><SideGroup label="Replacement" rows={actual} total={source.totals?.actual ?? actual.length} field={finding.field} /></>
      : <PairedRecord finding={finding} expected={expected[0]?.row} actual={actual[0]?.row} pairs={pairs} focus={focusPair(finding, source, pairs)} />}
    {omitted > 0 && <p className="mt-3 text-xs text-warning">Showing a bounded duplicate group; {omitted.toLocaleString()} source rows omitted.</p>}
  </>
}

/** The mapped pair the finding is about, from the recorded rule or the step's mapping. */
function focusPair(finding: FindingRow, source: SourceRowsResponse, pairs?: ColumnPair[]): ColumnPair | undefined {
  if (source.trace) return { expected: source.trace.expectedColumn, actual: source.trace.actualColumn }
  return finding.field ? pairs?.find((pair) => pair.expected === finding.field) : undefined
}

/** A compared value as people read it, with its engine type only when the two sides' types differ. */
function comparedValue(value: FindingRow['expected'], type: string | undefined, otherType: string | undefined) {
  const shown = displayValue(untagged(value, type))
  return type && otherType && type !== otherType && value != null ? <>{shown} <span className="text-gray-500">({type})</span></> : shown
}

/** The values the engine compared, from the finding itself: no source rows needed, so transformed values show too. */
export function ComparedValues({ finding }: { finding: FindingRow }) {
  // Missing, unexpected, match and duplicate rows carry no field values: say what each side holds instead.
  const perRecord = finding.category === 'match' || KEY_CATEGORIES.includes(finding.category ?? '')
  return <section className="mb-4 text-xs">
    <table className="w-full table-fixed text-left">
      <caption className="mb-1 text-left font-semibold text-gray-100">Compared values</caption>
      <thead className="text-gray-300"><tr className="border-b border-surface-border">{['Field', 'Legacy', 'Replacement'].map((label) => <th key={label} scope="col" className="p-2 font-semibold">{label}</th>)}</tr></thead>
      <tbody><tr className="border-b border-surface-border/50 align-top">
        <th scope="row" className="break-words p-2 font-mono font-normal text-gray-300">{finding.field ?? 'record'}</th>
        <td className="break-words p-2 font-mono text-gray-200">{perRecord ? findingCell(finding, 'expected') : comparedValue(finding.expected, finding.expectedType, finding.actualType)}</td>
        <td className="break-words p-2 font-mono text-gray-200">{perRecord ? findingCell(finding, 'actual') : comparedValue(finding.actual, finding.actualType, finding.expectedType)}</td>
      </tr></tbody>
    </table>
    {!perRecord && <p className="mt-2 text-gray-400">Delta <span className="font-mono tabular-nums text-gray-200">{findingMeasure(finding.delta)}</span> · Tolerance <span className="font-mono tabular-nums text-gray-200">{findingMeasure(finding.tolerance)}</span></p>}
  </section>
}

function RecordedRule({ trace, finding }: { trace: NonNullable<SourceRowsResponse['trace']>; finding: FindingRow }) {
  return <section aria-label="Recorded comparison rule" className="mb-4 space-y-2 rounded border border-surface-border p-3 text-xs">
    <h3 className="font-semibold text-gray-100">Recorded comparison rule</h3>
    <p>Legacy <code>{trace.expectedExpression || trace.expectedColumn}</code> → <code>{comparedValue(finding.expected, finding.expectedType, finding.actualType)}</code></p>
    <p>Replacement <code>{trace.actualExpression || trace.actualColumn}</code> → <code>{comparedValue(finding.actual, finding.actualType, finding.expectedType)}</code></p>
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
  /** The compare step's key and field mapping, used to line up source records. */
  pairs?: ColumnPair[]
  onClose: () => void
  onRetry: () => void
  onEditField?: (field?: string, finding?: FindingRow) => void
  onEditKey?: (finding?: FindingRow) => void
  onGoToStep?: (stepId: string, finding?: FindingRow) => void
}

/** The selected finding's source evidence, as a focus-trapped right-side dialog. */
export function FindingDrawer({ finding, source, trend, loading, goToSteps, pairs, onClose, onRetry, onEditField, onEditKey, onGoToStep }: DrawerProps) {
  const [choosingStep, setChoosingStep] = useState(false)
  return <Dialog open onClose={onClose} title="Original source rows" placement="right"
    titleClassName="px-4 pr-12 pt-4 font-semibold text-gray-100"
    className="relative flex h-full w-[min(720px,90vw)] flex-col">
    <p className="truncate border-b border-surface-border px-4 pb-4 text-xs text-gray-400">{categoryLabel(finding.category)} · {finding.field ?? 'record'}{trend && <span className="ml-2 text-warning">{trend} vs. previous comparison</span>}</p>
    <button type="button" className="icon-btn absolute right-3 top-3" aria-label="Close finding" onClick={onClose}><X size={15} aria-hidden /></button>
    {loading && <div role="status" className="p-4 text-xs text-info">Loading source rows…</div>}
    <div className="min-h-0 flex-1 overflow-auto p-4">
      <ComparedValues finding={finding} />
      {source && <>
        {source.trace && <RecordedRule trace={source.trace} finding={finding} />}
        <SourceRecords finding={finding} source={source} pairs={pairs} />
      </>}
      {!loading && !source && <div role="alert" className="text-xs text-danger">Source rows could not be loaded. Retry to view the recorded input snapshot.</div>}
    </div>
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
      {!loading && !source && <button type="button" className="btn-ghost ml-auto text-xs" onClick={onRetry}><RefreshCw size={12} aria-hidden /> Retry</button>}
    </div>
  </Dialog>
}
