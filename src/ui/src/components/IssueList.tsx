import { useState } from 'react'
import { FixPreviewDialog } from './FixPreview'
import clsx from 'clsx'
import { AlertTriangle, CheckCircle2, Info, Wrench, XCircle } from 'lucide-react'
import type { Issue, TransformSpec } from '../types'
import { affectedRowsKindOf } from '../views/affectedRows'

interface Props {
  issues: Issue[]
  onApplyFix?: (spec: TransformSpec) => void | Promise<void>
  /** Button text after the preview, e.g. "Apply step". */
  applyLabel?: string
  /** Where an applied fix goes, e.g. "Applies after step 2: Trim names.". */
  placementNote?: string | null
  /** Opens the rows an issue flags; only whitespace issues on a column offer it. */
  onViewAffectedRows?: (issue: Issue) => void
}

const SEVERITY_ORDER = { error: 0, warning: 1, info: 2 }

/**
 * Issue list grouped by severity. A suggested fix is previewed against its
 * real input before anything is applied.
 */
export function IssueList({ issues, onApplyFix, applyLabel = 'Apply step', placementNote = null, onViewAffectedRows }: Props) {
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
                <IssueCard key={issue.id} issue={issue} onApplyFix={onApplyFix} applyLabel={applyLabel} placementNote={placementNote} onViewAffectedRows={onViewAffectedRows} />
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
  applyLabel,
  placementNote,
  onViewAffectedRows,
}: {
  issue: Issue
  onApplyFix?: (spec: TransformSpec) => void | Promise<void>
  applyLabel: string
  placementNote: string | null
  onViewAffectedRows?: (issue: Issue) => void
}) {
  // The fix awaiting its preview; the target is built from live props so a changed input marks the preview stale.
  const [pending, setPending] = useState<{ title: string; spec: TransformSpec } | null>(null)

  function openPreview() {
    if (!issue.suggestedFix) return
    const { columnName, op, params, label } = issue.suggestedFix
    const spec: TransformSpec = { column: columnName, op, params }
    setPending({ title: columnName ? `${label} in ${columnName}` : label, spec })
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
      {onViewAffectedRows && affectedRowsKindOf(issue) && (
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
          onClick={openPreview}
        >
          <Wrench size={13} aria-hidden />
          Review fix: {issue.suggestedFix.label}
        </button>
      )}
      {pending && onApplyFix && (
        <FixPreviewDialog
          target={{ ...pending, inputDatasetId: issue.datasetId, placementNote }}
          applyLabel={applyLabel}
          onClose={() => setPending(null)}
          onApply={async () => {
            await onApplyFix(pending.spec)
            setPending(null)
          }}
        />
      )}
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
