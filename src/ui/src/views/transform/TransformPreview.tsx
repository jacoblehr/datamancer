import { useState } from 'react'
import { AlertTriangle, CheckCircle2, Filter, Loader2, Sparkles } from 'lucide-react'
import type { ColumnDiff, DiffResult, TransformOp } from '../../types'
import { VisibleWhitespace } from '../../components/VisibleWhitespace'
import { GridView } from '../GridView'
import { isRowOp } from './spec'

export function TransformPreview({ preview, previewLoading, error, op, columns, outputColumn, canPreview, inputDatasetId, pendingHint }: {
  preview: DiffResult | null
  /** The data arriving at this step: shown until there is a preview, so the editor never hides the data. */
  inputDatasetId?: string
  previewLoading: boolean
  error: string | null
  op: TransformOp
  columns: string[]
  outputColumn: string
  canPreview: boolean
  /** What is still missing before there can be a preview, when "choose columns" would be wrong. */
  pendingHint?: string
}) {
  const [showChangedOnly, setShowChangedOnly] = useState(true)
  // Whole-table operations drop, reorder or rebuild rows, so the nth input row
  // is not the nth output row and a positional before/after would be wrong.
  const rowOp = isRowOp(op)
  if (!preview && !previewLoading && !error && inputDatasetId) {
    return (
      <div role="region" aria-label="Step preview" className="flex h-96 min-w-0 flex-1 flex-col @xl:h-auto @xl:min-h-0">
        <p className="flex flex-none items-center gap-2 border-b border-surface-border bg-surface-raised/40 px-3 py-1.5 text-xs text-gray-400">
          <Sparkles size={12} className="flex-none text-brand" aria-hidden />
          <span className={pendingHint ? undefined : 'truncate'}>
            {pendingHint
              ? `The data arriving at this step. ${pendingHint}`
              : op === 'derived'
              ? 'The data arriving at this step. Enter an expression and an output column, then preview.'
              : canPreview
              ? 'The data arriving at this step. Preview (Ctrl+Enter) to see the before/after.'
              : 'The data arriving at this step. Choose columns, then preview the change.'}
          </span>
        </p>
        <div className="min-h-0 flex-1"><GridView datasetId={inputDatasetId} compact /></div>
      </div>
    )
  }
  return (
    <div role="region" aria-label="Step preview" className="min-h-48 min-w-0 flex-1 p-4 @xl:min-h-0 @xl:overflow-y-auto">
      {preview ? (
        <>
          {/* Summary stats + changed-only toggle */}
          <div className="mb-3 grid grid-cols-[repeat(auto-fill,minmax(6.5rem,1fr))] gap-2 text-xs">
            <PreviewStat label="Total rows" value={preview.summary.totalRows.toLocaleString()} />
            {/* A join rebuilds rows, so there is no per-row change to count. */}
            {op !== 'join' && <PreviewStat label="Changed" value={preview.summary.changedRows.toLocaleString()} tone={preview.summary.changedRows > 0 ? 'warning' : undefined} />}
            <PreviewStat label="New rows" value={preview.summary.addedRows.toLocaleString()} tone={preview.summary.addedRows > 0 ? 'success' : undefined} />
            <PreviewStat label="Removed" value={preview.summary.removedRows.toLocaleString()} tone={preview.summary.removedRows > 0 ? 'danger' : undefined} />
          </div>
          {!rowOp && (
            <div className="mb-4 flex justify-end">
              <button
                className={`flex items-center gap-1 text-2xs px-2 py-0.5 rounded border transition-colors ${
                  showChangedOnly
                    ? 'bg-brand/20 border-brand/50 text-brand'
                    : 'border-surface-border/50 text-gray-500 hover:text-gray-300 hover:border-surface-border'
                }`}
                onClick={() => setShowChangedOnly((v) => !v)}
                aria-pressed={showChangedOnly}
              >
                <Filter size={10} aria-hidden />
                {showChangedOnly ? 'Changed rows only' : 'All rows'}
              </button>
            </div>
          )}

          {/* Warnings */}
          {preview.summary.warnings && preview.summary.warnings.length > 0 && (
            <div className="mb-4 space-y-1.5">
              {preview.summary.warnings.map((w, i) => (
                <div key={i} className="flex items-start gap-2 rounded border border-warning/30 bg-warning/5 px-2.5 py-1.5 text-xs text-warning">
                  <AlertTriangle size={13} className="flex-shrink-0 mt-0.5" aria-hidden />
                  {w}
                </div>
              ))}
            </div>
          )}

          {/* Zero-changes callout */}
          {(!rowOp || op === 'assert') && preview.summary.changedRows === 0 && preview.summary.addedRows === 0 && preview.summary.removedRows === 0 && (
            <div className="mb-4 flex items-center gap-2 rounded border border-surface-border/50 bg-surface-raised/40 px-3 py-2 text-xs text-gray-500">
              <CheckCircle2 size={13} className="text-gray-500" aria-hidden />
              No rows would be changed by this transform.
            </div>
          )}

          {rowOp && <ResultRows diff={preview} join={op === 'join'} />}

          {/* Per-column diff tables */}
          {!rowOp && (op === 'derived' ? ['derived'] : columns).map((col) => {
            const srcCol = col === 'derived' ? '' : col
            const outCol = (columns.length === 1 && outputColumn) ? outputColumn : (col === 'derived' ? outputColumn : col)
            const colDiff = preview.summary.columnDiffs?.find(
              (d) => d.name === outCol || d.name === srcCol,
            )
            return (
              <div key={col} className={columns.length > 1 ? 'mb-6' : ''}>
                {columns.length > 1 && (
                  <p className="text-xs text-gray-500 font-mono mb-1.5">{col}</p>
                )}
                <DiffTable diff={preview} srcCol={srcCol} outCol={outCol} showChangedOnly={showChangedOnly} />
                {colDiff && <ColumnDiffStats diff={colDiff} />}
              </div>
            )
          })}
        </>
      ) : previewLoading ? (
        <div className="flex items-center justify-center h-full gap-2 text-gray-500">
          <Loader2 size={20} className="animate-spin" aria-hidden />
          <span className="text-sm">Generating preview…</span>
        </div>
      ) : error ? (
        <div className="flex flex-col items-center justify-center h-full gap-3 px-6 text-center">
          <AlertTriangle size={28} className="text-danger" aria-hidden />
          <p className="text-sm font-medium text-danger">Preview failed</p>
          <p className="text-xs text-gray-500 break-words max-w-sm">{error}</p>
        </div>
      ) : (
        <div className="flex flex-col items-center justify-center h-full gap-2 text-gray-500">
          <Sparkles size={30} aria-hidden />
          <p className="text-sm font-medium text-gray-500">
            {op === 'derived'
              ? 'Enter an expression and output column name'
              : canPreview
              ? 'Preview will appear here…'
              : 'Select at least one column to get started'}
          </p>
          <p className="text-xs text-gray-500">
            {canPreview
              ? 'Or press ⌘/Ctrl+Enter to preview immediately.'
              : 'Changes will be shown as a before/after diff.'}
          </p>
        </div>
      )}
    </div>
  )
}

/** A diff cell: null in italics; whitespace a trim or replace changed is drawn. */
function DiffValue({ value }: { value: string }) {
  if (!value) return <em className="text-gray-500">null</em>
  return <VisibleWhitespace value={value} />
}

/** The first rows of a whole-table operation's result. */
function ResultRows({ diff, join }: { diff: DiffResult; join: boolean }) {
  const { removedRows, addedRows } = diff.summary
  const { columns, rows } = diff.after
  const count = (n: number) => `${n.toLocaleString()} ${n === 1 ? 'row' : 'rows'}`
  return (
    <>
      <p className="mb-1.5 text-xs text-gray-400">
        {removedRows > 0 && `${count(removedRows)} removed${join ? ' (no match)' : ''}. `}
        {addedRows > 0 && `${count(addedRows)} added${join ? ' by repeated keys' : ''}. `}
        {rows.length === 0 ? 'The result has no rows.' : `First ${count(rows.length)} of the result:`}
      </p>
      <div className="overflow-x-auto rounded-lg border border-surface-border">
        <table aria-label="Result rows" className="w-full text-xs font-mono">
          <thead className="bg-surface-raised">
            <tr className="border-b border-surface-border text-gray-400">
              {columns.map((c) => <th key={c.name} className="whitespace-nowrap px-3 py-2 text-left">{c.name}</th>)}
            </tr>
          </thead>
          <tbody>
            {rows.map((row, i) => (
              <tr key={i} className="border-b border-surface-border/25 last:border-b-0">
                {columns.map((c) => <td key={c.name} className="whitespace-nowrap px-3 py-2 text-gray-300"><DiffValue value={String(row[c.name] ?? '')} /></td>)}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  )
}

function DiffTable({ diff, srcCol, outCol, showChangedOnly }: { diff: DiffResult; srcCol: string; outCol: string; showChangedOnly: boolean }) {
  const beforeRows = diff.before.rows
  const afterRows = diff.after.rows

  const allPairs = beforeRows.map((beforeRow, i) => {
    const afterRow = afterRows[i] ?? {}
    const before = String(beforeRow[srcCol || outCol] ?? '')
    const after = String(afterRow[outCol] ?? '')
    return { before, after, changed: before !== after, idx: i }
  })
  const shownPairs = showChangedOnly ? allPairs.filter((p) => p.changed) : allPairs
  const changedCount = allPairs.filter((p) => p.changed).length

  return (
    <>
      {showChangedOnly && changedCount < allPairs.length && (
        <p className="text-2xs text-gray-500 mb-1.5">
          {changedCount} of {allPairs.length} preview rows changed
        </p>
      )}
      <table className="w-full overflow-hidden rounded-lg border border-surface-border text-xs font-mono">
        <thead className="bg-surface-raised">
          <tr className="border-b border-surface-border text-gray-400">
            <th className="text-left px-3 py-2">{srcCol || outCol} (before)</th>
            <th className="text-left px-3 py-2">{outCol} (after)</th>
          </tr>
        </thead>
        <tbody>
          {shownPairs.length === 0 && (
            <tr>
              <td colSpan={2} className="px-3 py-4 text-center text-2xs text-gray-500">
                No changed rows in this preview sample.
              </td>
            </tr>
          )}
          {shownPairs.map((pair) => (
            <tr key={pair.idx} className={`border-b border-surface-border/25 last:border-b-0 ${pair.changed ? 'bg-warning/5' : ''}`}>
              <td className="px-3 py-2 text-gray-400"><DiffValue value={pair.before} /></td>
              <td className={`px-3 py-2 ${pair.changed ? 'text-success' : 'text-gray-300'}`}>
                <DiffValue value={pair.after} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  )
}

function ColumnDiffStats({ diff }: { diff: ColumnDiff }) {
  const typeChanged = diff.typeBefore !== diff.typeAfter
  const nullDelta = diff.nullsAfter - diff.nullsBefore
  const uniqueDelta = diff.uniquesAfter - diff.uniquesBefore

  const items: { label: string; value: string; tone?: 'warning' | 'success' | 'danger' }[] = []
  if (typeChanged) items.push({ label: 'Type', value: `${diff.typeBefore} → ${diff.typeAfter}`, tone: 'warning' })
  items.push({ label: 'Nulls', value: nullDelta === 0 ? String(diff.nullsAfter) : `${diff.nullsBefore} → ${diff.nullsAfter}`, tone: nullDelta > 0 ? 'danger' : nullDelta < 0 ? 'success' : undefined })
  items.push({ label: 'Unique', value: uniqueDelta === 0 ? String(diff.uniquesAfter) : `${diff.uniquesBefore} → ${diff.uniquesAfter}` })
  if (diff.parseFailures != null && diff.parseFailures > 0) {
    items.push({ label: 'Parse failures', value: String(diff.parseFailures), tone: 'danger' })
  }

  return (
    <div className="mt-2 flex flex-wrap gap-2">
      {items.map((item) => (
        <span
          key={item.label}
          className={`text-2xs px-2 py-0.5 rounded border ${
            item.tone === 'danger' ? 'border-danger/30 bg-danger/5 text-danger'
            : item.tone === 'warning' ? 'border-warning/30 bg-warning/5 text-warning'
            : item.tone === 'success' ? 'border-success/30 bg-success/5 text-success'
            : 'border-surface-border/50 bg-surface/50 text-gray-500'
          }`}
        >
          <span className="text-gray-500">{item.label}: </span>{item.value}
        </span>
      ))}
    </div>
  )
}

function PreviewStat({ label, value, tone }: { label: string; value: string; tone?: 'warning' | 'success' | 'danger' }) {
  return (
    <div className="panel-soft px-3 py-2">
      <p className="truncate text-xs text-gray-400" title={label}>{label}</p>
      <p className={`mt-1 text-sm font-semibold ${
        tone === 'warning' ? 'text-warning'
        : tone === 'success' ? 'text-success'
        : tone === 'danger' ? 'text-danger'
        : 'text-gray-100'
      }`}>
        {value}
      </p>
    </div>
  )
}
