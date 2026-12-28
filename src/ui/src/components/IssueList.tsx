import { useState } from 'react'
import { transformApi } from '../api/transform'
import { Dialog } from './Dialog'
import clsx from 'clsx'
import { AlertTriangle, CheckCircle2, Info, Wrench, XCircle } from 'lucide-react'
import type { DiffResult, Issue, TransformSpec } from '../types'

interface Props {
  issues: Issue[]
  onApplyFix?: (spec: TransformSpec) => void
  /** Opens the rows an issue flags; only whitespace issues on a column offer it. */
  onViewAffectedRows?: (issue: Issue) => void
}

const SEVERITY_ORDER = { error: 0, warning: 1, info: 2 }

/**
 * Issue list grouped by severity with optional "Apply Fix" CTA.
 */
export function IssueList({ issues, onApplyFix, onViewAffectedRows }: Props) {
  if (issues.length === 0) {
    return (
      <div className="panel-soft flex flex-col items-center justify-center py-12 text-gray-500 text-sm">
        <CheckCircle2 size={28} className="mb-2 text-success" aria-hidden />
        <p className="font-medium text-gray-400">No issues found</p>
        <p className="mt-1 text-xs text-gray-500">The current profile did not flag data quality problems.</p>
      </div>
    )
  }

  const sorted = [...issues].sort(
    (a, b) => SEVERITY_ORDER[a.severity] - SEVERITY_ORDER[b.severity]
  )

  const groups = sorted.reduce<Record<string, Issue[]>>((acc, issue) => {
    ;(acc[issue.severity] ??= []).push(issue)
    return acc
  }, {})

  return (
    <div className="space-y-4">
      {(['error', 'warning', 'info'] as const).map((sev) => {
        const group = groups[sev]
        if (!group?.length) return null
        return (
          <section key={sev}>
            <h3 className="section-label mb-2 flex items-center gap-2">
              <SeverityIcon severity={sev} />
              <span className={severityTextClass(sev)}>
                {sev} ({group.length})
              </span>
            </h3>
            <div className="space-y-2">
              {group.map((issue) => (
                <IssueCard key={issue.id} issue={issue} onApplyFix={onApplyFix} onViewAffectedRows={onViewAffectedRows} />
              ))}
            </div>
          </section>
        )
      })}
    </div>
  )
}

function IssueCard({
  issue,
  onApplyFix,
  onViewAffectedRows,
}: {
  issue: Issue
  onApplyFix?: (spec: TransformSpec) => void
  onViewAffectedRows?: (issue: Issue) => void
}) {
  const [review, setReview] = useState<{ spec: TransformSpec; result?: DiffResult; error?: string } | null>(null)
  async function preview() {
    if (!issue.suggestedFix) return
    const { columnName, op, params } = issue.suggestedFix
    const spec = { column: columnName, op, params }
    setReview({ spec })
    try {
      const result = await transformApi.preview(issue.datasetId, spec, 25)
      setReview((current) => current?.spec === spec ? { spec, result } : current)
    } catch (err) {
      setReview((current) => current?.spec === spec ? { spec, error: String(err) } : current)
    }
  }

  return (
    <div
      className={clsx(
        'rounded-md border px-3 py-2.5 text-xs',
        issue.severity === 'error' && 'border-danger/40 bg-danger/5',
        issue.severity === 'warning' && 'border-warning/40 bg-warning/5',
        issue.severity === 'info' && 'border-info/40 bg-info/5'
      )}
    >
      <p className="font-medium text-gray-100 mb-1">{issue.message}</p>
      {issue.column && (
        <p className="text-gray-500 mb-1">
          Column: <span className="font-mono text-gray-300">{issue.column}</span>
        </p>
      )}
      {issue.affectedRows !== undefined && issue.affectedRows > 0 && (
        <p className="text-gray-500 mb-1">
          Affected rows: <span className="text-gray-300">{issue.affectedRows.toLocaleString()}</span>
        </p>
      )}
      {issue.sampleValues && issue.sampleValues.length > 0 && (
        <p className="text-gray-500 mb-1">
          Samples:{' '}
          {issue.sampleValues.slice(0, 3).map((v, i) => (
            <code key={i} className="font-mono bg-surface-overlay px-1 rounded mr-1 text-gray-300">
              {v}
            </code>
          ))}
        </p>
      )}
      {onViewAffectedRows && issue.affectedRows > 0 && (issue.type === 'duplicate_rows' || (issue.type === 'leading_trailing_whitespace' && issue.column)) && (
        <button
          type="button"
          data-affected-opener={issue.id}
          aria-label={`View affected rows: ${issue.message}`}
          className="btn-ghost text-xs mt-1 mr-2 px-2 py-0.5"
          onClick={() => onViewAffectedRows(issue)}
        >
          View affected rows
        </button>
      )}
      {issue.suggestedFix && onApplyFix && (
        <button
          type="button" className="btn-ghost text-xs mt-1 px-2 py-0.5"
          onClick={() => void preview()}
        >
          <Wrench size={13} aria-hidden />
          Review fix: {issue.suggestedFix.label}
        </button>
      )}
      {review && (
        <Dialog open onClose={() => setReview(null)} title={issue.suggestedFix?.label ?? 'Suggested fix'} description={issue.message}>
          <p className="mt-2 text-gray-400">Preview of the first 25 rows. No changes have been applied.</p>
          {review.error && <p className="mt-2 text-danger" role="alert">{review.error}</p>}
          {!review.error && !review.result && <p role="status">Computing preview…</p>}
          {review.result && <FixComparison result={review.result} column={review.spec.column} />}
          <div className="mt-3 flex justify-end gap-2">
            <button type="button" className="btn-ghost" onClick={() => setReview(null)}>Cancel</button>
            <button type="button" className="btn-primary" disabled={!review.result} onClick={() => { onApplyFix?.(review.spec); setReview(null) }}>Add as workflow step</button>
          </div>
        </Dialog>
      )}
    </div>
  )
}

function FixComparison({ result, column }: { result: DiffResult; column: string }) {
  const sides = [['Before', result.before], ['After', result.after]] as const
  return (
    <div className="mt-2 grid grid-cols-2 gap-2">
      {sides.map(([label, data]) => (
        <section key={label} className="min-w-0 rounded border border-surface-border p-2">
          <h3>{label} · {data.rowCount} rows in preview</h3>
          {column && data.rows.slice(0, 8).map((row, index) => {
            const text = row[column] == null ? '(empty)' : JSON.stringify(row[column])
            return <p key={index} className="truncate font-mono text-gray-400" title={text}>{text}</p>
          })}
        </section>
      ))}
    </div>
  )
}

function SeverityIcon({ severity }: { severity: Issue['severity'] }) {
  if (severity === 'error') return <XCircle size={14} className="text-danger" aria-hidden />
  if (severity === 'warning') return <AlertTriangle size={14} className="text-warning" aria-hidden />
  return <Info size={14} className="text-info" aria-hidden />
}

function severityTextClass(severity: Issue['severity']) {
  if (severity === 'error') return 'text-danger'
  if (severity === 'warning') return 'text-warning'
  return 'text-info'
}
